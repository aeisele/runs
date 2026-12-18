package cli

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// A child shares the console, so its mode must not change.
func TestStyledConsoleRestoresMode(t *testing.T) {
	f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no console", err)
	}
	defer f.Close()
	output := windows.Handle(f.Fd())
	var original uint32
	if err := windows.GetConsoleMode(output, &original); err != nil {
		t.Skip("no console", err)
	}
	defer windows.SetConsoleMode(output, original)
	for _, mode := range []uint32{original &^ windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING, original | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING} {
		if err := windows.SetConsoleMode(output, mode); err != nil {
			t.Skip("no virtual terminal support", err)
		}
		w, styled := styledOutput(f)
		if !styled {
			t.Fatal("no styled output on a capable console")
		}
		if n, err := w.Write([]byte("\x1b[1m\x1b[0m")); n != 8 || err != nil {
			t.Fatal(n, err)
		}
		var after uint32
		if err := windows.GetConsoleMode(output, &after); err != nil || after != mode {
			t.Fatalf("mode %#x became %#x, %v", mode, after, err)
		}
	}
	// Use another handle. The deferred restoration still needs this one.
	closed, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if _, err := (styledConsole{closed}).Write([]byte("x")); err == nil {
		t.Fatal("a closed console accepted text")
	}
}

func TestConsoleKeyNames(t *testing.T) {
	for _, tc := range []struct {
		down     bool
		vk, char uint16
		want     string
	}{
		{true, 0x59, 'y', "y"},
		{true, 0x0d, '\r', "\r"},
		{true, 0x1b, 27, "esc"},
		{true, 0x26, 0, "up"},
		{true, 0x70, 0, "vk112"}, // F1
		{true, 0x2e, 0, "vk46"},  // Delete
		{true, 0x10, 0, ""},      // Shift
		{false, 0x59, 'y', ""},   // release
	} {
		if got := keyName(tc.down, tc.vk, tc.char); got != tc.want {
			t.Errorf("%+v => %q, want %q", tc, got, tc.want)
		}
	}
}
