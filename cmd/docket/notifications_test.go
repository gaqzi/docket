package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"testing"
)

func TestRun_a_host_flag_name_gets_the_notification_key_on_the_board(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, loopbackOnly, "-host", "docket.example.ts.net", "-port", port)
	r.waitForLines(t, 1)
	req, err := http.NewRequestWithContext(t.Context(), "GET", "http://127.0.0.1:"+port+"/api/board", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "docket.example.ts.net:" + port

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var got struct {
		Notifications struct {
			Key string `json:"key"`
		} `json:"notifications"`
	}
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^B[A-Za-z0-9_-]{86}$`).MatchString(got.Notifications.Key) {
		t.Fatalf("expected the board at the -host name to carry the public key, got %q", got.Notifications.Key)
	}
}
