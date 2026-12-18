package cli

import (
	"fmt"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func terminal(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

// terminalSize returns columns and rows, or 0 if they are unknown.
func terminalSize(f *os.File) (int, int) {
	var info windows.ConsoleScreenBufferInfo
	if windows.GetConsoleScreenBufferInfo(windows.Handle(f.Fd()), &info) != nil {
		return 0, 0
	}
	w := info.Window
	return int(w.Right-w.Left) + 1, int(w.Bottom-w.Top) + 1
}

// styledOutput returns a writer for text with SGR sequences. It reports
// false for a console without virtual terminal support.
func styledOutput(f *os.File) (io.Writer, bool) {
	s := styledConsole{f}
	if _, err := s.Write(nil); err != nil {
		return f, false
	}
	return s, true
}

// styledConsole turns on virtual terminal processing only while it writes.
// The console mode is shared with other programs, and a child process must
// find it unchanged, so a mode that cannot be restored is a write error.
type styledConsole struct{ f *os.File }

func (s styledConsole) Write(b []byte) (n int, err error) {
	output := windows.Handle(s.f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(output, &mode); err != nil {
		return 0, err
	}
	defer func() {
		if restored := windows.SetConsoleMode(output, mode); err == nil {
			err = restored
		}
	}()
	if err := windows.SetConsoleMode(output, mode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return 0, err
	}
	if len(b) == 0 {
		return 0, nil
	}
	return s.f.Write(b)
}

func openScreen(in, out *os.File) *screen {
	output := windows.Handle(out.Fd())
	var o uint32
	if windows.GetConsoleMode(output, &o) != nil ||
		windows.SetConsoleMode(output, o|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return nil
	}
	s := openKeys(in, false)
	if s == nil {
		windows.SetConsoleMode(output, o)
		return nil
	}
	restoreInput := s.restore
	s.restore = func() {
		restoreInput()
		windows.SetConsoleMode(output, o)
	}
	s.size = func() (int, int) { return terminalSize(out) }
	return s
}

// openKeys reads single key events. Unlike openScreen it leaves the output
// mode alone, so the launch prompt works without virtual terminal support.
// discard drops input typed before any question was shown.
func openKeys(in *os.File, discard bool) *screen {
	input := windows.Handle(in.Fd())
	var i uint32
	if windows.GetConsoleMode(input, &i) != nil {
		return nil
	}
	mode := i &^ (windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT)
	if windows.SetConsoleMode(input, mode) != nil {
		return nil
	}
	if discard {
		if ok, _, _ := flushInput.Call(uintptr(input)); ok == 0 {
			windows.SetConsoleMode(input, i)
			return nil
		}
	}
	return &screen{
		restore: func() { windows.SetConsoleMode(input, i) },
		key:     func() (string, error) { return consoleKey(input) },
	}
}

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")
var readInput = kernel32.NewProc("ReadConsoleInputW")
var flushInput = kernel32.NewProc("FlushConsoleInputBuffer")
var virtualKeys = map[uint16]string{27: "esc", 33: "pgup", 34: "pgdn", 35: "end", 36: "home", 37: "left", 38: "up", 39: "right", 40: "down"}

func consoleKey(input windows.Handle) (string, error) {
	event, err := windows.WaitForSingleObject(input, 120)
	if err != nil || event != windows.WAIT_OBJECT_0 {
		return "", err
	}
	// INPUT_RECORD with a KEY_EVENT_RECORD payload. Read a single
	// event to leave all subsequent input available to a child.
	var record struct {
		Event, Padding         uint16
		Down                   uint32
		Repeat, VK, Scan, Char uint16
		State                  uint32
	}
	var count uint32
	ok, _, err := readInput.Call(uintptr(input), uintptr(unsafe.Pointer(&record)), 1, uintptr(unsafe.Pointer(&count)))
	if ok == 0 {
		return "", err
	}
	if count == 0 || record.Event != 1 {
		return "", nil
	}
	return keyName(record.Down != 0, record.VK, record.Char), nil
}

// keyName names a console key event. Releases and modifier keys are no
// input. Other keys without a character get a raw name, so a prompt
// cannot overlook them.
func keyName(down bool, vk, char uint16) string {
	if !down || modifierKeys[vk] {
		return ""
	}
	if key := virtualKeys[vk]; key != "" {
		return key
	}
	if char == 0 {
		return fmt.Sprintf("vk%d", vk)
	}
	return string(rune(char))
}

// Shift, Ctrl, Alt, Caps Lock, the Windows keys, Num Lock and Scroll Lock.
var modifierKeys = map[uint16]bool{0x10: true, 0x11: true, 0x12: true, 0x14: true, 0x5b: true, 0x5c: true, 0x90: true, 0x91: true,
	0xa0: true, 0xa1: true, 0xa2: true, 0xa3: true, 0xa4: true, 0xa5: true}
