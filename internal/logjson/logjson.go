// Package logjson is how encoding/json/v2 writes docket's log and its state
// files. Give Writing to every call that encodes a line's data, a line or a state
// file. What is written today is read by encoding/json/v2's defaults; how older
// data is read is log.Old.
package logjson

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// Writing takes a byte that is not UTF-8 as U+FFFD, and sorts the names of a map,
// so that the same lines always give the same state files.
var Writing = json.JoinOptions(jsontext.AllowInvalidUTF8(true), json.Deterministic(true))
