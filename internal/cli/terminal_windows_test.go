package cli

import "testing"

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
