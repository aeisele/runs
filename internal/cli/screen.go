package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"runs/internal/model"
)

type screen struct {
	size    func() (int, int)
	key     func() (string, error)
	restore func()
}

// pickConfiguration draws on out, an already opened terminal screen, and
// restores the terminal before returning. It returns false on cancellation.
func pickConfiguration(ctx context.Context, term *screen, out io.Writer, r inventory, specs []model.RunSpec, o options) (string, string, bool) {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	defer term.restore()
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l")
	defer fmt.Fprint(out, "\x1b[0m\x1b[?25h\x1b[?1049l")
	p := newPicker(r, o)
	p.specs = specs
	width, height := 0, 0
	redraw := true
	for ctx.Err() == nil {
		w, h := term.size()
		if w <= 0 || h <= 0 {
			w, h = 80, 24
		}
		if redraw || w != width || h != height {
			width, height = w, h
			if _, err := io.WriteString(out, p.frame(w, h)); err != nil {
				break
			}
			redraw = false
		}
		key, err := term.key()
		if err != nil {
			break
		}
		if key == "" {
			continue
		}
		if p.handle(key) {
			if p.accepted && ctx.Err() == nil {
				return p.action(), strconv.Itoa(p.rows[p.cursor].Index), true
			}
			break
		}
		redraw = true
	}
	return "", "", false
}

type picker struct {
	inventory
	specs                          []model.RunSpec
	rows                           []model.Summary
	actions                        []string
	cursor, offset, page, tab      int
	filter, digits                 string
	editing, accepted, trust, tiny bool
	// ignore mirrors --ignore-unsupported. runnable hides entries that
	// static diagnostics block under the current flags.
	ignore, runnable bool
}

func newPicker(r inventory, o options) *picker {
	actions := []string{o.command}
	if o.command == "" {
		actions = []string{"show", "plan", "run", "debug"}
	}
	return &picker{inventory: r, rows: r.Configurations, actions: actions, trust: o.trust, ignore: o.overrides.IgnoreUnsupported, page: 1}
}

func (p *picker) action() string { return p.actions[p.tab] }

func (p *picker) canLaunch(s model.Summary) bool {
	switch s.Status {
	case model.Supported, model.Deferred:
		return true
	case model.Unsupported:
		return p.ignore && model.Ignorable(s.Diagnostics)
	}
	return false
}

// Filters only hide rows. Entries keep their numbers from the full list.
func (p *picker) filterRows() {
	p.rows = nil
	p.cursor, p.offset = 0, 0
	filter := strings.ToLower(p.filter)
	for _, s := range p.Configurations {
		if strings.Contains(strings.ToLower(s.Name), filter) && (!p.runnable || p.canLaunch(s)) {
			p.rows = append(p.rows, s)
		}
	}
}

func backspace(s string) string {
	_, n := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-n]
}

// A true result leaves the picker. Selection is always an explicit Enter.
func (p *picker) handle(k string) bool {
	if k == "\x03" || k == "\x04" {
		return true
	}
	if p.tiny {
		return k == "esc" || k == "q"
	}
	if p.editing {
		switch k {
		case "esc":
			p.filter = ""
			p.editing = false
		case "\r", "\n":
			p.editing = false
			return false
		case "up", "down":
			p.editing = false
			return p.handle(k)
		case "\b", "\x7f":
			p.filter = backspace(p.filter)
		case "\x15":
			p.filter = ""
		default:
			if ch, n := utf8.DecodeRuneInString(k); n != len(k) || !unicode.IsPrint(ch) || len(p.filter) >= 256 {
				return false
			}
			p.filter += k
		}
		p.filterRows()
		return false
	}
	switch k {
	case "q":
		return true
	case "esc":
		if p.digits != "" {
			p.digits = ""
			return false
		}
		if p.filter == "" {
			return true
		}
		p.filter = ""
		p.filterRows()
	case "/":
		p.editing = true
	case "b":
		p.runnable = !p.runnable
		p.filterRows()
	case "up", "k":
		p.cursor--
	case "down", "j":
		p.cursor++
	case "pgup":
		p.cursor -= p.page
	case "pgdn":
		p.cursor += p.page
	case "home", "g":
		p.cursor = 0
	case "end", "G":
		p.cursor = len(p.rows) - 1
	case "left":
		p.tab = (p.tab + len(p.actions) - 1) % len(p.actions)
	case "right", "\t":
		p.tab = (p.tab + 1) % len(p.actions)
	case "s", "p", "r", "d":
		for i, a := range p.actions {
			if a[:1] == k {
				p.tab = i
			}
		}
	case "\r", "\n":
		if len(p.rows) == 0 || p.digits != "" && p.digits != strconv.Itoa(p.rows[p.cursor].Index) {
			return false
		}
		p.accepted = true
		return true
	default:
		if k == "\x7f" || k == "\b" {
			p.digits = backspace(p.digits)
		} else if len(k) == 1 && k >= "0" && k <= "9" && len(p.digits) < 18 {
			p.digits += k
		} else {
			return false
		}
		for i, s := range p.rows {
			if strconv.Itoa(s.Index) == p.digits {
				p.cursor = i
				break
			}
		}
		return false
	}
	p.cursor = max(0, min(p.cursor, len(p.rows)-1))
	p.digits = ""
	return false
}

// Clip before styling and reserve a cell at the right edge to avoid
// autowrap. Account for combining marks and wide CJK/emoji cells.
func fit(s string, width int) string {
	var b strings.Builder
	for _, c := range s {
		size := 1
		switch {
		case unicode.Is(unicode.Mn, c):
			size = 0
		case c >= 0x1100 && c <= 0x115f || c >= 0x2e80 && c <= 0xa4cf || c >= 0xac00 && c <= 0xd7a3 || c >= 0xf900 && c <= 0xfaff || c >= 0xff01 && c <= 0xff60 || c >= 0x1f300:
			size = 2
		}
		if width < size {
			break
		}
		width -= size
		b.WriteRune(c)
	}
	return b.String() + strings.Repeat(" ", max(0, width))
}

func (p *picker) frame(width, height int) string {
	width = min(width-1, 160)
	height = min(height, 60)
	p.tiny = width < 33 || height < 9
	if p.tiny {
		return "\x1b[H\x1b[J" + fit("Enlarge terminal or q to quit", max(0, width))
	}
	roomy := height >= 15 && width >= 54
	p.page = height - 8
	if roomy {
		p.page -= 5
	}
	p.offset = max(0, min(p.offset, len(p.rows)-p.page))
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+p.page {
		p.offset = p.cursor - p.page + 1
	}
	const reset = "\x1b[0m"
	accent, muted, highlight, heading := "\x1b[1;36m", "\x1b[2m", "\x1b[1;7;36m", "\x1b[1m"
	if os.Getenv("NO_COLOR") != "" {
		accent, highlight = heading, "\x1b[7m"
	}
	var b strings.Builder
	row := 0
	line := func(style, text string) {
		row++
		fmt.Fprintf(&b, "\x1b[%d;1H%s%s%s\x1b[K", row, style, fit(text, width), reset)
	}
	title := fmt.Sprintf("  runs   %d/%d   %s", len(p.rows), len(p.Configurations), display(p.Root))
	if roomy {
		line(highlight, title)
		line("", "")
	} else {
		line(accent, title)
	}
	var tabs []string
	for _, a := range p.actions {
		name := strings.ToUpper(a[:1]) + a[1:]
		if a == p.action() {
			name = "[ " + name + " ]"
		}
		tabs = append(tabs, name)
	}
	actions := "  " + strings.Join(tabs, "  ")
	if p.action() == "run" || p.action() == "debug" {
		if p.trust {
			actions += "   --trust"
		} else {
			actions += "   needs --trust"
		}
	}
	line(heading, actions)
	prompt := "  / Filter by name"
	if p.filter != "" || p.editing {
		prompt = "  / " + p.filter
	}
	if p.editing {
		prompt += "▏"
	}
	if p.runnable {
		prompt += "   · runnable only"
	}
	if p.digits != "" {
		prompt = "  # " + p.digits
		if len(p.rows) == 0 || p.digits != strconv.Itoa(p.rows[p.cursor].Index) {
			prompt += "   No matching number"
		}
	}
	line(accent, prompt)
	if roomy {
		line("", "")
	}
	columns := func(prefix, name, kind, status string) string {
		if width < 54 {
			return prefix + name
		}
		return prefix + fit(name, width-41) + " " + fit(kind, 13) + " " + status
	}
	line(muted, columns("     #   ", "Name", "Kind", "Status"))
	for i := p.offset; i < p.offset+p.page; i++ {
		if i >= len(p.rows) {
			msg := ""
			if i == 0 && p.runnable && p.filter == "" {
				msg = "  Nothing is runnable. Press b to show all entries."
			} else if i == 0 {
				msg = "  No matches. Esc clears the filter, b shows all entries."
			}
			line("", msg)
			continue
		}
		s := p.rows[i]
		mark, style := " ", ""
		if i == p.cursor {
			mark, style = "›", highlight
		}
		line(style, columns(fmt.Sprintf(" %s %4d  ", mark, s.Index), display(s.Name), kind(s), statusText(s)))
	}
	source, desc, preview := "", "", ""
	if len(p.rows) > 0 {
		s := p.rows[p.cursor]
		source = "  " + display(s.ID)
		if s.Workspace != "" {
			source = "  Private (" + s.Workspace + ")   " + display(s.ID)
		}
		desc = "  " + kind(s) + "  ·  " + statusText(s)
		preview = "  " + display(s.Name)
		if s.Index < len(p.specs) {
			spec := p.specs[s.Index]
			switch {
			case s.JUnit != nil:
				preview += "   ·   " + display(s.JUnit.Target())
			case spec.Application != nil:
				preview += "   ·   " + display(spec.Application.MainClass)
			case spec.Build != nil:
				preview += "   ·   " + display(spec.Build.WorkingDir)
			}
		}
		if len(s.Diagnostics) > 0 && p.ignore && model.Ignorable(s.Diagnostics) {
			var fields []string
			for _, d := range s.Diagnostics {
				fields = append(fields, d.Field)
			}
			desc = "  Ignoring " + display(strings.Join(fields, ", "))
		} else if len(s.Diagnostics) > 0 {
			d := s.Diagnostics[0]
			desc = "  " + display(strings.TrimSpace(d.Field+"  "+d.Message))
		} else if p.action() == "debug" && (s.Kind == "gradle" || s.Kind == "maven") {
			desc = "  Debug requires a JVM configuration."
		} else if p.action() == "debug" || p.action() == "run" {
			desc = "  Review the project, then retry with --trust to launch."
			if p.trust {
				desc = "  Enter will execute repository code."
			}
		} else if roomy && s.Status == model.Deferred {
			desc = "  Gradle will resolve the runtime after launch is authorized."
		}
	}
	if roomy {
		line(muted, strings.Repeat("─", width))
		line(heading, preview)
	}
	line(muted, source)
	line("", desc)
	if p.editing {
		line(accent, "  Type to filter   Enter done")
		line(muted, "  Esc clear   Ctrl-U erase")
	} else {
		hint := "  ↑↓ Move   Enter " + p.action()
		if len(p.actions) > 1 {
			hint += "   ←→ Action"
		}
		line(accent, hint)
		toggle := "b Runnable only"
		if p.runnable {
			toggle = "b Show all"
		}
		line(muted, "  / Filter   "+toggle+"   0-9 Jump   q Quit   PgUp/PgDn Scroll")
	}
	if height < 60 {
		b.WriteString("\x1b[J")
	}
	return b.String()
}
