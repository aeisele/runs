//go:build linux || darwin

package cli

import (
	"os"
	"testing"
)

// The prompt must see unknown escape sequences as keys. An Escape typed
// quickly before n used to vanish, leaving a following Enter to confirm.
func TestReadKeySequences(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	// Partial sequences and characters time out as nonempty keys.
	for input, want := range map[string]string{"\x1bn": "\x1bn", "\x1b[A": "up", "\x1b[99~": "\x1b[99~", "y": "y", "ä": "ä", "\x1b": "esc", "\x1b[": "\x1b[", "\x1b[1": "\x1b[1", "\xc3": "\xc3"} {
		if _, err := w.WriteString(input); err != nil {
			t.Fatal(err)
		}
		if got, err := readKey(int(r.Fd())); err != nil || got != want {
			t.Errorf("%q => %q, %v (want %q)", input, got, err, want)
		}
	}
	if got, err := readKey(int(r.Fd())); got != "" || err != nil {
		t.Fatalf("no input => %q, %v", got, err)
	}
}
