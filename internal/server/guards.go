package server

import (
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// maxBodyBytes caps the JSON body of a request that carries one.
const maxBodyBytes = 1 << 20

var sessionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// guardHosts refuses a request whose Host, or a POST whose Origin, is not one
// of the addresses the docket listens on or localhost on one of their ports.
func guardHosts(addresses []string, next http.Handler) http.Handler {
	allowed := allowedHosts(addresses)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[strings.ToLower(r.Host)] {
			writeError(w, http.StatusForbidden, "host "+r.Host+" is not an address of this docket")
			return
		}
		if origin := r.Header.Get("Origin"); r.Method == http.MethodPost && origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !allowed[strings.ToLower(u.Host)] {
				writeError(w, http.StatusForbidden, "origin "+origin+" is not an address of this docket")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func allowedHosts(addresses []string) map[string]bool {
	allowed := map[string]bool{}
	for _, address := range addresses {
		allowed[strings.ToLower(address)] = true
		if host, port, err := net.SplitHostPort(address); err == nil {
			allowed["localhost:"+port] = true
			if port == "80" {
				allowed[strings.ToLower(host)] = true
			}
		}
	}
	return allowed
}

// isJSON reports whether the request's Content-Type is application/json.
func isJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

// writeBodyError answers a body that could not be decoded: 413 when it was
// over the cap, else 400.
func writeBodyError(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("body is over %d bytes", maxBodyBytes))
		return
	}
	writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
}

// oneLineViolation returns the text of the rule value breaks as the named
// field, or "": at most limit bytes and no control characters.
func oneLineViolation(field, value string, limit int) string {
	if v := lengthViolation(field, value, limit); v != "" {
		return v
	}
	for _, c := range value {
		if unicode.IsControl(c) || unicode.In(c, unicode.Zl, unicode.Zp) {
			return fmt.Sprintf("%s must not contain control characters such as line breaks or tabs.", field)
		}
	}
	return ""
}

// lengthViolation returns the text of the rule value breaks as the named
// field, or "": at most limit bytes.
func lengthViolation(field, value string, limit int) string {
	if len(value) > limit {
		return fmt.Sprintf("%s is %d bytes; the limit is %d.", field, len(value), limit)
	}
	return ""
}
