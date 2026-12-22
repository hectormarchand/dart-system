// Package calibration relays the cameras' calibration status, reported by
// dart-detection, to the frontend.
package calibration

import (
	"encoding/json"
	"sync"

	"dart-backend/internal/sse"
	"dart-backend/internal/types"
)

type Service struct {
	mu     sync.Mutex
	status types.CalibrationStatusDto // zero value: nothing calibrated until detection reports
	broker *sse.Broker
}

func NewService() *Service {
	return &Service{broker: sse.NewBroker()}
}

func (s *Service) Broker() *sse.Broker {
	return s.broker
}

func (s *Service) Status() types.CalibrationStatusDto {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// SetStatus stores the status and pushes it to clients when it changed
// (detection also resends it periodically).
func (s *Service) SetStatus(status types.CalibrationStatusDto) {
	s.mu.Lock()
	changed := status != s.status
	s.status = status
	s.mu.Unlock()

	if changed {
		data, _ := json.Marshal(status)
		s.broker.Publish(string(data))
	}
}
