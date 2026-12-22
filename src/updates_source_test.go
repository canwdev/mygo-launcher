package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testReleasesAtom = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <link rel="alternate" href="https://github.com/canwdev/mygo-launcher/releases/tag/nightly"/>
  </entry>
  <entry>
    <link rel="alternate" href="https://github.com/canwdev/mygo-launcher/releases/tag/v0.3.2-beta.5"/>
  </entry>
  <entry>
    <link rel="alternate" href="https://github.com/canwdev/mygo-launcher/releases/tag/v0.3.2-beta.4"/>
  </entry>
  <entry>
    <link rel="alternate" href="https://github.com/canwdev/mygo-launcher/releases/tag/v0.3.1"/>
  </entry>
  <entry>
    <link rel="alternate" href="https://github.com/canwdev/mygo-launcher/releases/tag/v0.2.10"/>
  </entry>
</feed>`

// TestHighestReleaseTag 验证测试版通道从 releases.atom 选出最高版本，忽略非版本标签。
func TestHighestReleaseTag(t *testing.T) {
	tag, err := highestReleaseTag(strings.NewReader(testReleasesAtom), "canwdev/mygo-launcher")
	if err != nil {
		t.Fatal(err)
	}
	if tag != "v0.3.2-beta.5" {
		t.Fatalf("highest release tag = %q, want v0.3.2-beta.5", tag)
	}
	// A later stable release compares higher than an earlier beta.
	feed := strings.Replace(testReleasesAtom, "v0.3.2-beta.5", "v0.3.2", 1)
	if tag, err = highestReleaseTag(strings.NewReader(feed), "canwdev/mygo-launcher"); err != nil || tag != "v0.3.2" {
		t.Fatalf("highest release tag = %q, %v; want v0.3.2", tag, err)
	}
	if _, err := highestReleaseTag(strings.NewReader(`<feed></feed>`), "canwdev/mygo-launcher"); err == nil {
		t.Fatal("a feed with no version tags must fail")
	}
}

// TestReleaseSourceUsesAtomForBeta 验证稳定版直接读 latest/download，测试版先从
// releases.atom 选 tag 再读对应版本的清单，Open 走同一 HTTPS 客户端。
func TestReleaseSourceUsesAtomForBeta(t *testing.T) {
	var paths []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if ua := r.Header.Get("User-Agent"); ua != "mygo-launcher/"+appVersion {
			t.Errorf("User-Agent = %q", ua)
		}
		switch r.URL.Path {
		case "/releases.atom":
			io.WriteString(w, testReleasesAtom)
		case "/releases/latest/download/update-windows-amd64.json":
			io.WriteString(w, "stable manifest")
		case "/releases/download/v0.3.2-beta.5/update-windows-amd64.json":
			io.WriteString(w, "beta manifest")
		case "/archive.tar.gz":
			io.WriteString(w, "archive")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := &releaseSource{
		client:      srv.Client(),
		atomURL:     srv.URL + "/releases.atom",
		downloadURL: srv.URL + "/releases/download/",
		latestURL:   srv.URL + "/releases/latest/download/",
		target:      "windows-amd64",
	}

	read := func(rc io.ReadCloser, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read(s.Manifest(context.Background(), false)); got != "stable manifest" {
		t.Fatalf("stable manifest = %q", got)
	}
	if got := read(s.Manifest(context.Background(), true)); got != "beta manifest" {
		t.Fatalf("beta manifest = %q", got)
	}
	if got := read(s.Open(context.Background(), srv.URL+"/archive.tar.gz")); got != "archive" {
		t.Fatalf("archive = %q", got)
	}
	want := []string{
		"/releases/latest/download/update-windows-amd64.json",
		"/releases.atom",
		"/releases/download/v0.3.2-beta.5/update-windows-amd64.json",
		"/archive.tar.gz",
	}
	if fmt.Sprint(paths) != fmt.Sprint(want) {
		t.Fatalf("requested %v, want %v", paths, want)
	}
	if _, err := s.Open(context.Background(), "http://example.com/x"); err == nil {
		t.Fatal("plain HTTP must be refused")
	}
	if _, err := s.Manifest(context.Background(), false); err != nil {
		t.Fatal("the source must succeed before the failure case")
	}
	s.target = "missing"
	if _, err := s.Manifest(context.Background(), false); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("a missing manifest must report the HTTP status, got %v", err)
	}
}
