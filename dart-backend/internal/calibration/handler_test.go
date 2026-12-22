package calibration

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamSendsCurrentStatusThenChanges(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewService())
	server := httptest.NewServer(mux)
	defer server.Close()

	resp, err := http.Get(server.URL + routePrefix + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	events := bufio.NewReader(resp.Body)

	if got := nextEvent(t, events); got != `{"left":false,"top":false,"right":false}` {
		t.Errorf("first event = %s, want nothing calibrated", got)
	}

	post(t, server.URL, `{"left":true,"top":false,"right":true}`, http.StatusOK)
	post(t, server.URL, `{"left":true,"top":false,"right":true}`, http.StatusOK) // unchanged: not resent
	post(t, server.URL, `{"left":true,"top":true,"right":true}`, http.StatusOK)

	for _, want := range []string{`{"left":true,"top":false,"right":true}`, `{"left":true,"top":true,"right":true}`} {
		if got := nextEvent(t, events); got != want {
			t.Errorf("event = %s, want %s", got, want)
		}
	}
}

func TestSetStatusRejectsUnknownCamera(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewService())
	server := httptest.NewServer(mux)
	defer server.Close()

	post(t, server.URL, `{"front":true}`, http.StatusBadRequest)
}

func post(t *testing.T, url, body string, wantStatus int) {
	t.Helper()
	resp, err := http.Post(url+routePrefix, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("POST %s: status %d, want %d", body, resp.StatusCode, wantStatus)
	}
}

func nextEvent(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data: "); ok {
			return data
		}
	}
}
