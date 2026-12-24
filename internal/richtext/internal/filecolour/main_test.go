package filecolour_test

import (
	"testing"

	"github.com/dlclark/regexp2/v2"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(stoppingClock{m})
}

// stoppingClock runs the tests and then stops the clock the lexers' match
// limit starts, which would otherwise run for some seconds after the last
// match and be reported by goleak.
type stoppingClock struct{ m *testing.M }

func (s stoppingClock) Run() int {
	code := s.m.Run()
	regexp2.StopTimeoutClock()
	return code
}
