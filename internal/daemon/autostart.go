package daemon

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// autostart applies action (status, enable or disable) to the current user's
// login entry for home and reports whether it is enabled. On macOS and systemd the login agent also
// supervises the running daemon. File entries with unexpected contents are preserved.
func Autostart(home string, action string) (bool, error) {
	if action != "status" && action != "enable" && action != "disable" {
		return false, fmt.Errorf("autostart: unknown action %q", action)
	}
	if home == "" {
		return false, errors.New("autostart: empty home")
	}
	exe, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("autostart: %w", err)
	}
	for _, p := range []*string{&exe, &home} {
		if *p, err = filepath.Abs(*p); err != nil {
			return false, fmt.Errorf("autostart: %w", err)
		}
		if !utf8.ValidString(*p) || strings.IndexFunc(*p, unicode.IsControl) >= 0 {
			return false, fmt.Errorf("autostart: unsupported characters in path %q", *p)
		}
	}
	enabled, err := autostartOS(agentLabel(home), exe, home, action)
	if err != nil {
		return false, fmt.Errorf("autostart %s: %w", action, err)
	}
	return enabled, nil
}

func agentLabel(home string) string {
	hash := sha256.Sum256([]byte(home))
	return fmt.Sprintf("ysync-%x", hash[:8])
}

// autostartFile applies action to a file-based login entry.
func autostartFile(path, content, action string) (bool, error) {
	info, err := os.Lstat(path)
	if err == nil && !info.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file", path)
	}
	if err == nil {
		old, e := os.ReadFile(path)
		if e != nil {
			return false, e
		}
		if !bytes.Equal(old, []byte(content)) {
			return false, fmt.Errorf("different login entry exists at %s", path)
		}
		if action == "disable" {
			return false, os.Remove(path)
		}
		return true, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if action != "enable" {
		return false, nil
	}
	// Write a temporary file and rename it so a partial entry is never visible.
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".ysync-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name()) // fails harmlessly after a successful rename
	_, err = f.WriteString(content)
	if err = errors.Join(err, f.Chmod(0o644), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	return err == nil, err
}
