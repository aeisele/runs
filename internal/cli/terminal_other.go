//go:build !linux && !darwin && !windows

package cli

import "os"

func terminal(any) bool                   { return false }
func openScreen(in, out *os.File) *screen { return nil }
func openKeys(*os.File, bool) *screen     { return nil }
