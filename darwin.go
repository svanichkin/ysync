//go:build darwin

package main

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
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
	<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
	<key>ThrottleInterval</key><integer>10</integer>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
</dict></plist>
`

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // strings.Builder writes cannot fail
	return b.String()
}

func newAgent(name, exe, home string) (fileAgent, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return fileAgent{}, err
	}
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	dir := filepath.Dir(exe)
	content := fmt.Sprintf(launchAgent, name, xmlEscape(exe), xmlEscape(home),
		xmlEscape(filepath.Join(dir, "ysync.out")), xmlEscape(filepath.Join(dir, "ysync.err")))
	return fileAgent{path: filepath.Join(user, "Library", "LaunchAgents", name+".plist"), home: home, domain: domain, target: domain + "/" + name, content: content}, nil
}

func launchctl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/bin/launchctl", args...).CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("launchctl %s: %w: %s", args[0], err, strings.TrimSpace(string(b)))
	}
	return string(b), nil
}

func (a fileAgent) loaded() (bool, error) {
	out, err := launchctl("print", a.target)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 113 {
			return false, nil
		}
		return false, err
	}
	for line := range strings.SplitSeq(out, "\n") {
		if strings.TrimSpace(line) == "path = "+a.path {
			return true, nil
		}
	}
	return false, fmt.Errorf("%s belongs to a different launch agent", a.target)
}

func previousExit(home string) string {
	out, _ := launchctl("print", fmt.Sprintf("gui/%d/%s", os.Getuid(), agentLabel(home)))
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "last terminating signal =") || strings.HasPrefix(line, "last exit code =") {
			return line
		}
	}
	return "exit status unknown"
}

func (a fileAgent) unload() error {
	if _, err := launchctl("bootout", a.target); err != nil {
		return err
	}
	until := time.Now().Add(30 * time.Second)
	for time.Now().Before(until) {
		loaded, err := a.loaded()
		if err != nil || !loaded {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("launch agent unload still pending")
}

func (a fileAgent) launch() error {
	if _, err := launchctl("enable", a.target); err != nil {
		return err
	}
	_, err := launchctl("bootstrap", a.domain, a.path)
	return err
}
func (a fileAgent) remove() error { _, err := autostartFile(a.path, a.content, "disable"); return err }
func autostartOS(name, exe, home, action string) (bool, error) {
	return agentAutostart(name, exe, home, action)
}
