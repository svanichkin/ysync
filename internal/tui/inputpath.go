package tui

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"runtime"
	"strings"

	"github.com/svanichkin/ysync/internal/profile"
)

// inputPath resolves a folder typed, pasted or dropped into the terminal to the
// canonical path of an existing directory. The literal text wins over any
// decoded reading of it. Variables, globs and commands are never expanded.
func inputPath(raw string) (string, error) {
	candidates, parseErr := inputCandidates(raw, runtime.GOOS == "windows")
	var firstErr error
	for _, candidate := range candidates {
		path, err := existingDir(candidate)
		if err == nil {
			return path, nil
		}
		// A real failure says more than a reading that simply does not exist.
		if firstErr == nil || errors.Is(firstErr, fs.ErrNotExist) {
			firstErr = err
		}
	}
	if parseErr != nil {
		return "", parseErr
	}
	return "", firstErr
}

func existingDir(path string) (string, error) {
	resolved, err := profile.Canonical(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s: not a directory", resolved)
	}
	return resolved, nil
}

// inputCandidates lists the readings of raw in order of preference. An error
// means the last reading was malformed; earlier ones are still worth trying.
func inputCandidates(raw string, windows bool) ([]string, error) {
	line := strings.TrimRight(raw, "\r\n")
	text := strings.TrimSpace(line)
	if text == "" {
		return nil, errors.New("empty folder path")
	}
	candidates := []string{line}
	if text != line {
		candidates = append(candidates, text)
	}

	quoted := len(text) >= 2 && text[0] == text[len(text)-1] && (text[0] == '"' || text[0] == '\'')
	if quoted {
		text = text[1 : len(text)-1]
		if strings.TrimSpace(text) == "" {
			return candidates, errors.New("empty folder path")
		}
		candidates = append(candidates, text)
	}

	if len(text) >= 5 && strings.EqualFold(text[:5], "file:") {
		path, err := fileURIPath(text, windows)
		if err != nil {
			return candidates, err
		}
		return append(candidates, path), nil
	}

	// Backslashes are separators on Windows and literal inside quotes.
	if !windows && !quoted && strings.Contains(text, `\`) {
		candidates = append(candidates, unescapeInput(strings.TrimLeft(line, " \t")))
	}
	return candidates, nil
}

// fileURIPath returns the path of a local file URI, percent-decoded once.
func fileURIPath(uri string, windows bool) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("invalid file URI: %w", err)
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", fmt.Errorf("file URI is not local: %s", uri)
	}
	if !strings.HasPrefix(u.Path, "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid file URI: %s", uri)
	}
	// file:///C:/dir parses to /C:/dir.
	if windows && len(u.Path) >= 3 && u.Path[2] == ':' {
		return u.Path[1:], nil
	}
	return u.Path, nil
}

// unescapeInput removes one level of backslash escaping and the unescaped
// trailing blanks that a Finder drop leaves behind.
func unescapeInput(s string) string {
	out := make([]byte, 0, len(s))
	end := 0
	for i := 0; i < len(s); i++ {
		escaped := s[i] == '\\' && i+1 < len(s)
		if escaped {
			i++
		}
		out = append(out, s[i])
		if escaped || (s[i] != ' ' && s[i] != '\t') {
			end = len(out)
		}
	}
	return string(out[:end])
}
