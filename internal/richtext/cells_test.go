package richtext_test

import (
	"encoding/json"
	"strings"
	"testing"

	"docket/internal/richtext"
)

func TestTableCells_IsTheSumOverRunsOfMostPipesPlusOneTimesLines(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"empty text", "", 0},
		{"only blank lines", "\n\n", 0},
		{"three lines with no pipe", "a\nb\nc", 3},
		{"trailing newline adds no line", "a\nb\n", 2},
		{"a table of two columns", "|a|b|\n|-|-|\n|1|2|", 12},
		{"the line with most pipes sets the width", "|\n||||\na", 15},
		{"two pipes cost three", "|a|", 3},
		{"two runs apart by a blank line add up", "a|b\nc|d\n\n|a|\n|b|", 10},
		{"a line of spaces and a tab is blank", "a\n  \t\nb", 2},
		{"a line of a carriage return is blank", "a\r\n\r\nb", 2},
		{"a form feed line is not blank, so one run", "a\n\f\nb", 3},
		{"a vertical tab line is not blank", "a\n\v\nb", 3},
		{"a no-break space line is not blank", "\u00a0", 1},
		{"a next line character line is not blank", "a\n\u0085\nb", 3},
		{"an em space line is not blank", "a\n\u2003\nb", 3},
		{"a quote marker line is not blank", "a\n>\nb", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := richtext.TableCells(tt.src)

			if got != tt.want {
				t.Fatalf("expected TableCells of %q to be %d, got %d", tt.src, tt.want, got)
			}
		})
	}
}

func TestPlainText_IsOneParagraphOfTheLinesApartByBreaks(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"one line", "a"},
		{"lines apart by breaks", "a\nb"},
		{"markdown stays text", "**a**\n- b"},
		{"trailing newline is dropped", "a\nb\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(richtext.PlainText(tt.src))
			if err != nil {
				t.Fatalf("encode the blocks: %v", err)
			}
			var got any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("decode the blocks: %v", err)
			}

			requirePlainParagraph(t, got, tt.src)
		})
	}

	t.Run("empty text is an empty non-nil slice", func(t *testing.T) {
		if blocks := richtext.PlainText(""); blocks == nil || len(blocks) != 0 {
			t.Fatalf("expected an empty non-nil slice, got %#v", blocks)
		}
	})
}

func TestMarkdown_OverABoundIsWhatPlainTextReturns(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"over 20000 bytes", strings.Repeat("x\n", 10001)},
		{"cost over 4096", "x\n:-\n" + strings.Repeat("a\n", 4990)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, err := json.Marshal(richtext.PlainText(tt.src))
			if err != nil {
				t.Fatalf("encode the plain blocks: %v", err)
			}

			got, err := json.Marshal(richtext.Markdown(tt.src))
			if err != nil {
				t.Fatalf("encode the markdown blocks: %v", err)
			}

			if string(want) != string(got) {
				t.Fatalf("expected Markdown to return what PlainText returns for %.40q", tt.src)
			}
		})
	}
}

func TestCost_IsTheTableCellsOfATextMarkdownParses(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		wantCells int
		want      int
	}{
		{"empty text", "", 0, 0},
		{"a short table", "|a|b|\n|-|-|\n|1|2|", 12, 12},
		{"exactly 20000 bytes", strings.Repeat("a\n", 10000), 10000, 10000},
		{"20001 bytes is never parsed", strings.Repeat("a\n", 10000) + "b", 10001, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if cells := richtext.TableCells(tt.src); cells != tt.wantCells {
				t.Fatalf("expected the fixture to have %d table cells, got %d", tt.wantCells, cells)
			}

			got := richtext.Cost(tt.src)

			if got != tt.want {
				t.Fatalf("expected Cost of a text of %d bytes to be %d, got %d", len(tt.src), tt.want, got)
			}
		})
	}
}
