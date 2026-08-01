package runtime

import "context"

func (s *Service) registerRequest(requestID string, cancel context.CancelFunc) {
	s.cancelMu.Lock()
	defer s.cancelMu.Unlock()
	s.cancels[requestID] = cancel
}

func (s *Service) unregisterRequest(requestID string) {
	s.cancelMu.Lock()
	defer s.cancelMu.Unlock()
	delete(s.cancels, requestID)
}

// Cancel requests cancellation of one active reverse stream. It does not
// fabricate a response event; the owning stream observes context cancellation
// and closes its upstream body through the concrete provider transport.
func (s *Service) Cancel(requestID string) bool {
	s.cancelMu.Lock()
	cancel, found := s.cancels[requestID]
	s.cancelMu.Unlock()
	if !found {
		return false
	}
	cancel()
	return true
}
