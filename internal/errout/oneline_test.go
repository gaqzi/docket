package errout_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/errout"
)

func TestOneLine_writes_each_character_that_breaks_a_line_as_its_escape(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"the first C0 control", "a\x00b", `a\x00b`},
		{"a line feed", "a\nb", `a\nb`},
		{"a carriage return", "a\rb", `a\rb`},
		{"a tab", "a\tb", `a\tb`},
		{"an escape", "a\x1b[31m", `a\x1b[31m`},
		{"the last C0 control", "a\x1fb", `a\x1fb`},
		{"delete", "a\x7fb", `a\x7fb`},
		{"the first C1 control", "a\u0080b", `a\u0080b`},
		{"next line", "a\u0085b", `a\u0085b`},
		{"the last C1 control", "a\u009fb", `a\u009fb`},
		{"a line separator", "a\u2028b", `a\u2028b`},
		{"a paragraph separator", "a\u2029b", `a\u2029b`},
		{"several in a row and at both ends", "\r\n/work\n", `\r\n/work\n`},
		{"a byte that is not UTF-8, in a text where nothing breaks a line", "a\xffb", "a\ufffdb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := errout.OneLine(c.in)

			require.Equal(t, c.want, got, "expected OneLine to escape %s", c.name)
		})
	}
}

func TestOneLine_leaves_every_other_character_as_it_is(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"nothing", ""},
		{"plain text with a space and a tilde", "/work/tides ~"},
		{"letters outside ASCII", "Bj\u00f6rn \u6f6e"},
		{"an emoji", "\U0001F30A"},
		{"a backslash before an n", `a\nb`},
		{"quotes", `"moon" 'tide'`},
		{"a no-break space, the first after C1", "a\u00a0b"},
		{"a soft hyphen", "a\u00adb"},
		{"a zero width space", "a\u200bb"},
		{"a right-to-left override", "a\u202eb"},
		{"a byte order mark", "a\ufeffb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := errout.OneLine(c.in)

			require.Equal(t, c.in, got, "expected OneLine to leave %s", c.name)
		})
	}
}

func TestBreaksLine_reports_control_characters_and_line_and_paragraph_separators(t *testing.T) {
	cases := []struct {
		name string
		in   rune
		want bool
	}{
		{"the first C0 control", 0x00, true},
		{"a tab", '\t', true},
		{"a line feed", '\n', true},
		{"a carriage return", '\r', true},
		{"an escape", 0x1b, true},
		{"the last C0 control", 0x1f, true},
		{"a space", ' ', false},
		{"a tilde", '~', false},
		{"delete", 0x7f, true},
		{"the first C1 control", 0x80, true},
		{"next line", 0x85, true},
		{"the last C1 control", 0x9f, true},
		{"a no-break space", 0xa0, false},
		{"a zero width space", 0x200b, false},
		{"a line separator", 0x2028, true},
		{"a paragraph separator", 0x2029, true},
		{"a right-to-left override", 0x202e, false},
		{"a byte order mark", 0xfeff, false},
		{"a letter outside ASCII", '\u00f6', false},
		{"an emoji", '\U0001F30A', false},
		{"a backslash", '\\', false},
		{"a quote", '"', false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := errout.BreaksLine(c.in)

			require.Equal(t, c.want, got, "expected BreaksLine of %s", c.name)
		})
	}
}
