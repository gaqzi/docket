package request_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/request"
)

func TestOneLineViolation_refuses_a_value_with_a_character_that_breaks_a_line(t *testing.T) {
	cases := []struct {
		name  string
		value string
	}{
		{"the first C0 control", "a\x00b"},
		{"a line feed", "a\nb"},
		{"a carriage return", "a\rb"},
		{"a tab", "a\tb"},
		{"an escape", "a\x1bb"},
		{"the last C0 control", "a\x1fb"},
		{"delete", "a\x7fb"},
		{"the first C1 control", "a\u0080b"},
		{"next line", "a\u0085b"},
		{"the last C1 control", "a\u009fb"},
		{"a line separator", "a\u2028b"},
		{"a paragraph separator", "a\u2029b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := request.OneLineViolation("name", c.value, 80)

			require.Equal(t, "name must not contain control characters such as line breaks or tabs.", got,
				"expected a value with %s refused", c.name)
		})
	}
}

func TestOneLineViolation_accepts_a_value_of_other_characters(t *testing.T) {
	cases := []struct {
		name  string
		value string
	}{
		{"plain text with a space and a tilde", "high tide ~"},
		{"letters outside ASCII", "Bj\u00f6rn \u6f6e"},
		{"an emoji", "\U0001F30A"},
		{"a backslash before an n", `a\nb`},
		{"quotes", `"moon" 'tide'`},
		{"a no-break space", "a\u00a0b"},
		{"a zero width space", "a\u200bb"},
		{"a right-to-left override", "a\u202eb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := request.OneLineViolation("name", c.value, 80)

			require.Empty(t, got, "expected a value with %s accepted", c.name)
		})
	}
}
