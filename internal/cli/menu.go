package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Use ordinary terminal line editing. Read only through the newline so a
// subsequent child inherits every byte following the user's selection.
func readChoice(ctx context.Context, in io.Reader) string {
	done := make(chan string, 1)
	go func() {
		var line strings.Builder
		var b [1]byte
		for line.Len() < 4096 {
			if _, err := io.ReadFull(in, b[:]); err != nil {
				break
			}
			if b[0] == '\n' {
				done <- strings.TrimSpace(line.String())
				return
			}
			line.WriteByte(b[0])
		}
		done <- ""
	}()
	select {
	case <-ctx.Done():
		return ""
	case line := <-done:
		return line
	}
}

func choose(ctx context.Context, in io.Reader, w io.Writer, r inventory, command string) (string, string, bool) {
	const pageSize = 10
	rows := r.Configurations
	offset := 0
	fmt.Fprintf(w, "\n  runs  ·  %s\n", display(r.Root))
	for {
		fmt.Fprintln(w)
		if len(rows) == 0 {
			fmt.Fprintln(w, "No matching names. Enter / to clear the filter.")
		} else {
			table(w, rows[offset:min(offset+pageSize, len(rows))], true)
		}
		if len(rows) > pageSize {
			fmt.Fprintf(w, "\n%d–%d of %d   n next   b back\n", offset+1, min(offset+pageSize, len(rows)), len(rows))
		}
		if command == "" {
			fmt.Fprintln(w, "\n<number> Show   p <number> Plan   r <number> Run")
		} else {
			fmt.Fprintf(w, "\nEnter the number to %s.\n", command)
		}
		fmt.Fprint(w, "/text filter   / reset   q or Enter cancel\n› ")
		line := readChoice(ctx, in)
		switch {
		case line == "" || line == "q":
			return "", "", false
		case strings.HasPrefix(line, "/"):
			filter := strings.ToLower(strings.TrimSpace(line[1:]))
			rows = nil
			for _, s := range r.Configurations {
				if strings.Contains(strings.ToLower(s.Name), filter) {
					rows = append(rows, s)
				}
			}
			offset = 0
			continue
		case line == "n" && offset+pageSize < len(rows):
			offset += pageSize
			continue
		case line == "b" && offset > 0:
			offset -= pageSize
			continue
		}
		action := command
		if action == "" {
			action = "show"
			if strings.HasPrefix(line, "r ") {
				action, line = "run", strings.TrimSpace(line[2:])
			} else if strings.HasPrefix(line, "p ") {
				action, line = "plan", strings.TrimSpace(line[2:])
			}
		}
		for _, s := range rows {
			if line == strconv.Itoa(s.Index) {
				return action, line, true
			}
		}
		fmt.Fprintln(w, "Choose a listed number or change the filter.")
	}
}
