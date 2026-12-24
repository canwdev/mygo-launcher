package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// Crash and hang reports live beside the store, inside mygo-launcher-data, one
// timestamped file per run: session-YYYYMMDD-HHMMSS.log. No file is left behind
// after a normal quit; the empty file reserved for the runtime's crash output
// is removed on the way out, and only a crash (or a hang report) keeps it.
const (
	crashLogPrefix       = "session-"
	legacyCrashLogPrefix = "crash-"
	crashLogExt          = ".log"
	maxCrashLogBytes     = 1 << 20
	hangPollInterval     = 2 * time.Second
	hangConfirmPolls     = 3 // about 6 seconds of confirmed unresponsiveness
)

var (
	crashLogMu      sync.Mutex
	activeCrashPath string
)

// crashLogName is the timestamped file name of a crash log made at t.
func crashLogName(t time.Time) string {
	return crashLogPrefix + t.Format("20060102-150405") + crashLogExt
}

// crashLogPathAt is the crash log path for a run started at t.
func crashLogPathAt(t time.Time) string {
	return filepath.Join(dataBase(), dataDir, crashLogName(t))
}

// crashLogPath is the current run's crash log, or a fresh timestamped path when
// nothing was installed.
func crashLogPath() string {
	crashLogMu.Lock()
	path := activeCrashPath
	crashLogMu.Unlock()
	if path != "" {
		return path
	}
	return crashLogPathAt(time.Now())
}

// setCrashOutput is debug.SetCrashOutput, replaced in tests.
var setCrashOutput = func(f *os.File) error {
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

// renameLegacyCrashLogs gives older timestamped crash logs the less alarming
// session- name, without overwriting a file already at the new path.
func renameLegacyCrashLogs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, legacyCrashLogPrefix) || !strings.HasSuffix(name, crashLogExt) {
			continue
		}
		target := crashLogPrefix + strings.TrimPrefix(name, legacyCrashLogPrefix)
		targetPath := filepath.Join(dir, target)
		if _, err := os.Stat(targetPath); err == nil {
			continue
		}
		_ = os.Rename(filepath.Join(dir, name), targetPath)
	}
}

// removeEmptyCrashLogs clears empty crash logs an earlier run left behind after
// a hard exit: a normal quit removes its own, and a crash writes into it.
func removeEmptyCrashLogs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, crashLogPrefix) || !strings.HasSuffix(name, crashLogExt) {
			continue
		}
		path := filepath.Join(dir, name)
		if info, err := entry.Info(); err == nil && info.Size() == 0 {
			_ = os.Remove(path)
		}
	}
}

// installCrashLog points Go's fatal crash output at this run's timestamped crash
// file. MyGo writes its own crash log under the user's logs folder and skips
// dev builds, so once the app is ready we override that with a path in the
// launcher's data folder. The runtime needs the file open before a crash, so an
// empty one is reserved now and removed on a normal quit
// (discardEmptyCrashLog); a crash writes its report into it and leaves it.
func installCrashLog() error {
	dir := filepath.Join(dataBase(), dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	renameLegacyCrashLogs(dir)
	removeEmptyCrashLogs(dir)
	path := crashLogPathAt(time.Now())
	f, err := openCrashLogFile(path)
	if err != nil {
		return err
	}
	err = setCrashOutput(f)
	_ = f.Close()
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	crashLogMu.Lock()
	activeCrashPath = path
	crashLogMu.Unlock()
	return nil
}

// discardEmptyCrashLog removes this run's crash file when nothing was written to
// it, as on a normal quit. A file with a hang report stays for the user.
func discardEmptyCrashLog() {
	crashLogMu.Lock()
	path := activeCrashPath
	activeCrashPath = ""
	crashLogMu.Unlock()
	if path == "" {
		return
	}
	if info, err := os.Stat(path); err == nil && info.Size() == 0 {
		_ = os.Remove(path)
	}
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
// to this run's crash log when a window of this process stops responding for a
// few polls. It returns a stop function.
func startHangWatch() (stop func()) {
	path := crashLogPath()
	done := make(chan struct{})
	go func() {
		d := hangDetector{
			threshold: hangConfirmPolls,
			hung:      processWindowHung,
			write: func() {
				_ = writeHangLog(path, fmt.Sprintf("window not responding for at least %s",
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
