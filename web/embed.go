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
//go:embed style/Kit/base.css
//go:embed style/Page/guide.css
//go:embed style/Kit/text.css
//go:embed style/Kit/controls.css
//go:embed style/Page/bar.css
//go:embed style/Threads/card.css
//go:embed style/Threads/stack.css
//go:embed style/Sessions/rename.css
//go:embed style/Sessions/remove.css
//go:embed style/Sessions/last-messages.css
//go:embed style/Work/work.css
//go:embed style/Backlog/backlog.css
//go:embed style/Page/modals.css
//go:embed style/Reports/report.css
//go:embed style/Sessions/start.css
//go:embed style/Page/keys.css
//go:embed style/Threads/lost-thread.css
//go:embed style/Page/bead-title.css
//go:embed style/Feed/feed.css
//go:embed style/Trends/trends.css
//go:embed style/Kit/code.css
var styleFiles embed.FS

// StyleNames is the order Style holds the files in, which decides which of two
// rules of the same weight wins.
var StyleNames = []string{
	"Kit/base.css",
	"Page/guide.css",
	"Kit/text.css",
	"Kit/controls.css",
	"Page/bar.css",
	"Threads/card.css",
	"Threads/stack.css",
	"Sessions/rename.css",
	"Sessions/remove.css",
	"Sessions/last-messages.css",
	"Work/work.css",
	"Backlog/backlog.css",
	"Page/modals.css",
	"Reports/report.css",
	"Sessions/start.css",
	"Page/keys.css",
	"Threads/lost-thread.css",
	"Page/bead-title.css",
	"Feed/feed.css",
	"Trends/trends.css",
	"Kit/code.css",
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
