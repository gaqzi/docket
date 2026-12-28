package server

import (
	"errors"
	"fmt"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"docket/internal/request"
)

// maxBodyBytes caps the JSON body of a request that carries one, and a hand-off
// file; errHandOffTooLarge, the message logged for a larger one, says 1 MiB.
const maxBodyBytes = 1 << 20

var sessionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

var changePattern = regexp.MustCompile(`^[A-Za-z0-9:-]{1,80}$`)

// guardHosts refuses a request whose Host, or a POST whose Origin, is not one
// of the addresses the docket listens on or localhost on one of their ports,
// or one of httpsHosts. It also refuses a GET under /debug/pprof/ that comes
// from another site. No response, a refusal included, may be shown in a frame.
func guardHosts(addresses, httpsHosts []string, next http.Handler) http.Handler {
	allowed := allowedHosts(addresses)
	for _, host := range httpsHosts {
		allowed[strings.ToLower(host)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forbidFraming(w.Header())
		if !allowed[strings.ToLower(r.Host)] {
			request.Refuse(w, http.StatusForbidden, "host "+r.Host+" is not an address of this docket")
			return
		}
		if origin := r.Header.Get("Origin"); r.Method == http.MethodPost && origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !allowed[strings.ToLower(u.Host)] {
				request.Refuse(w, http.StatusForbidden, "origin "+origin+" is not an address of this docket")
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/debug/pprof/") && fromAnotherSite(r, allowed) {
			request.Refuse(w, http.StatusForbidden, "profiles are not served to another site")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// forbidFraming keeps a browser from showing the response in a frame, where
// another site could steer the owner's clicks onto the page.
func forbidFraming(header http.Header) {
	header.Set("Content-Security-Policy", "frame-ancestors 'none'")
	header.Set("X-Frame-Options", "DENY")
}

// fromAnotherSite reports whether the request shows it comes from a page on
// another site: Sec-Fetch-Site is anything but absent, same-origin or none, or
// an Origin or Referer names a host that is not allowed.
func fromAnotherSite(r *http.Request, allowed map[string]bool) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return true
	}
	for _, name := range []string{"Origin", "Referer"} {
		value := r.Header.Get(name)
		if value == "" {
			continue
		}
		u, err := url.Parse(value)
		if err != nil || !allowed[strings.ToLower(u.Host)] {
			return true
		}
	}
	return false
}

// maxProfileSeconds is the longest CPU profile or trace a request may ask for.
const maxProfileSeconds = 60

// limitProfileSeconds answers 400 to a request whose seconds query is present
// but is not a number pprof would parse, is not finite, or is over
// maxProfileSeconds.
func limitProfileSeconds(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if v := r.URL.Query().Get("seconds"); v != "" {
			n, err := strconv.ParseFloat(v, 64)
			switch {
			case err != nil || math.IsInf(n, 0) || math.IsNaN(n):
				request.Refuse(w, http.StatusBadRequest, fmt.Sprintf("seconds is %s; it must be a number of at most %d.", v, maxProfileSeconds))
				return
			case n > maxProfileSeconds:
				request.Refuse(w, http.StatusBadRequest, fmt.Sprintf("seconds is %s; the limit is %d.", v, maxProfileSeconds))
				return
			}
		}
		next(w, r)
	}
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
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		request.Refuse(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("body is over %d bytes", maxBodyBytes))
		return
	}
	request.Refuse(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
}

// oneLineViolation returns the text of the rule value breaks as the named
// field, or "": at most limit bytes and no control characters.
func oneLineViolation(field, value string, limit int) string {
	if v := lengthViolation(field, value, limit); v != "" {
		return v
	}
	for _, c := range value {
		if isLineBreakOrControl(c) {
			return fmt.Sprintf("%s must not contain control characters such as line breaks or tabs.", field)
		}
	}
	return ""
}

// isLineBreakOrControl reports whether c is a control character or a Unicode
// line or paragraph separator, either of which can break a one-line value.
func isLineBreakOrControl(c rune) bool {
	return unicode.IsControl(c) || unicode.In(c, unicode.Zl, unicode.Zp)
}

// lengthViolation returns the text of the rule value breaks as the named
// field, or "": at most limit bytes.
func lengthViolation(field, value string, limit int) string {
	if len(value) > limit {
		return fmt.Sprintf("%s is %d bytes; the limit is %d.", field, len(value), limit)
	}
	return ""
}
