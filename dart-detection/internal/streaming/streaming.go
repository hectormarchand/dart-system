// Package streaming serves each camera's live frames as an MJPEG stream
// (GET /stream/{camera}) for the frontend, encoding JPEGs only while someone
// watches that camera.
package streaming

import (
	"bytes"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"

	"dart-detection/internal/config"
	"dart-detection/internal/types"
	"gocv.io/x/gocv"
)

const jpegQuality = 70

// Server exposes live camera frames to external consumers.
type Server struct {
	addr    string
	cameras map[config.CameraID]bool

	mu      sync.Mutex
	clients map[config.CameraID]map[chan []byte]struct{}

	listener net.Listener
	http     *http.Server
}

// New builds a streaming Server from configuration.
func New(cfg config.Config) *Server {
	s := &Server{
		addr:    cfg.StreamAddr,
		cameras: make(map[config.CameraID]bool, len(cfg.CameraDevices)),
		clients: make(map[config.CameraID]map[chan []byte]struct{}),
	}
	for id := range cfg.CameraDevices {
		s.cameras[id] = true
	}
	return s
}

// Publish sends a frame to the clients watching its camera; it doesn't keep
// frame.Mat. Without clients it costs nothing.
func (s *Server) Publish(frame types.Frame) {
	s.mu.Lock()
	watched := len(s.clients[frame.Camera]) > 0
	s.mu.Unlock()
	if !watched || frame.Mat.Empty() {
		return
	}

	buf, err := gocv.IMEncodeWithParams(gocv.JPEGFileExt, frame.Mat, []int{gocv.IMWriteJpegQuality, jpegQuality})
	if err != nil {
		log.Printf("streaming: encoding %s frame: %v", frame.Camera, err)
		return
	}
	jpeg := bytes.Clone(buf.GetBytes())
	buf.Close()

	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.clients[frame.Camera] {
		select {
		case ch <- jpeg:
		default: // slow client: drop the frame rather than stall detection
		}
	}
}

// Start begins serving the streaming endpoint.
func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stream/{camera}", s.handleStream)
	s.listener, s.http = listener, &http.Server{Handler: mux}
	go func() {
		if err := s.http.Serve(listener); err != http.ErrServerClosed {
			log.Printf("streaming: %v", err)
		}
	}()
	log.Printf("streaming: serving on %s", listener.Addr())
	return nil
}

// Stop shuts the streaming server down, closing open streams.
func (s *Server) Stop() error {
	if s.http == nil {
		return nil
	}
	return s.http.Close()
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	camera := config.CameraID(r.PathValue("camera"))
	if !s.cameras[camera] {
		http.NotFound(w, r)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch := make(chan []byte, 2)
	s.mu.Lock()
	if s.clients[camera] == nil {
		s.clients[camera] = make(map[chan []byte]struct{})
	}
	s.clients[camera][ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.clients[camera], ch)
		s.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case jpeg := <-ch:
			if _, err := fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(jpeg)); err != nil {
				return
			}
			if _, err := w.Write(append(jpeg, '\r', '\n')); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
