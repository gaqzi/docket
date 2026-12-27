package richtext_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/richtext"
)

// pairs gives the class and text of each token.
func pairs(tokens []richtext.Token) [][2]string {
	var out [][2]string
	for _, tok := range tokens {
		out = append(out, [2]string{tok.Class, tok.Text})
	}

	return out
}

// merged joins adjacent tokens of one class.
func merged(tokens [][2]string) [][2]string {
	var out [][2]string
	for _, tok := range tokens {
		if last := len(out) - 1; last >= 0 && out[last][0] == tok[0] {
			out[last][1] += tok[1]
			continue
		}
		out = append(out, tok)
	}

	return out
}

// requireColoured fails if no token has a class.
func requireColoured(t *testing.T, tokens [][2]string) {
	t.Helper()

	coloured := slices.ContainsFunc(tokens, func(tok [2]string) bool { return tok[0] != "" })
	require.True(t, coloured, "expected at least one token with a class, got %q", tokens)
}

// goFileTokens are the tokens of the Go sample whose lines end in eol.
func goFileTokens(eol string) [][2]string {
	return [][2]string{
		{"kn", "package"}, {"w", " "}, {"nx", "cart"}, {"w", eol + eol},
		{"cm", "/* a" + eol + "   b */"}, {"w", eol},
		{"kd", "func"}, {"w", " "}, {"nf", "f"}, {"p", "()"}, {"w", " "}, {"p", "{"}, {"w", eol + "\t"},
		{"nx", "x"}, {"w", " "}, {"o", ":="}, {"w", " "}, {"nf", "g"}, {"p", "("},
		{"s", "`r" + eol + "s`"}, {"p", ","}, {"w", " "}, {"nf", "h"}, {"p", "())"}, {"w", " "},
		{"c1", "// c"}, {"w", eol}, {"p", "}"}, {"w", eol},
	}
}

func TestFileTokens_AGoFileHasItsTokensMergedByClassAndItsTextExact(t *testing.T) {
	longest := "// " + strings.Repeat("a", 256<<10-3)
	tests := []struct {
		name string
		body string
		want [][2]string
	}{
		{
			name: "lines ending in LF",
			body: "package cart\n\n/* a\n   b */\nfunc f() {\n\tx := g(`r\ns`, h()) // c\n}\n",
			want: goFileTokens("\n"),
		},
		{
			name: "lines ending in CRLF",
			body: "package cart\r\n\r\n/* a\r\n   b */\r\nfunc f() {\r\n\tx := g(`r\r\ns`, h()) // c\r\n}\r\n",
			want: goFileTokens("\r\n"),
		},
		{
			name: "CRLF and no final line ending",
			body: "func f() {\r\n\t// c\r\n}",
			want: [][2]string{
				{"kd", "func"}, {"w", " "}, {"nf", "f"}, {"p", "()"}, {"w", " "}, {"p", "{"}, {"w", "\r\n\t"},
				{"c1", "// c"}, {"w", "\r\n"}, {"p", "}"},
			},
		},
		{
			name: "exactly 256 KiB",
			body: longest,
			want: [][2]string{{"c1", longest}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := richtext.NewColourer(time.Minute).FileTokens("web/cart.go", tt.body)

			gotPairs := pairs(got)
			same := reflect.DeepEqual(tt.want, gotPairs)
			require.True(t, same, "expected the Go tokens %.2000q, got %.2000q", tt.want, gotPairs)
		})
	}
}

func TestFileTokens_TheNameGivesTheLanguageOfACodeBlock(t *testing.T) {
	const (
		goCode     = "func main() {}"
		jsonCode   = `{"a": [1, true, null]}`
		bashCode   = "if true; then echo \"$HOME\"; fi # c"
		pythonCode = "def f(x):\n    return None  # c"
		jsCode     = "const a = () => `x${1}`; // c"
		tsCode     = "interface A { x: number }"
		htmlCode   = "<p class=\"a\">b</p><!-- c -->"
		cssCode    = "a { color: #fff; }"
		diffCode   = "--- a\n+++ b\n@@ -1 +1 @@\n-x\n+y"
		tomlCode   = "[a]\nb = \"c\" # d"
		iniCode    = "[a]\nb = c\n; d"
		dockerCode = "FROM alpine\nRUN echo hi # c"
		phpCode    = "<?php echo \"a\"; // c"
		reactCode  = "const a = <b c=\"d\">e</b>;"
		hsCode     = "main :: IO ()\nmain = putStrLn \"a\" -- c"
		ocamlCode  = "let f x = match x with _ -> \"a\" (* c *)"
		cmakeCode  = "set(A \"b\") # c\nif(A)\nendif()"
	)
	tests := []struct {
		path     string
		language string
		body     string
	}{
		{"a.go", "go", goCode},
		{"a.json", "json", jsonCode},
		{"a.sh", "bash", bashCode},
		{"a.bash", "bash", bashCode},
		{"a.py", "python", pythonCode},
		{"a.js", "javascript", jsCode},
		{"a.mjs", "javascript", jsCode},
		{"a.cjs", "javascript", jsCode},
		{"a.ts", "typescript", tsCode},
		{"a.html", "html", htmlCode},
		{"a.htm", "html", htmlCode},
		{"a.css", "css", cssCode},
		{"a.rs", "rust", "fn main() { let x: u8 = 1; } // c"},
		{"a.diff", "diff", diffCode},
		{"a.patch", "diff", diffCode},
		{"a.toml", "toml", tomlCode},
		{"a.elm", "elm", "module A exposing (b)\n\nb = \"c\" -- d"},
		{"a.nix", "nix", "{ pkgs }: let a = \"b\"; in a # c"},
		{"a.ini", "ini", iniCode},
		{"Dockerfile", "dockerfile", dockerCode},
		{"app.dockerfile", "dockerfile", dockerCode},
		{"a.php", "php", phpCode},
		{"a.xml", "xml", "<?xml version=\"1.0\"?><a b=\"c\"/><!-- d -->"},
		{"a.jsx", "jsx", reactCode},
		{"a.tsx", "tsx", reactCode},
		{"a.hs", "haskell", hsCode},
		{"a.ml", "ocaml", ocamlCode},
		{"a.mli", "ocaml", ocamlCode},
		{"a.scala", "scala", "object A { val b: Int = 1 } // c"},
		{"a.r", "r", "f <- function(x) { TRUE } # c"},
		{"a.dart", "dart", "void main() { var a = 'b'; } // c"},
		{"a.cmake", "cmake", cmakeCode},
		{"CMakeLists.txt", "cmake", cmakeCode},
		{"a.lisp", "lisp", "(defun f (x) \"a\") ; c"},
		{"a.awk", "awk", "BEGIN { print \"a\" } # c"},
		{"CART.GO", "go", goCode},
		{"app.DockerFile", "dockerfile", dockerCode},
		{"/srv/shop.yaml/web/a.Py", "python", pythonCode},
		{"deploy/Dockerfile", "dockerfile", dockerCode},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			want := merged(tokensOf(t, render(t, "```"+tt.language+"\n"+tt.body+"\n```")))
			requireColoured(t, want)

			got := richtext.NewColourer(time.Minute).FileTokens(tt.path, tt.body)

			require.Equal(t, want, pairs(got), "expected %q to be coloured as a %s block", tt.path, tt.language)
		})
	}
}

func TestFileTokens_IsNilForAFileShownPlain(t *testing.T) {
	code := "func main() {}"
	tests := []struct {
		name string
		path string
		body string
	}{
		{"yaml", "a.yaml", code},
		{"markdown", "a.md", code},
		{"c", "a.c", code},
		{"text", "a.txt", code},
		{"no extension", "notes", code},
		{"a file named as a language", "go", code},
		{"a lower case dockerfile", "dockerfile", "FROM alpine"},
		{"a longer name than Dockerfile", "MyDockerfile", "FROM alpine"},
		{"a lower case cmakelists", "cmakelists.txt", "set(A b)"},
		{"a folder with a listed extension", "a.go/notes", code},
		{"an empty body", "a.go", ""},
		{"a byte over 256 KiB", "a.go", "// " + strings.Repeat("a", 256<<10-2)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := richtext.NewColourer(time.Minute).FileTokens(tt.path, tt.body)

			none := got == nil
			require.True(t, none, "expected no tokens for %q, got %d tokens", tt.path, len(got))
		})
	}
}

func TestColourer_Close_leaves_a_file_asked_for_afterwards_plain(t *testing.T) {
	c := richtext.NewColourer(time.Minute)

	c.Close()

	require.Nil(t, c.FileTokens("a.go", "func main() {}"), "expected no tokens after Close")
}
