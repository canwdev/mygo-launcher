package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCrashLogLivesInDataDir 验证崩溃输出指向数据目录里的 crash.log，并写入启动
// 标记；测试替换掉 debug.SetCrashOutput，不改测试进程自己的崩溃输出。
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
	want := filepath.Join(dataBase(), dataDir, crashLogName)
	if got := crashLogPath(); got != want {
		t.Fatalf("crash log path = %q, want %q", got, want)
	}
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("read crash log: %v", err)
	}
	if !strings.Contains(string(data), "MyGo Launcher "+appVersion+" started") {
		t.Fatalf("the crash log must carry a start marker, got %q", data)
	}
}

// TestWriteHangLog 验证卡死日志带时间、原因与 goroutine 栈，并追加到同一个文件。
func TestWriteHangLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), dataDir, crashLogName)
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
