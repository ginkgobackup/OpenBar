//go:build windows && amd64

package market

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MT5Terminals are the running terminals, by title. Two of them means two
// pipes, and asking the wrong one charts another account's prices, so a
// choice has to be made.
//
// Walking the process table and every window is far too much to do again for
// a frame that shows the same thing, and the panel lists the terminals on
// every frame: what was found is kept for a moment and handed out as a copy.
func MT5Terminals() []MT5Terminal {
	terminalsMu.Lock()
	defer terminalsMu.Unlock()
	if terminalsFound != nil && time.Since(terminalsAt) < terminalsFresh {
		return copyTerminals(terminalsFound)
	}
	found := findMT5Terminals()
	terminalsFound, terminalsAt = found, time.Now()
	return copyTerminals(found)
}

const terminalsFresh = time.Second

var (
	terminalsMu    sync.Mutex
	terminalsAt    time.Time
	terminalsFound []MT5Terminal
)

// copyTerminals is the list as its callers may keep and change it.
func copyTerminals(found []MT5Terminal) []MT5Terminal {
	out := make([]MT5Terminal, len(found))
	copy(out, found)
	return out
}

// findMT5Terminals is the walk itself: every terminal64.exe, with the path of
// its executable and the title of its main window.
func findMT5Terminals() []MT5Terminal {
	snap, err := windows.CreateToolhelp32Snapshot(0x2 /* TH32CS_SNAPPROCESS */, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var pids []uint32
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), "terminal64.exe") {
			pids = append(pids, pe.ProcessID)
		}
	}
	var out []MT5Terminal
	for _, pid := range pids {
		path, err := mt5ExePath(pid)
		if err != nil {
			continue
		}
		out = append(out, MT5Terminal{Title: mt5WindowTitle(pid), Path: path})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

// MT5Pipe is the named pipe of the terminal titled title, "" where none
// says it (or where several do and none is clear): whoever opens the pipe
// then discovers a terminal itself.
//
// Trading needs it as much as the feed does, so that a trade and a bar are
// read from the same terminal: two terminals of one broker, demo and live,
// answer on two pipes.
func MT5Pipe(title string) string { return mt5Pipe(title) }

// mt5Pipe is the pipe of the terminal whose title is title, or of the one
// there is, "" where there are several and none says title: the client then
// discovers one itself, as it does alone.
//
// A title names its server, which the executable's directory does not
// (C:\MetaTrader 5 and %APPDATA%\TMGM MT5 Terminal hold a TradeMax terminal
// each, demo and live), so the server decides, then the account in it.
func mt5Pipe(title string) string {
	terms := MT5Terminals()
	switch len(terms) {
	case 0:
		return ""
	case 1:
		return mt5PipeForPath(terms[0].Path)
	}
	lower := strings.ToLower(title)
	best, score := MT5Terminal{}, 0
	for _, t := range terms {
		n := 0
		for _, w := range mt5TitleWords(t.Title) {
			if strings.Contains(lower, w) {
				n += len(w)
			}
		}
		if n > score {
			best, score = t, n
		}
	}
	if score >= 6 { // a server's or an account's name, not a shared word
		return mt5PipeForPath(best.Path)
	}
	return ""
}

// mt5TitleWords are the words of a terminal's title worth matching: its
// account and its server, not the parts every terminal's title shares.
func mt5TitleWords(title string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(title, func(r rune) bool {
		return r < '0' || r > '9' && r < 'A' || r > 'Z' && r < 'a' || r > 'z'
	}) {
		switch strings.ToLower(w) {
		case "metatrader", "terminal", "hedge", "netting", "limited", "ltd", "simulation", "demo", "live":
			return out // from the account on, before the [symbol,interval]
		}
		out = append(out, strings.ToLower(w))
	}
	return out
}

// The window walk is a Windows callback, and Go's callbacks come from a table
// of trampolines a process never gets back: every new function value handed
// to NewCallback takes one of them for good. Made inside mt5WindowTitle, one
// was spent per call, and a panel that lists the terminals on every frame ran
// the table out — a fatal error, which nothing can catch, so the window simply
// went away. Made once here, the walk costs one for the life of the process.
var (
	mt5User32      = windows.NewLazySystemDLL("user32.dll")
	mt5EnumWindows = mt5User32.NewProc("EnumWindows")
	mt5WindowPID   = mt5User32.NewProc("GetWindowThreadProcessId")
	mt5WindowText  = mt5User32.NewProc("GetWindowTextW")
	mt5WindowOwner = mt5User32.NewProc("GetWindow")
	mt5WindowStyle = mt5User32.NewProc("GetWindowLongW")
	mt5EnumCB      = windows.NewCallback(mt5EnumWindow)

	// What one walk reads and writes. The mutex is held for the whole of the
	// walk, since the callback runs inside the call that makes it.
	mt5EnumMu    sync.Mutex
	mt5EnumWant  uint32
	mt5EnumFound string
)

// mt5EnumWindow is what EnumWindows calls for each window: it keeps the title
// of the first visible, unowned window of the process the walk wants.
func mt5EnumWindow(hwnd uintptr, _ uintptr) uintptr {
	const (
		GW_OWNER   = 4
		WS_VISIBLE = 0x10000000
	)
	var wpid uint32
	mt5WindowPID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
	if wpid != mt5EnumWant {
		return 1 // next
	}
	// GetWindowLongW takes the index as a signed int, -16 for the style.
	style := int32(-16)
	if v, _, _ := mt5WindowStyle.Call(hwnd, uintptr(style)); v&WS_VISIBLE == 0 {
		return 1
	}
	if owner, _, _ := mt5WindowOwner.Call(hwnd, GW_OWNER); owner != 0 {
		return 1 // a dialog of it, not its main window
	}
	buf := make([]uint16, 512)
	n, _, _ := mt5WindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n > 0 {
		mt5EnumFound = windows.UTF16ToString(buf[:n])
		return 0 // done
	}
	return 1
}

// mt5WindowTitle is a process's main window's title.
func mt5WindowTitle(pid uint32) string {
	mt5EnumMu.Lock()
	defer mt5EnumMu.Unlock()
	mt5EnumWant, mt5EnumFound = pid, ""
	mt5EnumWindows.Call(mt5EnumCB, 0)
	return mt5EnumFound
}

// mt5PipeForPath names a terminal's pipe after its executable's path, the
// way the terminal does: the lowercase path behind \\?\, as UTF-16 on the
// wire (little endian), hashed with SHA-256.
func mt5PipeForPath(path string) string {
	sum := sha256.Sum256(utf16le(`\\?\` + strings.ToLower(path)))
	return `\\.\pipe\MT5.Terminal.` + strings.ToUpper(hex.EncodeToString(sum[:]))
}

// utf16le encodes s as Windows does: code points past the BMP as a pair of
// surrogates, each unit little endian.
func utf16le(s string) []byte {
	buf := make([]byte, 0, len(s)*2)
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			for _, u := range []uint16{0xD800 + uint16(r>>10), 0xDC00 + uint16(r&0x3FF)} {
				buf = append(buf, byte(u), byte(u>>8))
			}
			continue
		}
		buf = append(buf, byte(r), byte(r>>8))
	}
	return buf
}

// mt5ExePath is a process's executable's path.
func mt5ExePath(pid uint32) (string, error) {
	h, err := windows.OpenProcess(0x1000 /* PROCESS_QUERY_LIMITED_INFORMATION */, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}
