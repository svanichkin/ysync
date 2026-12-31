// Command finderbuild packages the optional native Finder Sync extension on macOS.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

func run(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatal(err)
	}
}
func bundle(dir, name, id, kind, extra string) string {
	contents := filepath.Join(dir, "Contents")
	binaries := filepath.Join(contents, "MacOS")
	if err := os.MkdirAll(binaries, 0755); err != nil {
		log.Fatal(err)
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>%s</string>
<key>CFBundleSupportedPlatforms</key><array><string>MacOSX</string></array>
<key>CFBundleName</key><string>Ysync Finder</string>
<key>CFBundleExecutable</key><string>%s</string>
<key>CFBundlePackageType</key><string>%s</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>CFBundleVersion</key><string>2</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
%s</dict></plist>`, id, name, kind, extra)
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0644); err != nil {
		log.Fatal(err)
	}
	return filepath.Join(binaries, name)
}
func main() {
	const id = "io.svanichkin.ysync.finder"
	const app = "bin/Ysync Finder.app"
	const plugin = app + "/Contents/PlugIns/Badges.appex"
	cert := os.Getenv("YSYNC_SIGN_IDENTITY")
	if cert == "" {
		cert = "-"
	}
	host := bundle(app, "YsyncFinder", id, "APPL", "")
	ext := bundle(plugin, "Badges", id+".badges", "XPC!", `<key>NSExtension</key><dict>
<key>NSExtensionPointIdentifier</key><string>com.apple.FinderSync</string>
<key>NSExtensionPrincipalClass</key><string>YSFinder</string></dict>`)
	run("xcrun", "swiftc", "-O", "-application-extension", "-parse-as-library", "-Xlinker", "-e", "-Xlinker", "_NSExtensionMain", "macos/Finder.swift", "-o", ext)
	const widget = app + "/Contents/PlugIns/Status.appex"
	status := bundle(widget, "Status", id+".status", "XPC!", `<key>NSExtension</key><dict><key>NSExtensionPointIdentifier</key><string>com.apple.widgetkit-extension</string></dict>`)
	run("xcrun", "swiftc", "-O", "-parse-as-library", "-application-extension", "-Xlinker", "-e", "-Xlinker", "_NSExtensionMain", "macos/Monitor.swift", "macos/Dashboard.swift", "macos/Widget.swift", "-o", status)
	run("codesign", "--force", "--sign", cert, "--entitlements", "macos/Widget.entitlements", widget)
	run("xcrun", "swiftc", "-O", "-parse-as-library", "macos/Monitor.swift", "macos/Dashboard.swift", "macos/Host.swift", "-o", host)
	run("codesign", "--force", "--sign", cert, "--entitlements", "macos/Finder.entitlements", plugin)
	run("codesign", "--force", "--sign", cert, app)
	run("codesign", "--verify", "--deep", "--strict", app)
}
