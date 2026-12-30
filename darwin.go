//go:build darwin

package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const launchAgent = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key><array>
		<string>%s</string>
		<string>-home</string><string>%s</string>
		<string>--daemon</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
</dict></plist>
`

func autostartOS(name, exe, home, action string) (bool, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	dir := filepath.Dir(exe)
	content := fmt.Sprintf(launchAgent, name, xmlEscape(exe), xmlEscape(home),
		xmlEscape(filepath.Join(dir, "ysync.out")), xmlEscape(filepath.Join(dir, "ysync.err")))
	return autostartFile(filepath.Join(user, "Library", "LaunchAgents", name+".plist"), content, action)
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // strings.Builder writes cannot fail
	return b.String()
}
