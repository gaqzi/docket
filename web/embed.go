// Package web holds the compiled Elm page the docket binary serves.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"os"
)

// App is the compiled Elm app, built from web/src into app.js before go build.
//
//go:embed app.js
var App []byte

// Style is the stylesheet that holds every colour of the page: the files in
// web/style, joined in the order of StyleNames with a blank line between two.
var Style = joinStyle()

// styleFiles embeds each file by name, so that a missing one fails the build.
//
//go:embed style/base.css
//go:embed style/guide.css
//go:embed style/text.css
//go:embed style/card.css
//go:embed style/stack.css
//go:embed style/last-messages.css
//go:embed style/stack-send.css
//go:embed style/bar.css
//go:embed style/backlog-bar.css
//go:embed style/start.css
//go:embed style/stack-started.css
//go:embed style/work-about.css
//go:embed style/stack-mark.css
//go:embed style/bar-notice.css
//go:embed style/report.css
//go:embed style/bar-sync.css
//go:embed style/card-unsent.css
//go:embed style/guide-bar.css
//go:embed style/controls.css
//go:embed style/report-list.css
//go:embed style/panels.css
//go:embed style/keys.css
//go:embed style/lost-thread.css
//go:embed style/panels-bead.css
//go:embed style/bead-title.css
//go:embed style/keys-guide.css
//go:embed style/panels-file.css
//go:embed style/work.css
//go:embed style/backlog.css
//go:embed style/work-session.css
//go:embed style/work-buttons.css
//go:embed style/rename.css
//go:embed style/last-messages-send.css
//go:embed style/work-unit.css
//go:embed style/work-phone.css
//go:embed style/bar-narrow.css
//go:embed style/feed.css
//go:embed style/code.css
//go:embed style/remove.css
var styleFiles embed.FS

// StyleNames is the order Style holds the files in, which decides which of two
// rules of the same weight wins.
var StyleNames = []string{
	"base.css",
	"guide.css",
	"text.css",
	"card.css",
	"stack.css",
	"last-messages.css",
	"stack-send.css",
	"bar.css",
	"backlog-bar.css",
	"start.css",
	"stack-started.css",
	"work-about.css",
	"stack-mark.css",
	"bar-notice.css",
	"report.css",
	"bar-sync.css",
	"card-unsent.css",
	"guide-bar.css",
	"controls.css",
	"report-list.css",
	"panels.css",
	"keys.css",
	"lost-thread.css",
	"panels-bead.css",
	"bead-title.css",
	"keys-guide.css",
	"panels-file.css",
	"work.css",
	"backlog.css",
	"work-session.css",
	"work-buttons.css",
	"rename.css",
	"last-messages-send.css",
	"work-unit.css",
	"work-phone.css",
	"bar-narrow.css",
	"feed.css",
	"code.css",
	"remove.css",
}

func joinStyle() []byte {
	files := make([][]byte, len(StyleNames))
	for i, name := range StyleNames {
		file, err := styleFiles.ReadFile("style/" + name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "joinStyle: %v\n", err)
			panic("invariant: every name in StyleNames is embedded")
		}
		files[i] = file
	}
	return bytes.Join(files, []byte("\n"))
}

// Manifest is the web app manifest that lets a phone install the page.
//
//go:embed manifest.webmanifest
var Manifest []byte

// Icon180 is the 180 by 180 pixel PNG icon, linked as apple-touch-icon.
//
//go:embed icon-180.png
var Icon180 []byte

// Icon192 is the manifest's 192 by 192 pixel PNG icon.
//
//go:embed icon-192.png
var Icon192 []byte

// Icon512 is the manifest's 512 by 512 pixel PNG icon.
//
//go:embed icon-512.png
var Icon512 []byte

// ServiceWorker is the script that shows a pushed notification and keeps the
// page's files, to bring the page up when the server cannot be reached.
//
//go:embed sw.js
var ServiceWorker []byte
