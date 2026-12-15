package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"
)

// The crash log lives beside the store, inside mygo-launcher-data. Both an
// unhandled panic or fatal runtime error (written by the Go runtime through
// debug.SetCrashOutput) and a hung main window (written by the watchdog below)
// append there.
const (
	crashLogName     = "crash.log"
	maxCrashLogBytes = 1 << 20
	hangPollInterval = 2 * time.Second
	hangConfirmPolls = 3 // about 6 seconds of confirmed unresponsiveness
)

// crashLogPath is crash.log in the launcher's data directory.
func crashLogPath() string {
	return filepath.Join(dataBase(), dataDir, crashLogName)
}

// setCrashOutput is debug.SetCrashOutput, replaced in tests.
var setCrashOutput = func(f *os.File) error {
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

// installCrashLog points Go's fatal crash output at the data directory's
// crash.log. MyGo writes its own crash log under the user's logs folder and
// skips dev builds, so once the app is ready we override that with a path in
// the launcher's data folder. A start marker makes each run's crash log
// separable, and an oversized old log starts over.
func installCrashLog() error {
	path := crashLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxCrashLogBytes {
		_ = os.Truncate(path, 0)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "\n=== MyGo Launcher %s started %s ===\n", appVersion, time.Now().Format(time.RFC3339))
	return setCrashOutput(f)
}

// writeHangLog appends a hang report with timestamps and every goroutine's
// stack to path. It runs on the watchdog goroutine while the main thread is
// blocked, so it touches no UI or MyGo state.
func writeHangLog(path, reason string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// A single giant log is not useful: keep the newest report.
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxCrashLogBytes {
		_ = os.Truncate(path, 0)
	}
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= 8<<20 {
			buf = buf[:n]
			break
		}
		buf = make([]byte, len(buf)*2)
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "\n=== %s HANG: %s ===\n", time.Now().Format(time.RFC3339), reason)
	fmt.Fprintf(&out, "version=%s go=%s os=%s/%s pid=%d goroutines=%d\n",
		appVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH, os.Getpid(), runtime.NumGoroutine())
	out.Write(buf)
	if len(buf) == 0 || buf[len(buf)-1] != '\n' {
		out.WriteByte('\n')
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(out.Bytes())
	return err
}

// hangDetector turns a poll of "is a window of this process hung" into one
// log write per episode: it waits for threshold consecutive true polls, stays
// quiet until the window answers again, and logs again if it hangs later.
type hangDetector struct {
	threshold int
	streak    int
	logged    bool
	hung      func() bool
	write     func()
}

func (d *hangDetector) poll() {
	if d.hung != nil && d.hung() {
		d.streak++
		if d.streak >= d.threshold && !d.logged {
			d.logged = true
			if d.write != nil {
				d.write()
			}
		}
		return
	}
	d.streak, d.logged = 0, false
}

// simulateCrash performs a real, unrecovered crash for the settings' crash
// button, as a panic in a goroutine of its own so no UI handler can swallow
// it. Tests replace it to keep the test process alive.
var simulateCrash = func() {
	go func() { panic("simulated crash") }()
}

// startHangWatch starts the background watchdog that appends a goroutine dump
// to the crash log when a window of this process stops responding for a few
// polls. It returns a stop function.
func startHangWatch() (stop func()) {
	done := make(chan struct{})
	go func() {
		d := hangDetector{
			threshold: hangConfirmPolls,
			hung:      processWindowHung,
			write: func() {
				_ = writeHangLog(crashLogPath(), fmt.Sprintf("window not responding for at least %s",
					hangPollInterval*time.Duration(hangConfirmPolls)))
			},
		}
		ticker := time.NewTicker(hangPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				d.poll()
			}
		}
	}()
	return func() { close(done) }
}
