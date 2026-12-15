package cli

import (
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

func terminal(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

func openScreen(in, out *os.File) *screen {
	input, output := windows.Handle(in.Fd()), windows.Handle(out.Fd())
	var i, o uint32
	if windows.GetConsoleMode(input, &i) != nil || windows.GetConsoleMode(output, &o) != nil ||
		windows.SetConsoleMode(output, o|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return nil
	}
	mode := i &^ (windows.ENABLE_LINE_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_PROCESSED_INPUT)
	if windows.SetConsoleMode(input, mode) != nil {
		windows.SetConsoleMode(output, o)
		return nil
	}
	return &screen{
		restore: func() {
			windows.SetConsoleMode(input, i)
			windows.SetConsoleMode(output, o)
		},
		size: func() (int, int) {
			var info windows.ConsoleScreenBufferInfo
			if windows.GetConsoleScreenBufferInfo(output, &info) != nil {
				return 0, 0
			}
			w := info.Window
			return int(w.Right-w.Left) + 1, int(w.Bottom-w.Top) + 1
		},
		key: func() (string, error) { return consoleKey(input) },
	}
}

var readInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")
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
	if count == 0 || record.Event != 1 || record.Down == 0 {
		return "", nil
	}
	if key := virtualKeys[record.VK]; key != "" {
		return key, nil
	}
	if record.Char == 0 {
		return "", nil
	}
	return string(rune(record.Char)), nil
}
