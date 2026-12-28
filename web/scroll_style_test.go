package web_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/web"
)

// The page scrolls by numbers that web/src/Kit/Scroll.elm repeats from the style.
// Each number must be found exactly once, so that one which moved, was set
// again or changed its form fails the test.
const (
	syncRoomConstant    = `(?m)^syncRoom =\n +(\d+(?:\.\d+)?)$`
	panelBorderConstant = `(?m)^panelBorder =\n +(\d+(?:\.\d+)?)$`

	syncRoomProperty = `--sync-room\s*:([^;}]*)`
	// The px number beside the reload bar's height, which roomKept measures.
	syncRoomValue = `^\s*calc\((\d+(?:\.\d+)?)px \+ var\(--reload-bar-height\)\)\s*$`

	filePanelRule = `(?m)^\.file-panel \{([^}]*)\}`
	// A rule's selector list and its declarations, without the @media around it.
	styleRule = `([^{}]*)\{([^{}]*)\}`
	// border, border-top, border-width and border-top-width, whatever their value.
	topBorderProperty = `(?:^|;)\s*border(?:-top)?(?:-width)?\s*:([^;]*)`
	// Of the value's widths the first is the top's.
	topBorderValue = `^\s*(\d+(?:\.\d+)?)px\b`
)

func TestSyncRoom_MatchesTheStylesSyncRoomWithoutTheReloadBar(t *testing.T) {
	value := onlyMatch(t, style(), syncRoomProperty, "--sync-room declaration in web.Style")
	styled := onlyMatch(t, value, syncRoomValue, "px number beside the reload bar's height in --sync-room")

	scrolled := onlyMatch(t, scrollElm(t), syncRoomConstant, "syncRoom number in web/src/Kit/Scroll.elm")

	require.Equal(t, styled, scrolled, "expected syncRoom in web/src/Kit/Scroll.elm (actual) to equal the px number of --sync-room in web/style/ (expected)")
}

func TestPanelBorder_MatchesTheFilePanelsTopBorder(t *testing.T) {
	rule := onlyMatch(t, style(), filePanelRule, ".file-panel rule in web.Style")
	value := onlyMatch(t, rule, topBorderProperty, "top border declaration in the .file-panel rule")
	styled := onlyMatch(t, value, topBorderValue, "leading px width in .file-panel's top border declaration")
	onlyMatch(t, filePanelDeclarations(style()), topBorderProperty, "top border declaration in all the rules whose selector ends in .file-panel")

	scrolled := onlyMatch(t, scrollElm(t), panelBorderConstant, "panelBorder number in web/src/Kit/Scroll.elm")

	require.Equal(t, styled, scrolled, "expected panelBorder in web/src/Kit/Scroll.elm (actual) to equal the width of .file-panel's top border in web/style/ (expected)")
}

// style is the served stylesheet without its comments.
func style() string {
	return regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(web.Style), "")
}

// filePanelDeclarations joins what every rule declares, also one inside an
// @media block, whose selector list has a selector ending in .file-panel.
func filePanelDeclarations(css string) string {
	var declarations []string
	for _, rule := range regexp.MustCompile(styleRule).FindAllStringSubmatch(css, -1) {
		for selector := range strings.SplitSeq(rule[1], ",") {
			if strings.HasSuffix(strings.TrimSpace(selector), ".file-panel") {
				declarations = append(declarations, rule[2])
				break
			}
		}
	}
	return strings.Join(declarations, ";")
}

func scrollElm(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile("src/Kit/Scroll.elm")
	require.NoError(t, err, "expected to read web/src/Kit/Scroll.elm")
	return string(source)
}

// onlyMatch is what the pattern's group holds at its one match in text.
func onlyMatch(t *testing.T, text, pattern, what string) string {
	t.Helper()
	matches := regexp.MustCompile(pattern).FindAllStringSubmatch(text, -1)
	require.Len(t, matches, 1, "expected to find exactly one %s", what)
	return matches[0][1]
}
