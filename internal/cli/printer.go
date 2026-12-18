package cli

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"unicode"
)

// Styles are SGR parameters from the 16 color palette, so that they follow
// the terminal's theme. Text always says what a color means.
const (
	bold   = "1"
	dim    = "2"
	green  = "32"
	yellow = "33"
	cyan   = "36"
	red    = "1;31"
)

// printer writes text for people. It styles and wraps only on a terminal.
// Redirected output stays plain, with one item per line.
type printer struct {
	io.Writer
	color bool
	// tty is set on any terminal, width only if its size is known.
	tty   bool
	width int
}

func newPrinter(w io.Writer) printer {
	p := printer{Writer: w}
	f, ok := w.(*os.File)
	if !ok || !terminal(f) {
		return p
	}
	p.tty = true
	p.width, _ = terminalSize(f)
	if colorWanted() {
		p.Writer, p.color = styledOutput(f)
	}
	return p
}

// to returns a printer with the same layout that writes to w.
func (p printer) to(w io.Writer) printer {
	p.Writer = w
	return p
}

func colorWanted() bool {
	term := os.Getenv("TERM")
	return os.Getenv("NO_COLOR") == "" && term != "dumb" && (term != "" || runtime.GOOS == "windows")
}

func (p printer) style(code, s string) string {
	if !p.color || code == "" || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// valueColumn aligns the values of show, doctor and the launch steps.
const valueColumn = 18

func (p printer) row(indent int, label, value string) {
	pad := strings.Repeat(" ", max(1, valueColumn-indent-cells(label)))
	fmt.Fprintln(p, strings.Repeat(" ", indent)+p.style(dim, label)+pad+value)
}

// wrap joins words with spaces. On a terminal it breaks lines between words
// and indents the rest. Text starts at column start. more marks the end of
// every broken line. A word is never split. One that is too long for the
// indentation starts further left, and can still exceed a narrow terminal.
func (p printer) wrap(words []string, start, indent int, more string) string {
	if p.width <= 0 {
		return strings.Join(words, " ")
	}
	available := p.width - 1 - cells(more)
	limit := min(available, 100)
	var b strings.Builder
	column := start
	for i, word := range words {
		size := cells(word)
		if i > 0 && column+1+size > limit {
			column = indent
			if size <= available {
				column = min(indent, available-size)
			}
			b.WriteString(more + "\n" + strings.Repeat(" ", column))
		} else if i > 0 {
			b.WriteByte(' ')
			column++
		}
		b.WriteString(word)
		column += size
	}
	return b.String()
}

// prose splits text at spaces, but keeps usage such as [--port N] and quoted
// names such as "My App" together.
func prose(s string) []string {
	var words []string
	depth, start, quoted := 0, 0, false
	for i, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case r == '[':
			depth++
		case r == ']':
			depth--
		case r == ' ' && depth <= 0 && !quoted:
			words = append(words, s[start:i])
			start = i + 1
		}
	}
	return append(words, s[start:])
}

// gap separates diagnostics on stderr from stdout if both share a terminal.
func gap(out, stderr printer) {
	if out.tty && stderr.tty {
		fmt.Fprintln(stderr)
	}
}

// cells is the terminal width of text. Account for combining marks and
// wide CJK and emoji characters.
func cells(s string) int {
	n := 0
	for _, r := range s {
		n += runeCells(r)
	}
	return n
}

func runeCells(c rune) int {
	switch {
	case unicode.In(c, unicode.Mn, unicode.Me):
		return 0
	case unicode.Is(wideSymbols, c):
		return 2
	case c >= 0x1100 && c <= 0x115f || c >= 0x2e80 && c <= 0xa4cf || c >= 0xac00 && c <= 0xd7a3 || c >= 0xf900 && c <= 0xfaff || c >= 0xff01 && c <= 0xff60 || c >= 0x1f300:
		return 2
	}
	return 1
}

// wideSymbols are the emoji and symbols with East Asian Width W outside the
// blocks that runeCells covers.
var wideSymbols = &unicode.RangeTable{
	R16: []unicode.Range16{
		{0x231a, 0x231b, 1}, {0x2329, 0x232a, 1}, {0x23e9, 0x23ec, 1}, {0x23f0, 0x23f0, 1}, {0x23f3, 0x23f3, 1}, {0x25fd, 0x25fe, 1},
		{0x2614, 0x2615, 1}, {0x2630, 0x2637, 1}, {0x2648, 0x2653, 1}, {0x267f, 0x267f, 1}, {0x268a, 0x268f, 1}, {0x2693, 0x2693, 1},
		{0x26a1, 0x26a1, 1}, {0x26aa, 0x26ab, 1}, {0x26bd, 0x26be, 1}, {0x26c4, 0x26c5, 1}, {0x26ce, 0x26ce, 1}, {0x26d4, 0x26d4, 1},
		{0x26ea, 0x26ea, 1}, {0x26f2, 0x26f3, 1}, {0x26f5, 0x26f5, 1}, {0x26fa, 0x26fa, 1}, {0x26fd, 0x26fd, 1}, {0x2705, 0x2705, 1},
		{0x270a, 0x270b, 1}, {0x2728, 0x2728, 1}, {0x274c, 0x274c, 1}, {0x274e, 0x274e, 1}, {0x2753, 0x2755, 1}, {0x2757, 0x2757, 1},
		{0x2795, 0x2797, 1}, {0x27b0, 0x27b0, 1}, {0x27bf, 0x27bf, 1}, {0x2b1b, 0x2b1c, 1}, {0x2b50, 0x2b50, 1}, {0x2b55, 0x2b55, 1},
	},
	R32: []unicode.Range32{
		{0x1f004, 0x1f004, 1}, {0x1f0cf, 0x1f0cf, 1}, {0x1f18e, 0x1f18e, 1}, {0x1f191, 0x1f19a, 1}, {0x1f200, 0x1f202, 1}, {0x1f210, 0x1f23b, 1},
		{0x1f240, 0x1f248, 1}, {0x1f250, 0x1f251, 1}, {0x1f260, 0x1f265, 1},
	},
}
