//go:build windows

package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestLaunchVerb 固定“以管理员身份启动”的动词选择。这里只验证动词，不实际启动
// 进程——真实提权会在测试机上弹 UAC。
func TestLaunchVerb(t *testing.T) {
	if got := launchVerb(true); got != "runas" {
		t.Fatalf("elevated items must launch with the runas verb, got %q", got)
	}
	if got := launchVerb(false); got != "open" {
		t.Fatalf("normal items must launch with the open verb, got %q", got)
	}
}

// TestFreshEnvironmentKeepsUsername 固定 CreateEnvironmentBlock 漏掉的登录会话变量
// 会被补回环境块：漏了 USERNAME，捆绑 Python 的程序（Anki）会在
// getpass.getuser() 里退到 Unix 的 pwd 模块并崩溃。
func TestFreshEnvironmentKeepsUsername(t *testing.T) {
	entries, err := freshEnvironment()
	if err != nil {
		t.Fatalf("freshEnvironment: %v", err)
	}
	if got := envEntry(entries, "USERNAME"); got == "" {
		t.Fatalf("环境块里没有 USERNAME，捆绑 Python 的程序会起不来：%v", entries)
	}
}

// TestWithSessionEnv 覆盖补变量的三条来源：注册表里已有就不动、用启动器自己的副本、
// 连副本都没有时从 USERPROFILE 推出 USERNAME。
func TestWithSessionEnv(t *testing.T) {
	t.Setenv("USERNAME", "")
	t.Setenv("USERDOMAIN", "")

	entries := withSessionEnv([]string{`USERPROFILE=C:\Users\someone`, `Path=C:\Windows`})
	if got := envEntry(entries, "USERNAME"); got != "someone" {
		t.Fatalf("USERNAME 应从 USERPROFILE 推出 someone，得到 %q", got)
	}
	if got := envEntry(entries, "USERDOMAIN"); got != "" {
		t.Fatalf("推不出 USERDOMAIN 时不该瞎写，得到 %q", got)
	}

	t.Setenv("USERNAME", "arch")
	t.Setenv("USERDOMAIN", "DESKTOP")
	entries = withSessionEnv([]string{`USERPROFILE=C:\Users\someone`})
	if got := envEntry(entries, "USERNAME"); got != "arch" {
		t.Fatalf("应以启动器自己的 USERNAME 为准，得到 %q", got)
	}
	if got := envEntry(entries, "USERDOMAIN"); got != "DESKTOP" {
		t.Fatalf("USERDOMAIN 应取启动器自己的副本，得到 %q", got)
	}

	// 环境块里本来就有（大小写不定）时保持原值，不重复追加。
	entries = withSessionEnv([]string{`Username=already`, `USERDOMAIN=WORKGROUP`})
	if n := countEnvEntry(entries, "USERNAME"); n != 1 {
		t.Fatalf("USERNAME 只应有一条，得到 %d 条：%v", n, entries)
	}
	if got := envEntry(entries, "USERNAME"); got != "already" {
		t.Fatalf("已有的 USERNAME 不该被改写，得到 %q", got)
	}
}

// TestEnvBlockRoundTrip 验证环境块编码能被原样解回来（双 NUL 结尾、条目不粘连）。
func TestEnvBlockRoundTrip(t *testing.T) {
	in := []string{`Path=C:\Windows`, `USERNAME=arch`, `EMPTY=`}
	block, err := envBlock(in)
	if err != nil {
		t.Fatalf("envBlock: %v", err)
	}
	got := envStrings(block)
	if len(got) != len(in) {
		t.Fatalf("解回 %d 条，应为 %d 条：%v", len(got), len(in), got)
	}
	for i := range in {
		if got[i] != in[i] {
			t.Fatalf("第 %d 条是 %q，应为 %q", i, got[i], in[i])
		}
	}
}

// envEntry 取 NAME=VALUE 列表里某个变量的值，名字不分大小写。
func envEntry(entries []string, name string) string {
	for _, entry := range entries {
		if k, v, ok := cutEnvEntry(entry); ok && equalFold(k, name) {
			return v
		}
	}
	return ""
}

func countEnvEntry(entries []string, name string) int {
	n := 0
	for _, entry := range entries {
		if k, _, ok := cutEnvEntry(entry); ok && equalFold(k, name) {
			n++
		}
	}
	return n
}

func cutEnvEntry(entry string) (name, value string, ok bool) {
	for i := 0; i < len(entry); i++ {
		if entry[i] == '=' {
			return entry[:i], entry[i+1:], true
		}
	}
	return "", "", false
}

// equalFold 只比较 ASCII，变量名都是 ASCII。
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'a' <= ca && ca <= 'z' {
			ca -= 'a' - 'A'
		}
		if 'a' <= cb && cb <= 'z' {
			cb -= 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// writeSubsystemPE writes a minimal PE file naming its subsystem, for the
// console-program checks.
func writeSubsystemPE(t *testing.T, subsystem uint16) string {
	t.Helper()
	buf := make([]byte, 256)
	copy(buf[0:2], "MZ")
	const pe = 0x80
	binary.LittleEndian.PutUint32(buf[0x3c:], pe)
	copy(buf[pe:pe+4], "PE\x00\x00")
	binary.LittleEndian.PutUint16(buf[pe+4+20+68:], subsystem)
	path := filepath.Join(t.TempDir(), "probe.exe")
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	return path
}

// TestConsoleProgramGetsNewConsole 验证控制台程序和批处理以 CREATE_NEW_CONSOLE
// 启动：启动器带着隐藏控制台与被重定向的输出（go tool mygo dev）时，cmd.exe 与
// powershell.exe 才不会沿用它们，既不弹窗又把输出写进应用日志。
func TestConsoleProgramGetsNewConsole(t *testing.T) {
	console := writeSubsystemPE(t, 3) // IMAGE_SUBSYSTEM_WINDOWS_CUI
	gui := writeSubsystemPE(t, 2)     // IMAGE_SUBSYSTEM_WINDOWS_GUI
	if flags := directCreateFlags(console); flags&windows.CREATE_NEW_CONSOLE == 0 {
		t.Fatalf("a console program must get CREATE_NEW_CONSOLE, flags 0x%x", flags)
	}
	if flags := directCreateFlags(gui); flags&windows.CREATE_NEW_CONSOLE != 0 {
		t.Fatalf("a GUI program must not get CREATE_NEW_CONSOLE, flags 0x%x", flags)
	}
	if flags := directCreateFlags(`C:\tools\run.bat`); flags&windows.CREATE_NEW_CONSOLE == 0 {
		t.Fatalf("a batch file must get CREATE_NEW_CONSOLE, flags 0x%x", flags)
	}
	cmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	if _, err := os.Stat(cmd); err == nil && !consoleSubsystem(cmd) {
		t.Fatalf("%s must be recognized as a console program", cmd)
	}
	if !strings.HasSuffix(strings.ToLower(filepath.Ext(`C:\tools\run.CMD`)), ".cmd") || !isBatchFile(`C:\tools\run.CMD`) {
		t.Fatal("batch detection must ignore the extension's case")
	}
}

// TestBatchCommandLine 验证批处理交给 cmd.exe /d /s /c 运行，路径带空格时保留引号。
func TestBatchCommandLine(t *testing.T) {
	got := batchCommandLine(`C:\Windows\System32\cmd.exe`, `C:\My Scripts\run me.bat`, []string{"one", "two words"})
	if !strings.Contains(got, " /d /s /c \"") {
		t.Fatalf("the batch must run through cmd /d /s /c, got %q", got)
	}
	if !strings.Contains(got, `"C:\My Scripts\run me.bat"`) {
		t.Fatalf("the script path must keep its quotes, got %q", got)
	}
	if !strings.Contains(got, `"two words"`) {
		t.Fatalf("an argument with a space must be quoted, got %q", got)
	}
}
