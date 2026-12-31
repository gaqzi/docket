// What the tests of reports share: the parts of a report, posting one and
// reading what was filed.

package server_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logjson"
)

const reportBuild = "abc123"

// part is one multipart part: a file when filename is set, else a field.
type part struct {
	name     string
	filename string
	content  string
}

func text(content string) part { return part{name: "text", content: content} }

func page(content string) part { return part{name: "page", content: content} }

func file(filename, content string) part {
	return part{name: "files", filename: filename, content: content}
}

const pageJSON = `{"model":{"page":"p1","typed":{"c1":"maybe 80"}},"messages":[{"type":"Started"},{"type":"AnswerTyped","card":"c1","answer":"maybe 80"}],"scroll":{"x":0,"y":120}}`

// postReport sends a multipart report with the Docket-Page header set to page.
func (e *env) postReport(pageID string, parts ...part) reply {
	e.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, p := range parts {
		var err error
		var dst io.Writer
		if p.filename != "" {
			dst, err = w.CreateFormFile(p.name, p.filename)
		} else {
			dst, err = w.CreateFormField(p.name)
		}
		require.NoError(e.t, err, "expected the part %s to be made", p.name)
		_, err = io.WriteString(dst, p.content)
		require.NoError(e.t, err, "expected the part %s to be written", p.name)
	}
	require.NoError(e.t, w.Close(), "expected the form to be finished")
	req, err := http.NewRequest("POST", e.srv.URL+"/api/reports", &body)
	require.NoError(e.t, err, "expected the report request to be made")
	req.Header.Set("Content-Type", w.FormDataContentType())
	if pageID != "" {
		req.Header.Set("Docket-Page", pageID)
	}
	res, err := e.srv.Client().Do(req)
	require.NoError(e.t, err, "expected the report to be answered")
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(e.t, err, "expected the report's reply to be read")
	return reply{status: res.StatusCode, body: string(b)}
}

func (e *env) fileReport(parts ...part) reply {
	e.t.Helper()
	return e.postReport("p1", parts...)
}

// reportFolderNames lists the folders under the reports folder.
func (e *env) reportFolderNames() []string {
	e.t.Helper()
	entries, err := os.ReadDir(e.reports)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	require.NoError(e.t, err, "expected the reports folder to be readable")
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (e *env) readFile(path string) string {
	e.t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(e.t, err, "expected the file to be readable")
	return string(b)
}

// filedData is the data of a report.filed line, decoded for comparison.
type filedData struct {
	ID          string   `json:"id"`
	Text        string   `json:"text"`
	Build       string   `json:"build"`
	Attachments []string `json:"attachments"`
	Model       any      `json:"model"`
	Messages    any      `json:"messages"`
	Scroll      any      `json:"scroll"`
}

func decodeFiled(t *testing.T, raw string) filedData {
	t.Helper()
	var d filedData
	require.NoError(t, json.Unmarshal([]byte(raw), &d, logjson.Reading), "expected the report data to be JSON, got %q", raw)
	return d
}

func wantFiled(id, text string, attachments ...string) filedData {
	if attachments == nil {
		attachments = []string{}
	}
	return filedData{
		ID: id, Text: text, Build: reportBuild, Attachments: attachments,
		Model:    map[string]any{"page": "p1", "typed": map[string]any{"c1": "maybe 80"}},
		Messages: []any{map[string]any{"type": "Started"}, map[string]any{"type": "AnswerTyped", "card": "c1", "answer": "maybe 80"}},
		Scroll:   map[string]any{"x": float64(0), "y": float64(120)},
	}
}

// wantLine is the data of a report.filed line written in the folder format for a
// page that sent no commit: no model, messages or scroll key, the folder marker
// and the page-commit format.
func wantLine(id, text string, attachments ...string) map[string]any {
	if attachments == nil {
		attachments = []string{}
	}
	names := make([]any, len(attachments))
	for i, a := range attachments {
		names[i] = a
	}
	return map[string]any{"id": id, "text": text, "build": reportBuild, "attachments": names, "page": "folder", "pageCommit": "unknown", "format": "page-commit"}
}

// folderEntries lists the names inside one report's folder.
func (e *env) folderEntries(id string) []string {
	e.t.Helper()
	entries, err := os.ReadDir(filepath.Join(e.reports, id))
	require.NoError(e.t, err, "expected the folder of report %s to be readable", id)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}
