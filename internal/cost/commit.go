// Whether a command of the Bash tool commits.

package cost

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// valueOptions are the options of git, before its subcommand, whose value is
// the next word.
var valueOptions = []string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env"}

// beforeProgram are the words that may stand before the program a command runs:
// those of the shell, and programs that run another.
var beforeProgram = []string{"!", "{", "if", "then", "elif", "else", "while", "until", "do",
	"time", "env", "timeout", "command", "exec", "nohup", "sudo"}

// valuesBefore are the options of those programs whose value is the next word.
var valuesBefore = map[string][]string{"env": {"-u", "-C"}, "timeout": {"-s", "-k"}, "sudo": {"-u"}}

// commits reports whether the shell command runs git with the subcommand
// commit, itself or through a program that runs another.
func commits(command string) bool {
	return slices.ContainsFunc(commandsOf(command), func(words []string) bool {
		words = fromProgram(words)
		if len(words) == 0 || filepath.Base(words[0]) != "git" {
			return false
		}
		rest := words[1:]
		for len(rest) > 1 && strings.HasPrefix(rest[0], "-") {
			if slices.Contains(valueOptions, rest[0]) {
				rest = rest[1:]
			}
			rest = rest[1:]
		}
		return len(rest) > 0 && rest[0] == "commit"
	})
}

// fromProgram returns the words of a command from the program it runs: past
// what may stand before it, and that one's options, numbers and variables. Of
// nix, the program is the one after "--command" or "-c".
func fromProgram(words []string) []string {
	// before is the latest of beforeProgram, whose options those after it are.
	before := ""
	for len(words) > 0 {
		word := words[0]
		switch {
		case word == "nix":
			at := slices.IndexFunc(words, func(w string) bool { return w == "--command" || w == "-c" })
			if at < 0 {
				return nil
			}
			words = words[at+1:]
		case slices.Contains(valuesBefore[before], word):
			words = words[min(2, len(words)):]
		case slices.Contains(beforeProgram, word):
			before, words = word, words[1:]
		case strings.HasPrefix(word, "-"), strings.Contains(word, "="), unicode.IsDigit(rune(word[0])):
			words = words[1:]
		default:
			return words
		}
	}
	return nil
}

// deepest is how many substitutions, each in the one before, are read: reading
// one takes stack, which a command without this limit could use up.
const deepest = 100

// shellReader splits a shell command into its commands, each in its words, as
// far as telling a commit needs it: quotes, escapes, comments, substitutions,
// sums, redirections and heredocs.
type shellReader struct {
	rest     string
	commands [][]string
	// depth is how many substitutions what is being read is in.
	depth   int
	tooDeep bool
}

// shellList is what is being read of the commands of the whole command, or of
// one substitution in it.
type shellList struct {
	words []string
	word  strings.Builder
	// heredocs are the closing lines of those that start on the next line.
	heredocs []string
	// redirected says that the next word is where a redirection goes, and no
	// word of the command.
	redirected bool
	// open counts the "(" not yet closed.
	open int
}

// commandsOf returns the commands of the shell command; none when its
// substitutions are more than deepest deep.
func commandsOf(command string) [][]string {
	r := shellReader{rest: command}
	// A ")" that closes nothing, as in a case, ends one list only.
	for r.rest != "" {
		r.list()
	}
	if r.tooDeep {
		return nil
	}
	return r.commands
}

// list reads commands up to the ")" that closes the list, or to the end.
func (r *shellReader) list() {
	l := &shellList{}
	defer r.endCommand(l)
	for r.rest != "" {
		c := r.take()
		switch c {
		case ' ', '\t':
			l.endWord()
		case '\n':
			r.endCommand(l)
			r.skipHeredocs(l)
		case ';', '&', '|':
			r.endCommand(l)
		case '(':
			r.endCommand(l)
			l.open++
		case ')':
			if l.open == 0 {
				return
			}
			r.endCommand(l)
			l.open--
		case '\'':
			r.quoted(l)
		case '"':
			r.doubleQuoted(l)
		case '\\':
			r.escaped(l)
		case '$':
			r.dollar(l)
		case '#':
			r.hash(l)
		case '<':
			r.redirect(l)
		case '>':
			l.endWord()
			l.redirected = true
		default:
			l.word.WriteByte(c)
		}
	}
}

// take takes the next byte off the rest, which is not empty.
func (r *shellReader) take() byte {
	c := r.rest[0]
	r.rest = r.rest[1:]
	return c
}

func (l *shellList) endWord() {
	if l.word.Len() == 0 {
		return
	}
	if !l.redirected {
		l.words = append(l.words, l.word.String())
	}
	l.redirected = false
	l.word.Reset()
}

func (r *shellReader) endCommand(l *shellList) {
	l.endWord()
	l.redirected = false
	if len(l.words) > 0 {
		r.commands = append(r.commands, l.words)
		l.words = nil
	}
}

// quoted reads the rest of a word in single quotes.
func (r *shellReader) quoted(l *shellList) {
	text, rest, _ := strings.Cut(r.rest, "'")
	l.word.WriteString(text)
	r.rest = rest
}

// doubleQuoted reads the rest of a word in double quotes.
func (r *shellReader) doubleQuoted(l *shellList) {
	for r.rest != "" {
		switch c := r.take(); c {
		case '"':
			return
		case '\\':
			r.escaped(l)
		case '$':
			r.dollar(l)
		default:
			l.word.WriteByte(c)
		}
	}
}

// escaped takes the next byte as it is; a newline so taken joins two lines.
func (r *shellReader) escaped(l *shellList) {
	if r.rest == "" {
		return
	}
	if c := r.take(); c != '\n' {
		l.word.WriteByte(c)
	}
}

// dollar reads what a "$" starts: a sum, whose "<<" is a shift, a substitution,
// whose commands are read as any, or else a part of the word. The "$" stays in
// the word, which is then not empty.
func (r *shellReader) dollar(l *shellList) {
	l.word.WriteByte('$')
	switch {
	case strings.HasPrefix(r.rest, "(("):
		r.skipSum()
	case strings.HasPrefix(r.rest, "("):
		r.take()
		r.substitution()
	}
}

// substitution reads the commands of a substitution, or ends the reading at one
// that is too deep.
func (r *shellReader) substitution() {
	if r.depth == deepest {
		r.tooDeep, r.rest = true, ""
		return
	}
	r.depth++
	r.list()
	r.depth--
}

// skipSum skips up to the ")" that closes the "(" the rest starts with.
func (r *shellReader) skipSum() {
	open := 0
	for r.rest != "" {
		switch r.take() {
		case '(':
			open++
		case ')':
			open--
		}
		if open == 0 {
			return
		}
	}
}

// hash skips a comment, which a "#" starts at the start of a word.
func (r *shellReader) hash(l *shellList) {
	if l.word.Len() > 0 {
		l.word.WriteByte('#')
		return
	}
	if end := strings.IndexByte(r.rest, '\n'); end >= 0 {
		r.rest = r.rest[end:]
		return
	}
	r.rest = ""
}

// redirect reads what a "<" starts: of a heredoc, "<<", it notes the closing
// line.
func (r *shellReader) redirect(l *shellList) {
	l.endWord()
	after, isHeredoc := strings.CutPrefix(r.rest, "<")
	if !isHeredoc {
		l.redirected = true
		return
	}
	// "<<<" hands a word in, and starts no heredoc.
	if word, isString := strings.CutPrefix(after, "<"); isString {
		r.rest = word
		return
	}
	after = strings.TrimLeft(strings.TrimPrefix(after, "-"), " \t")
	end := strings.IndexAny(after, " \t\n;&|()<>")
	if end < 0 {
		end = len(after)
	}
	l.heredocs = append(l.heredocs, strings.Trim(after[:end], `'"\`))
	r.rest = after[end:]
}

// skipHeredocs skips the lines of the heredocs that start here, which are no
// commands.
func (r *shellReader) skipHeredocs(l *shellList) {
	for _, closing := range l.heredocs {
		for r.rest != "" {
			line, rest, _ := strings.Cut(r.rest, "\n")
			r.rest = rest
			if strings.TrimLeft(line, "\t") == closing {
				break
			}
		}
	}
	l.heredocs = nil
}
