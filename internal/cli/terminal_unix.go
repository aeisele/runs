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

func openScreen(in, out *os.File) *screen {
	fd := int(in.Fd())
	original, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return nil
	}
	mode := *original
	mode.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG | unix.IEXTEN
	mode.Iflag &^= unix.IXON | unix.IXOFF
	mode.Cc[unix.VMIN], mode.Cc[unix.VTIME] = 1, 0
	if unix.IoctlSetTermios(fd, setTermios, &mode) != nil {
		return nil
	}
	return &screen{
		restore: func() { unix.IoctlSetTermios(fd, setTermios, original) },
		size: func() (int, int) {
			ws, err := unix.IoctlGetWinsize(int(out.Fd()), unix.TIOCGWINSZ)
			if err != nil {
				return 0, 0
			}
			return int(ws.Col), int(ws.Row)
		},
		key: func() (string, error) { return readKey(fd) },
	}
}

// Read one key only, with a short timeout to distinguish Esc from a
// cursor sequence. Poll periodically so cancellation and resizes work
// without a background reader competing with the child for stdin.
func readKey(fd int) (string, error) {
	var buf [32]byte
	timeout := 120
	for i := range buf {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, timeout)
		if errors.Is(err, unix.EINTR) || n == 0 && err == nil {
			if i == 1 && buf[0] == 27 {
				return "esc", nil
			}
			return "", nil
		}
		if err != nil {
			return "", err
		}
		n, err = unix.Read(fd, buf[i:i+1])
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "", io.EOF
		}
		if buf[0] != 27 {
			if utf8.FullRune(buf[:i+1]) {
				return string(buf[:i+1]), nil
			}
		} else if (i == 1 && buf[i] != '[' && buf[i] != 'O') || (i >= 2 && buf[i] >= 0x40 && buf[i] <= 0x7e) {
			return escapes[string(buf[1:i+1])], nil
		}
		timeout = 60
	}
	return "", nil
}

var escapes = map[string]string{
	"[A": "up", "[B": "down", "[C": "right", "[D": "left",
	"OA": "up", "OB": "down", "OC": "right", "OD": "left",
	"[H": "home", "[F": "end", "OH": "home", "OF": "end", "[Z": "left",
	"[1~": "home", "[4~": "end", "[5~": "pgup", "[6~": "pgdn",
}
