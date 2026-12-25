package testsetup

import (
	"testing"

	"github.com/dlclark/regexp2/v2"
)

// StoppingClock runs the tests of M and then stops the clock the lexers' match
// limit starts, which would otherwise run for some seconds after the last
// match and be reported by goleak. A TestMain gives it to
// goleak.VerifyTestMain.
type StoppingClock struct{ M *testing.M }

// Run runs the tests, stops the clock and returns the tests' exit code.
func (s StoppingClock) Run() int {
	code := s.M.Run()
	regexp2.StopTimeoutClock()
	return code
}
