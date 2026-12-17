package cli

import "golang.org/x/sys/unix"

const getTermios = unix.TIOCGETA
const setTermios = unix.TIOCSETA

// flushTermios also discards input that has not been read.
const flushTermios = unix.TIOCSETAF
