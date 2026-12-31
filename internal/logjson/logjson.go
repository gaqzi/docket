// Package logjson is how encoding/json/v2 writes and reads docket's log and its
// state files, which stay byte for byte as encoding/json wrote them. Give one of
// these to every call that encodes or decodes a line's data, a line or a state
// file.
package logjson

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// Writing keeps what is written as it was: <, > and & and U+2028 escaped, U+FFFD
// for a byte that is not UTF-8, raw values' texts as they are, the names of a map
// sorted and null for a list or a map that was never set.
var Writing = json.JoinOptions(
	jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true),
	jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true), jsontext.PreserveRawStrings(true),
	json.Deterministic(true), json.FormatNilSliceAsNull(true), json.FormatNilMapAsNull(true),
)

// Reading takes every line written before: one with a byte that is not UTF-8,
// which is read as U+FFFD, or with a name twice, of which the last counts.
var Reading = json.JoinOptions(jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))
