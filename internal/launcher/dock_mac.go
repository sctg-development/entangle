package launcher

import (
	_ "embed"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed dockapp.swift
var dockSwift string

var plistEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// installMacApps builds one small .app per account. The Swift source is
// compiled once, then copied into each bundle with its own coloured icon, so
// accounts are told apart in the Dock. Clicking an app (or right-clicking it
// while it runs) offers Desktop / CLI / VS Code for that account.
func installMacApps(dir, bin string, accounts []string) ([]string, error) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		return nil, fmt.Errorf("swiftc not found: install the Xcode command line tools (xcode-select --install)")
	}
	work, err := os.MkdirTemp("", "entangle-dock-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	src := filepath.Join(work, "dockapp.swift")
	exe := filepath.Join(work, "launcher")
	if err := os.WriteFile(src, []byte(dockSwift), 0o600); err != nil {
		return nil, err
	}
	if out, err := exec.Command("swiftc", "-O", "-o", exe, src).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compiling the dock launcher: %v\n%s", err, out)
	}

	var created []string
	for _, nick := range accounts {
		app := filepath.Join(dir, "Claude "+nick+".app")
		if err := buildApp(app, exe, work, nick, bin); err != nil {
			return created, fmt.Errorf("%s: %w", nick, err)
		}
		created = append(created, app)
	}
	return created, nil
}

func buildApp(app, exe, work, nick, bin string) error {
	if err := os.RemoveAll(app); err != nil {
		return err
	}
	macos := filepath.Join(app, "Contents", "MacOS")
	res := filepath.Join(app, "Contents", "Resources")
	for _, d := range []string{macos, res} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(macos, "launcher"), data, 0o755); err != nil {
		return err
	}

	// Icon: a rounded square whose colour comes from the name, initial on top.
	h := fnv.New32a()
	h.Write([]byte(nick))
	hue := float64(h.Sum32()%360) / 360
	png := filepath.Join(work, nick+".png")
	initial := strings.ToUpper(string([]rune(nick)[:1]))
	if out, err := exec.Command(exe, "--render-icon", png, initial, fmt.Sprintf("%.3f", hue)).CombinedOutput(); err != nil {
		return fmt.Errorf("rendering icon: %v\n%s", err, out)
	}
	set := filepath.Join(work, nick+".iconset")
	if err := os.MkdirAll(set, 0o755); err != nil {
		return err
	}
	for _, sz := range []int{16, 32, 64, 128, 256, 512} {
		for _, scale := range []int{1, 2} {
			name := fmt.Sprintf("icon_%dx%d.png", sz, sz)
			if scale == 2 {
				name = fmt.Sprintf("icon_%dx%d@2x.png", sz, sz)
			}
			if out, err := exec.Command("sips", "-z", fmt.Sprint(sz*scale), fmt.Sprint(sz*scale), png, "--out", filepath.Join(set, name)).CombinedOutput(); err != nil {
				return fmt.Errorf("sips: %v\n%s", err, out)
			}
		}
	}
	if out, err := exec.Command("iconutil", "-c", "icns", set, "-o", filepath.Join(res, "AppIcon.icns")).CombinedOutput(); err != nil {
		return fmt.Errorf("iconutil: %v\n%s", err, out)
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Claude %[1]s</string>
<key>CFBundleDisplayName</key><string>Claude %[1]s</string>
<key>CFBundleIdentifier</key><string>org.sctg.entangle.claude.%[1]s</string>
<key>CFBundleExecutable</key><string>launcher</string>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>1</string>
<key>LSMinimumSystemVersion</key><string>11.0</string>
<key>NSHighResolutionCapable</key><true/>
<key>EntangleAccount</key><string>%[1]s</string>
<key>EntangleBinary</key><string>%[2]s</string>
</dict></plist>
`, plistEscaper.Replace(nick), plistEscaper.Replace(bin))
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		return err
	}
	// Ad-hoc signature: required for a locally built binary to run on Apple silicon.
	if out, err := exec.Command("codesign", "--force", "--deep", "--sign", "-", app).CombinedOutput(); err != nil {
		return fmt.Errorf("codesign: %v\n%s", err, out)
	}
	return nil
}

// PinToDock appends the apps to the Dock and restarts it. This edits the user's
// Dock preferences, so callers only do it on explicit request.
func PinToDock(apps []string) error {
	for _, app := range apps {
		entry := fmt.Sprintf(`<dict><key>tile-data</key><dict><key>file-data</key><dict><key>_CFURLString</key><string>%s</string><key>_CFURLStringType</key><integer>0</integer></dict></dict></dict>`,
			plistEscaper.Replace(app))
		if out, err := exec.Command("defaults", "write", "com.apple.dock", "persistent-apps", "-array-add", entry).CombinedOutput(); err != nil {
			return fmt.Errorf("defaults: %v\n%s", err, out)
		}
	}
	return exec.Command("killall", "Dock").Run()
}
