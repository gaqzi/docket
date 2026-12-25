package filecolour_test

import (
	"testing"

	"go.uber.org/goleak"

	"docket/internal/testsetup"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(testsetup.StoppingClock{M: m})
}
