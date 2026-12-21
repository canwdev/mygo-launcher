package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"go-launcher/locales"
)

// iconPixels is the size icons are asked for, in image pixels: 64 DIPs, the
// size of the list's icon, on the sharpest display attached so the icon stays
// crisp when scaled.
func iconPixels() int {
	return iconPixelsFor(64)
}

// iconPixelsFor is the pixel size of a dip size on the sharpest display
// attached.
func iconPixelsFor(dip float32) int {
	scale := 1.0
	// Without a running app, as in headless tests, MyGo has no displays to
	// ask; a scale of 1 still gives a usable icon size.
	if mygo.App.IsReady() {
		for _, d := range mygo.Screen.Displays() {
			scale = max(scale, d.ScaleFactor)
		}
	}
	return int(dip * float32(scale))
}

// saveIcon writes image bytes into the cache folder under their own extension,
// and returns the path the store keeps (relative to dataBase, as icons always
// have been).
func saveIcon(data []byte, ext, nameBase string) string {
	return saveIconIn(iconsDir, data, ext, nameBase)
}

// saveCustomIcon writes an icon the user chose into the custom folder.
func saveCustomIcon(data []byte, ext, nameBase string) string {
	return saveIconIn(customIconsDir, data, ext, nameBase)
}

func saveIconIn(dir string, data []byte, ext, nameBase string) string {
	full := filepath.Join(dataBase(), dir)
	if err := os.MkdirAll(full, 0o755); err != nil {
		return ""
	}
	if ext == "" {
		ext = ".png"
	}
	if nameBase == "" {
		nameBase = "icon"
	}
	name := fmt.Sprintf("%s-%d%s", sanitizeBase(nameBase), time.Now().UnixNano(), ext)
	if err := os.WriteFile(filepath.Join(full, name), data, 0o644); err != nil {
		return ""
	}
	return "./" + filepath.ToSlash(filepath.Join(dir, name))
}

// writeIcon extracts path's icon and caches it as a PNG. Programs, libraries
// and .ico files are read straight from their icon resources, as Explorer and
// Rust Launcher do: the shell's image factory adds a light frame around some
// old icons when it scales them. Everything else — shortcuts, folders, shell
// namespaces — asks the shell for the icon it draws.
func writeIcon(path string) string {
	path = resolveIconPath(absPath(path))
	px := iconPixels()
	if iconTakesIndex(path) {
		if data := extractIconResource(path, px, 0); len(data) > 0 {
			return saveIcon(data, ".png", filepath.Base(path))
		}
	}
	data, err := mygo.Shell.FileIcon(path, px)
	if err != nil || len(data) == 0 {
		return ""
	}
	return saveIcon(data, ".png", filepath.Base(path))
}

// cachedIconFor builds an item's automatic icon in cached-icons from the
// source it launches and returns its stored path. A shortcut that still exists
// gives the icon Explorer draws for it; otherwise the launch path, its content
// or its resources are used. A Chrome app (chrome_proxy.exe --app-id=…) gets
// the icon Chrome keeps for the app, since chrome_proxy.exe has no icon
// resource of its own.
func (a *App) cachedIconFor(link, path, args string) (string, error) {
	link = strings.TrimSpace(link)
	path = strings.TrimSpace(path)
	linkPath := ""
	if link != "" {
		linkPath = absPath(link)
	}
	launchPath := ""
	if path != "" {
		if isShellNamespace(path) {
			launchPath = path
		} else {
			launchPath = resolveLaunchPath(path)
		}
	}
	if linkPath != "" && fileExists(linkPath) {
		if icon := contentIcon(linkPath); icon != "" {
			return icon, nil
		}
		if icon := writeIcon(linkPath); icon != "" {
			return icon, nil
		}
	}
	if launchPath != "" {
		if isShellNamespace(launchPath) {
			if icon := writeIcon(launchPath); icon != "" {
				return icon, nil
			}
			return "", errors.New(locales.IconFailed())
		}
		if fileExists(launchPath) {
			if icon := chromeAppIcon(launchPath, args); icon != "" {
				return icon, nil
			}
			if icon := contentIcon(launchPath); icon != "" {
				return icon, nil
			}
			if icon := writeIcon(launchPath); icon != "" {
				return icon, nil
			}
			return "", errors.New(locales.IconFailed())
		}
	}
	if link != "" || path != "" {
		return "", errors.New(locales.PathMissing())
	}
	return "", errors.New(locales.NoIconPath())
}

// chromeAppIcon finds the icon of a Chrome app (or PWA) in the Chrome profile
// named by the item's arguments. Chrome stores a shortcut icon in
// Web Applications/_crx_<id>/ and the manifest's PNG icons in
// Web Applications/Manifest Resources/<id>/Icons/; the app's icon is cached
// there even when the desktop .lnk is gone and chrome_proxy.exe only gives a
// generic stub through the shell.
func chromeAppIcon(path, args string) string {
	base := strings.ToLower(filepath.Base(path))
	if base != "chrome_proxy.exe" && base != "chrome.exe" {
		return ""
	}
	appID, profile, userData := chromeAppArgs(args)
	if appID == "" {
		return ""
	}
	if userData == "" {
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			return ""
		}
		userData = filepath.Join(local, "Google", "Chrome", "User Data")
	} else {
		userData = absPath(userData)
	}
	if profile == "" {
		profile = "Default"
	}
	web := filepath.Join(userData, profile, "Web Applications")
	// The shortcut's own .ico comes first, as Chrome names the icon next to
	// it; then a picture from the manifest resource folder.
	if entries, err := os.ReadDir(filepath.Join(web, "_crx_"+appID)); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".ico" && ext != ".png" {
				continue
			}
			if icon := contentIcon(filepath.Join(web, "_crx_"+appID, e.Name())); icon != "" {
				return icon
			}
		}
	}
	if p := bestManifestIcon(filepath.Join(web, "Manifest Resources", appID, "Icons")); p != "" {
		if icon := contentIcon(p); icon != "" {
			return icon
		}
	}
	return ""
}

// chromeAppArgs reads --app-id, --profile-directory and --user-data-dir from
// an item's arguments. Values may be quoted (--profile-directory="Profile 3").
func chromeAppArgs(args string) (appID, profile, userData string) {
	for _, arg := range splitArgs(args) {
		arg = strings.Trim(arg, `"'`)
		switch {
		case strings.HasPrefix(arg, "--app-id="):
			appID = strings.Trim(strings.TrimPrefix(arg, "--app-id="), `"'`)
		case strings.HasPrefix(arg, "--profile-directory="):
			profile = strings.Trim(strings.TrimPrefix(arg, "--profile-directory="), `"'`)
		case strings.HasPrefix(arg, "--user-data-dir="):
			userData = strings.Trim(strings.TrimPrefix(arg, "--user-data-dir="), `"'`)
		}
	}
	return appID, profile, userData
}

// bestManifestIcon picks the PNG in dir nearest the 256 pixel icon we would
// keep, preferring one no larger than that, and returns its path.
func bestManifestIcon(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	best, bestSize := "", 0
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			continue
		}
		size, err := strconv.Atoi(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if err != nil || size <= 0 {
			continue
		}
		better := best == ""
		if !better {
			switch {
			case size <= maxIconSide && bestSize <= maxIconSide:
				better = size > bestSize
			case size <= maxIconSide:
				better = true
			case bestSize > maxIconSide:
				better = size < bestSize
			}
		}
		if better {
			best, bestSize = filepath.Join(dir, e.Name()), size
		}
	}
	return best
}

// iconImageExts are the files the icon field reads as images; other files hold
// icons in resources, which customIcon draws out.
var iconImageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".bmp": true, ".webp": true, ".svg": true,
}

// isIconImage reports whether path is an image the view shows as it is.
func isIconImage(path string) bool {
	return iconImageExts[strings.ToLower(filepath.Ext(path))]
}

// iconTakesIndex reports whether path holds icons to pick from: an .ico, or
// the icon resources of a program or library. The shell's icon picker lets any
// of these, and .cpl, .scr, .icl and .mun are files of the same kinds.
func iconTakesIndex(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ico", ".exe", ".dll", ".ocx", ".cpl", ".scr", ".icl", ".mun":
		return true
	}
	return false
}

// The largest side of a custom icon, and the most its image may hold: a big
// picture is drawn down to this, so the cached icon stays small.
const (
	maxIconSide     = 256
	maxIconBytes    = 10 << 20
	maxIconPixels   = 40_000_000
	maxIconFileSize = 64 << 20
)

// customIcon copies the icon at path into the custom icon folder and returns
// its stored path: an image is drawn down to maxIconSide, and index picks the
// icon of an .ico, .exe or .dll. A file already in that folder, or an icon the
// launcher generated, is kept as it is.
func (a *App) customIcon(path string, index int) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	if isCustomIcon(path) || isAutoIcon(path) {
		return path, nil
	}
	full := absPath(path)
	name := defaultTitle(filepath.Base(full))

	if isIconImage(path) {
		data, ext, err := normalizeIconImage(full)
		if err != nil {
			return "", err
		}
		if icon := saveCustomIcon(data, ext, name); icon != "" {
			return icon, nil
		}
		return "", errors.New(locales.IconFailed())
	}
	if iconTakesIndex(path) {
		data := extractIconResource(full, maxIconSide, index)
		if len(data) == 0 {
			return "", errors.New(locales.IconIndexInvalid())
		}
		if icon := saveCustomIcon(data, ".png", name); icon != "" {
			return icon, nil
		}
		return "", errors.New(locales.IconFailed())
	}
	// Any other file: the icon the shell draws for it.
	if a.win != nil {
		if data, err := mygo.Shell.FileIcon(full, maxIconSide); err == nil && len(data) > 0 {
			if icon := saveCustomIcon(data, ".png", name); icon != "" {
				return icon, nil
			}
		}
	}
	return "", errors.New(locales.IconInvalid())
}

// normalizeIconImage reads an image as PNG data no larger than maxIconSide,
// or an SVG as it is.
func normalizeIconImage(path string) ([]byte, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", errors.New(locales.IconInvalid())
	}
	if info.Size() > maxIconFileSize {
		return nil, "", errors.New(locales.IconTooLarge())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", errors.New(locales.IconInvalid())
	}
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		if len(data) > maxIconBytes {
			return nil, "", errors.New(locales.IconTooLarge())
		}
		return data, ".svg", nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New(locales.IconInvalid())
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxIconPixels {
		return nil, "", errors.New(locales.IconTooLarge())
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New(locales.IconInvalid())
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if max(w, h) > maxIconSide {
		scale := float64(maxIconSide) / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img = dst
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, "", errors.New(locales.IconInvalid())
	}
	if buf.Len() > maxIconBytes {
		return nil, "", errors.New(locales.IconTooLarge())
	}
	return buf.Bytes(), ".png", nil
}

// contentIcon draws the picture a file holds as its own icon: an image shows
// itself, and an .ico its first icon, rather than the icon of its file type. It
// returns "" when the file holds no picture the launcher can draw. The icon is
// generated, so it goes in the cache folder, as writeIcon's does.
func contentIcon(path string) string {
	name := defaultTitle(filepath.Base(path))
	if strings.EqualFold(filepath.Ext(path), ".ico") {
		if data := extractIconResource(path, maxIconSide, 0); len(data) > 0 {
			return saveIcon(data, ".png", name)
		}
		return ""
	}
	if !isIconImage(path) {
		return ""
	}
	data, ext, err := normalizeIconImage(path)
	if err != nil {
		return ""
	}
	return saveIcon(data, ext, name)
}

// iconSource decodes the image an item's icon field points at: a bitmap of any
// common format, or an SVG drawn in its own colors.
func iconSource(rel string) ui.ImageSource {
	if rel == "" {
		return nil
	}
	data, err := os.ReadFile(dataPath(rel))
	if err != nil {
		return nil
	}
	src, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	return src
}

// isAutoIcon reports whether an item's icon is one the launcher extracted
// itself, and can extract again ("Update icon").
func isAutoIcon(icon string) bool {
	if icon == "" {
		return true
	}
	return strings.Contains(strings.ReplaceAll(icon, "\\", "/"), dataDir+"/cached-icons/")
}

// isCustomIcon reports whether an item's icon is one the user chose, kept in
// the custom folder.
func isCustomIcon(icon string) bool {
	return icon != "" && strings.Contains(strings.ReplaceAll(icon, "\\", "/"), customIconsDir+"/")
}

// allowedIcon reports whether the view shows icon: one the launcher generated,
// one the user chose, or none. Paths elsewhere are not the app's icons.
func allowedIcon(icon string) bool {
	return icon == "" || isAutoIcon(icon) || isCustomIcon(icon)
}

// pruneIcons removes icons no item refers to any more, from both folders.
func (a *App) pruneIcons() {
	referenced := make(map[string]bool)
	for _, app := range a.store.Apps {
		if app != nil && app.Icon != "" {
			referenced[filepath.Base(app.Icon)] = true
		}
	}
	// The program icon and the background chosen in the settings are icons
	// of the custom folder too, though no item refers to them.
	prefs, prefsOK := readPrefs()
	if prefsOK {
		for _, icon := range []string{prefs.AppIcon, prefs.Background} {
			if icon != "" {
				referenced[filepath.Base(icon)] = true
			}
		}
	}
	for _, dir := range []string{iconsDir, customIconsDir} {
		if dir == customIconsDir && !prefsOK {
			// A preferences file being edited is not one with no choices:
			// leave the custom folder alone until it can be read.
			continue
		}
		full := filepath.Join(dataBase(), dir)
		entries, err := os.ReadDir(full)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || referenced[e.Name()] {
				continue
			}
			_ = os.Remove(filepath.Join(full, e.Name()))
		}
	}
	// The decoded images go with the files: an item deleted this way took its
	// icon file with it, and a bitmap kept for it in memory would never be
	// drawn again.
	for icon := range a.icons {
		if (isAutoIcon(icon) || isCustomIcon(icon)) && !referenced[filepath.Base(icon)] {
			delete(a.icons, icon)
		}
	}
}
