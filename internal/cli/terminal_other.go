//go:build !linux && !darwin && !windows

package cli

func terminal(any) bool { return false }
