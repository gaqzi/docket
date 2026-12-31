package request_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/request"
)

func TestAnswer_writes_a_list_that_was_never_set_as_an_empty_one(t *testing.T) {
	recorded := httptest.NewRecorder()
	var none []string

	request.Answer(recorded, http.StatusOK, map[string]any{"withdrawn": none})

	require.JSONEq(t, `{"withdrawn":[]}`, recorded.Body.String(), "expected the reply's list")
}
