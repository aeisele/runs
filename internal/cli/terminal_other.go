//go:build !linux && !darwin && !windows

package cli

import (
	"io"
	"os"
)

func terminal(any) bool                         { return false }
func terminalSize(*os.File) (int, int)          { return 0, 0 }
func styledOutput(f *os.File) (io.Writer, bool) { return f, false }
func openScreen(in, out *os.File) *screen       { return nil }
func openKeys(*os.File, bool) *screen           { return nil }
