package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

// The binary is built without a console (-H windowsgui -s -w), so a panic
// prints to a stderr nobody has: a goroutine that panics takes the whole
// process down, the window simply vanishes, and the event log says only that
// OpenBar stopped interacting with Windows. These two are what leaves a trace
// of such a death.

var crashMu sync.Mutex

// crashLogPath is crash.log beside the settings, "" when there is no folder
// to write it in.
func crashLogPath() string {
	p := settingsPath()
	if p == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "crash.log")
}

// logCrash appends what panicked, where, and the stack that led there.
func logCrash(where string, r any) { writeCrash(crashLogPath(), where, r) }

// writeCrash is logCrash to a file of its own, so a test can read what it
// wrote without leaving an entry in the reader's own log.
func writeCrash(path, where string, r any) {
	if path == "" {
		return
	}
	crashMu.Lock()
	defer crashMu.Unlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "=== %s  %s ===\n%v\n%s\n",
		time.Now().Format("2006-01-02 15:04:05"), where, r, debug.Stack())
}
