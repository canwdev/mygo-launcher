//go:build windows

package main

import "testing"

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
