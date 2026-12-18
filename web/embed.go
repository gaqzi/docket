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
