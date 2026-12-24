package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestCrashLogLivesInDataDir 验证崩溃输出指向数据目录里带时间戳的日志文件，
// 正常退出时若没有内容则删除该文件，不留下空的崩溃日志。
func TestCrashLogLivesInDataDir(t *testing.T) {
	newTestApp(t)
	old := setCrashOutput
	called := false
	setCrashOutput = func(f *os.File) error {
		called = true
		if f == nil {
			t.Fatal("the crash output file is nil")
		}
		return nil
	}
	t.Cleanup(func() { setCrashOutput = old })

	if err := installCrashLog(); err != nil {
		t.Fatalf("installCrashLog: %v", err)
	}
	if !called {
		t.Fatal("installCrashLog must hand the file to debug.SetCrashOutput")
	}
	path := crashLogPath()
	dir := filepath.Join(dataBase(), dataDir)
	if filepath.Dir(path) != dir {
		t.Fatalf("crash log path = %q, want parent %q", path, dir)
	}
	name := filepath.Base(path)
	if !regexp.MustCompile(`^session-\d{8}-\d{6}\.log$`).MatchString(name) {
		t.Fatalf("session log name %q must carry a timestamp", name)
	}
	if _, err := os.Stat(filepath.Join(dir, "crash.log")); !os.IsNotExist(err) {
		t.Fatalf("the old fixed crash.log must not be created: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the crash output file must exist while running: %v", err)
	}

	discardEmptyCrashLog()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a normal quit must leave no empty crash log, stat: %v", err)
	}
}

// TestCrashLogKeepsContent 验证崩溃（或卡死日志）写入后，退出清理不会删掉它。
func TestCrashLogKeepsContent(t *testing.T) {
	newTestApp(t)
	old := setCrashOutput
	setCrashOutput = func(*os.File) error { return nil }
	t.Cleanup(func() { setCrashOutput = old })

	if err := installCrashLog(); err != nil {
		t.Fatalf("installCrashLog: %v", err)
	}
	path := crashLogPath()
	if err := writeHangLog(path, "window not responding"); err != nil {
		t.Fatalf("writeHangLog: %v", err)
	}
	discardEmptyCrashLog()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("a crash log with a report must stay: %v", err)
	}
	if !strings.Contains(string(data), "HANG: window not responding") {
		t.Fatalf("the report must stay intact, got %q", data)
	}
}

// TestWriteHangLog 验证卡死日志带时间、原因与 goroutine 栈，并追加到同一个文件。
func TestWriteHangLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), dataDir, crashLogName(time.Now()))
	if err := writeHangLog(path, "window not responding"); err != nil {
		t.Fatalf("writeHangLog: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read hang log: %v", err)
	}
	text := string(data)
	for _, want := range []string{"HANG: window not responding", "version=" + appVersion, "goroutine "} {
		if !strings.Contains(text, want) {
			t.Fatalf("the hang log must contain %q, got %q", want, text)
		}
	}
	if err := writeHangLog(path, "second"); err != nil {
		t.Fatalf("write second hang: %v", err)
	}
	again, _ := os.ReadFile(path)
	if strings.Count(string(again), "HANG:") != 2 {
		t.Fatalf("hang reports must append, got %q", again)
	}
}

// TestHangDetectorLogsOncePerEpisode 验证卡死检测要连续确认，同一次卡死只写一次，
// 恢复后才能记录下一次。
func TestHangDetectorLogsOncePerEpisode(t *testing.T) {
	writes := 0
	hung := false
	d := hangDetector{
		threshold: 2,
		hung:      func() bool { return hung },
		write:     func() { writes++ },
	}
	d.poll() // not hung
	hung = true
	d.poll() // one poll: wait for confirmation
	if writes != 0 {
		t.Fatalf("one poll must not report a hang, writes %d", writes)
	}
	d.poll()
	if writes != 1 {
		t.Fatalf("confirmed hang must be reported once, writes %d", writes)
	}
	d.poll()
	if writes != 1 {
		t.Fatalf("a continuing hang must not be reported again, writes %d", writes)
	}
	hung = false
	d.poll() // recovered
	hung = true
	d.poll()
	if writes != 1 {
		t.Fatalf("the next hang needs confirmation again, writes %d", writes)
	}
	d.poll()
	if writes != 2 {
		t.Fatalf("a later hang must be reported, writes %d", writes)
	}
}

// TestCrashLogRenamesLegacyFiles 验证旧版 crash- 时间戳日志在启动时改名为
// session-，内容保持不变。
func TestCrashLogRenamesLegacyFiles(t *testing.T) {
	newTestApp(t)
	old := setCrashOutput
	setCrashOutput = func(*os.File) error { return nil }
	t.Cleanup(func() { setCrashOutput = old })

	dir := filepath.Join(dataBase(), dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dir, "crash-20261223-085741.log")
	if err := os.WriteFile(legacy, []byte("old report"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installCrashLog(); err != nil {
		t.Fatalf("installCrashLog: %v", err)
	}
	discardEmptyCrashLog()
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the legacy file must be renamed away, err=%v", err)
	}
	renamed := filepath.Join(dir, "session-20261223-085741.log")
	data, err := os.ReadFile(renamed)
	if err != nil || string(data) != "old report" {
		t.Fatalf("the renamed session log must keep its report, got %q err=%v", data, err)
	}
}
