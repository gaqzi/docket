// Package web holds the compiled Elm page the docket binary serves.
package web

import _ "embed"

// App is the compiled Elm app, built from web/src into app.js before go build.
//
//go:embed app.js
var App []byte

// Style is the stylesheet that holds every colour of the page.
//
//go:embed style.css
var Style []byte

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
