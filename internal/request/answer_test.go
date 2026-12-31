package request_test

import (
	"encoding/json/v2"
	"math"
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

func TestAnswer_says_that_a_body_it_cannot_encode_failed(t *testing.T) {
	recorded := httptest.NewRecorder()

	request.Answer(recorded, http.StatusOK, map[string]any{"cores": math.NaN()})

	_, err := request.Encode(map[string]any{"cores": math.NaN()})
	require.Error(t, err, "setup: a body that cannot be encoded")
	require.Equal(t, http.StatusInternalServerError, recorded.Code, "expected the failure in the status")
	require.Equal(t, "application/json", recorded.Header().Get("Content-Type"), "expected JSON")
	require.Equal(t, map[string]string{"error": err.Error()}, decodeReply(t, recorded), "expected the error's text as the error")
}

func TestAnswer_answers_the_status_and_the_body_as_JSON(t *testing.T) {
	recorded := httptest.NewRecorder()

	request.Answer(recorded, http.StatusConflict, map[string]string{"error": "no"})

	require.Equal(t, http.StatusConflict, recorded.Code, "expected the status given")
	require.Equal(t, "application/json", recorded.Header().Get("Content-Type"), "expected JSON")
	require.JSONEq(t, `{"error":"no"}`, recorded.Body.String(), "expected the body")
}

func decodeReply(t *testing.T, recorded *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var reply map[string]string
	require.NoError(t, json.Unmarshal(recorded.Body.Bytes(), &reply), "expected the reply to be JSON, got %q", recorded.Body)
	return reply
}
