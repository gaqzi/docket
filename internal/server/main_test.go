package server_test

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"testing"

	"go.uber.org/goleak"

	"docket/internal/testsetup"
)

func TestMain(m *testing.M) {
	flag.Parse()
	if err := raiseParallel(); err != nil {
		fmt.Fprintln(os.Stderr, "expected to set how many tests run at once:", err)
		os.Exit(1)
	}
	goleak.VerifyTestMain(testsetup.StoppingClock{M: m})
}

// raiseParallel lets twice GOMAXPROCS tests run at once, unless -parallel, in
// the parsed flags, says how many: most parallel tests here wait on real time, not on a processor.
func raiseParallel() error {
	given := false
	flag.Visit(func(f *flag.Flag) { given = given || f.Name == "test.parallel" })
	if given {
		return nil
	}
	return flag.Set("test.parallel", strconv.Itoa(2*runtime.GOMAXPROCS(0)))
}
