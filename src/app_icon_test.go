package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	s "github.com/egoist/mygo/style"
)

// TestAppIconTintsAccent 验证应用图标用强调色重绘，且背景 Go 字标仍是淡淡的一层。
func TestAppIconTintsAccent(t *testing.T) {
	red := s.RGB(255, 0, 0)
	icon := appIcon(red, false)
	if icon == nil {
		t.Fatal("the icon assets must compose")
	}

	solid, soft := 0, 0
	for i := 0; i < len(icon.Pix); i += 4 {
		if icon.Pix[i+3] == 0 {
			continue
		}
		r, g, b := icon.Pix[i], icon.Pix[i+1], icon.Pix[i+2]
		switch {
		case r > 240 && g < 40 && b < 40:
			solid++
		case r > 245 && g > 190 && g < 235 && b > 190 && b < 235:
			soft++
		}
	}
	if solid == 0 {
		t.Fatal("the accent shapes must take the accent color")
	}
	if soft == 0 {
		t.Fatal("the background Go wordmark must stay a tint of the background")
	}

	data := encodeIcon(icon, 64)
	if data == nil {
		t.Fatal("the icon must encode")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("the icon must be 64x64, got %v", b)
	}
}

// TestAboutIconFollowsAccent 验证关于行用当前强调色的图标，并在换色后重画。
func TestAboutIconFollowsAccent(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	first := v.aboutIconImage()
	if first == nil {
		t.Fatal("the About row must show the app icon")
	}
	v.prefs.Accent = "bang-2"
	v.refresh()
	v.refresh()
	if second := v.aboutIconImage(); second == first {
		t.Fatal("the About icon must follow the accent")
	}
}

// TestAppIconFollowsDarkAppearance 验证暗色外观下图标改用深色底。
func TestAppIconFollowsDarkAppearance(t *testing.T) {
	red := s.RGB(255, 0, 0)
	light, dark := appIcon(red, false), appIcon(red, true)
	if light == nil || dark == nil {
		t.Fatal("the icon assets must compose")
	}
	lr, lg, lb, _ := light.At(40, 40).RGBA()
	if lr>>8 < 250 || lg>>8 < 250 || lb>>8 < 250 {
		t.Fatalf("the light icon must keep a white background, got %d,%d,%d", lr>>8, lg>>8, lb>>8)
	}
	dr, dg, db, da := dark.At(40, 40).RGBA()
	if da>>8 < 250 || dr>>8 > 60 || dg>>8 > 60 || db>>8 > 60 {
		t.Fatalf("the dark icon must have a dark background, got %d,%d,%d a=%d", dr>>8, dg>>8, db>>8, da>>8)
	}
}
