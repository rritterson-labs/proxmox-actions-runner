//go:build e2e

// Test helper installed only in the temporary fake GitHub package.
package fakegithub

// PostCancellation models a terminal notification after a job started.
func (s *Server) PostCancellation(name string, id int) error {
	return s.postMessage(s.onlyEntry("PostCancellation"), "JobCompleted", map[string]any{
		"messageType": "JobCompleted", "runnerName": name, "runnerId": id,
		"runnerRequestId": int64(id), "result": "canceled",
	})
}

func (s *Server) HasRegistration(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.runners[id]
	return ok
}
