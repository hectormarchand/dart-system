package calibration

import (
	"encoding/json"
	"net/http"

	"dart-backend/internal/httpx"
	"dart-backend/internal/sse"
	"dart-backend/internal/types"
)

const routePrefix = "/api/calibration"

func RegisterRoutes(mux *http.ServeMux, service *Service) {
	// Called from dart-detection
	mux.HandleFunc("POST "+routePrefix, handleSetStatus(service))
	mux.HandleFunc("GET "+routePrefix+"/stream", handleStream(service))
}

func handleSetStatus(s *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var status types.CalibrationStatusDto
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&status); err != nil {
			httpx.Error(w, http.StatusBadRequest, err)
			return
		}
		s.SetStatus(status)
		httpx.JSON(w, map[string]string{"status": "ok"})
	}
}

func handleStream(s *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, _ := json.Marshal(s.Status())
		sse.Serve(w, r, s.Broker(), string(data))
	}
}
