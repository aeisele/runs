//go:build linux || darwin

package cli

import (
	"errors"
	"io"
	"os"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

func terminal(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), getTermios)
	return err == nil
}

// terminalSize returns columns and rows, or 0 if they are unknown.
func terminalSize(f *os.File) (int, int) {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}

// styledOutput returns a writer for text with SGR sequences.
func styledOutput(f *os.File) (io.Writer, bool) { return f, true }

func openScreen(in, out *os.File) *screen {
	s := openKeys(in, false)
	if s != nil {
		s.size = func() (int, int) { return terminalSize(out) }
	}
	return s
}

// openKeys reads single keys without echo. Unlike openScreen it needs no
// output capabilities, so it also serves the launch prompt.
func openKeys(in *os.File, discard bool) *screen {
	fd := int(in.Fd())
	original, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return nil
	}
	mode := *original
	mode.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG | unix.IEXTEN
	// With istrip a stray byte such as 0xf9 would arrive as y. Carriage
	// return translation stays, so input queued for a child still ends
	// its lines as the child expects.
	mode.Iflag &^= unix.IXON | unix.IXOFF | unix.ISTRIP
	mode.Cc[unix.VMIN], mode.Cc[unix.VTIME] = 1, 0
	request := uint(setTermios)
	if discard {
		// Input typed before this point was translated with the old
		// flags and before any question was shown.
		request = flushTermios
	}
	if unix.IoctlSetTermios(fd, request, &mode) != nil {
		return nil
	}
	return &screen{
		restore: func() { unix.IoctlSetTermios(fd, setTermios, original) },
		key:     func() (string, error) { return readKey(fd) },
	}
}

// Read one key only, with a short timeout to distinguish Esc from a
// cursor sequence. Poll periodically so cancellation and resizes work
// without a background reader competing with the child for stdin. An empty
// result means no input. Unknown sequences are returned raw, so a prompt
// can treat them as a key.
func readKey(fd int) (string, error) {
	var buf [32]byte
	n, timeout := 0, 120
	for n < len(buf) {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		ready, err := unix.Poll(fds, timeout)
		if errors.Is(err, unix.EINTR) && n > 0 {
			continue
		}
		if errors.Is(err, unix.EINTR) || ready == 0 && err == nil {
			// A lone Escape is a key. Return any other partial input raw,
			// so a prompt cannot overlook it.
			if n == 1 && buf[0] == 27 {
				return "esc", nil
			}
			return string(buf[:n]), nil
		}
		if err != nil {
			return "", err
		}
		read, err := unix.Read(fd, buf[n:n+1])
		if err != nil {
			return "", err
		}
		if read == 0 {
			return "", io.EOF
		}
		i := n
		n++
		if buf[0] != 27 {
			if utf8.FullRune(buf[:n]) {
				return string(buf[:n]), nil
			}
		} else if (i == 1 && buf[i] != '[' && buf[i] != 'O') || (i >= 2 && buf[i] >= 0x40 && buf[i] <= 0x7e) {
			if key, ok := escapes[string(buf[1:n])]; ok {
				return key, nil
			}
			return string(buf[:n]), nil
		}
		timeout = 60
	}
	return string(buf[:n]), nil
}

var escapes = map[string]string{
	"[A": "up", "[B": "down", "[C": "right", "[D": "left",
	"OA": "up", "OB": "down", "OC": "right", "OD": "left",
	"[H": "home", "[F": "end", "OH": "home", "OF": "end", "[Z": "left",
	"[1~": "home", "[4~": "end", "[5~": "pgup", "[6~": "pgdn",
}
