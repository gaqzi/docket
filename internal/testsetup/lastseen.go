package testsetup

import (
	"fmt"
	"sync"
)

// LastSeen is what a wait's condition saw last, for the wait's message, which is
// formatted while a condition may still run.
type LastSeen struct {
	mu   sync.Mutex
	text string
}

// Set records what was seen.
func (s *LastSeen) Set(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.text = fmt.Sprintf(format, args...)
}

func (s *LastSeen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text
}
