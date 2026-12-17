package cli

import "golang.org/x/sys/unix"

const getTermios = unix.TCGETS
const setTermios = unix.TCSETS

// flushTermios also discards input that has not been read.
const flushTermios = unix.TCSETSF
