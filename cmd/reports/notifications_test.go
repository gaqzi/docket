package main_test

import (
	"path/filepath"
	"testing"
)

func TestReports_shows_the_line_that_holds_the_keys_with_its_keys_left_out(t *testing.T) {
	const at = "2026-01-02T03:04:05Z"
	const key = "c2VjcmV0LXNpZ25pbmcta2V5LW9mLWRvY2tldC0zMmI"
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	writeLog(t, logFile,
		logLine(1, at, "notifications.keys", `{"private":"`+key+`"}`),
		logLine(2, at, "report.filed", `{"id":"r1","text":"look","build":"abc123","attachments":[]}`))

	got := run(t, bareEnv(t.TempDir()), "--log", logFile)

	requireContains(t, "stdout", got.stdout, "notifications.keys s1 (keys left out)")
	requireOmits(t, "stdout", got.stdout, key[:16])
	requireOmits(t, "stderr", got.stderr, key[:16])
}

func TestReports_shows_a_line_about_a_device_with_the_device_left_out_but_its_host(t *testing.T) {
	const at = "2026-01-02T03:04:05Z"
	const (
		endpoint = "https://push.example/ZW5kcG9pbnQ"
		p256dh   = "BHAyNTZkaC1vZi1kZXZpY2U"
		auth     = "YXV0aC1zZWNyZXQ"
		change   = "p1-change-7"
		device   = `"endpoint":"` + endpoint + `","p256dh":"` + p256dh + `","auth":"` + auth + `","change":"` + change + `","format":"change"`
	)
	cases := []struct {
		name   string
		action string
		data   string
		want   string
	}{
		{"a host", "notifications.on", `{"host":"docket.example",` + device + `}`, "notifications.on s1 (host docket.example)"},
		{"a host with a control character", "notifications.on", `{"host":"docket\u001b[2J",` + device + `}`, `docket\x1b[2J`},
		{"no host", "notifications.on", `{` + device + `}`, "notifications.on s1 (device left out)"},
		{"a host that is no text", "notifications.on", `{"host":7,` + device + `}`, "notifications.on s1 (device left out)"},
		{"data that is not an object", "notifications.on", `"` + endpoint + `"`, "notifications.on s1 (device left out)"},
		{"a device turned off", "notifications.off", `{"endpoint":"` + endpoint + `","change":"` + change + `","format":"change"}`,
			"notifications.off s1 (device left out)"},
		{"a device turned off with no change id", "notifications.off", `{"endpoint":"` + endpoint + `"}`,
			"notifications.off s1 (device left out)"},
		{"a device turned off, with a host", "notifications.off", `{"host":"docket.example",` + device + `}`,
			"notifications.off s1 (host docket.example)"},
		{"a device forgotten", "notifications.forgotten", `{"endpoint":"` + endpoint + `"}`,
			"notifications.forgotten s1 (device left out)"},
		{"a device forgotten, with a host", "notifications.forgotten", `{"host":"docket.example",` + device + `}`,
			"notifications.forgotten s1 (host docket.example)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			logFile := filepath.Join(t.TempDir(), "log.jsonl")
			writeLog(t, logFile,
				logLine(1, at, c.action, c.data),
				logLine(2, at, "report.filed", `{"id":"r1","text":"look","build":"abc123","attachments":[]}`))

			got := run(t, bareEnv(t.TempDir()), "--log", logFile)

			requireContains(t, "stdout", got.stdout, c.want)
			requireOmits(t, "stdout", got.stdout, endpoint, p256dh[:8], auth, change, "\x1b")
			requireOmits(t, "stderr", got.stderr, endpoint, p256dh[:8], auth, change, "\x1b")
		})
	}
}
