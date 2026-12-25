package server_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// framing is a reply's status with the two headers that keep another site from
// showing it in a frame.
type framing struct {
	status        int
	contentPolicy string
	frameOptions  string
}

func TestServer_no_response_may_be_shown_in_a_frame(t *testing.T) {
	e := fresh(t)
	cases := []struct {
		name   string
		path   string
		host   string
		status int
	}{
		{name: "the page", path: "/", host: "", status: http.StatusOK},
		{name: "a path docket does not serve", path: "/nothing", host: "", status: http.StatusNotFound},
		{name: "a request refused for a foreign Host", path: "/", host: "evil.example", status: http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, e.srv.URL+c.path, nil)
			require.NoError(t, err, "setup: make the request GET "+c.path)
			req.Host = c.host

			res, err := e.srv.Client().Do(req)
			require.NoError(t, err, "expected GET "+c.path+" to be answered")
			defer func() { _ = res.Body.Close() }()

			want := framing{status: c.status, contentPolicy: "frame-ancestors 'none'", frameOptions: "DENY"}
			got := framing{status: res.StatusCode, contentPolicy: res.Header.Get("Content-Security-Policy"), frameOptions: res.Header.Get("X-Frame-Options")}
			require.Equal(t, want, got, "the status and framing headers of GET "+c.path)
		})
	}
}
