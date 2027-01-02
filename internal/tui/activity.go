package tui

import (
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/lang"
	"github.com/svanichkin/ysync/internal/profile"
)

type activityStyle struct {
	key  lang.Key
	mark string
	tone [3]int
}

var (
	addedStyle    = activityStyle{"Added", "+", [3]int{40, 210, 90}}
	deletedStyle  = activityStyle{"Deleted", "−", [3]int{255, 105, 50}}
	changedStyle  = activityStyle{"LocalChange", "✎", [3]int{40, 190, 245}}
	receivedStyle = activityStyle{"Received", "↓", [3]int{65, 145, 255}}
	settledStyle  = activityStyle{"Settled", "✓", [3]int{35, 210, 185}}
	warningStyle  = activityStyle{"Warning", "⚠", [3]int{255, 205, 35}}
	errorStyle    = activityStyle{"Error", "✕", [3]int{245, 50, 70}}
	infoStyle     = activityStyle{"Information", "ℹ", [3]int{140, 155, 255}}
)

func (s activityStyle) row(at time.Time, title string, open func()) entry {
	stamp := ""
	if !at.IsZero() {
		stamp = at.Local().Format("02.01.2006 15:04:05") + "  "
	}
	return entry{mark: s.mark, tone: s.tone, name: stamp + tr(s.key) + "  " + profile.Clean(title), icon: ">", run: open}
}

type logLine struct {
	at    time.Time
	style activityStyle
	text  string
}

func logStyle(ext, msg string) activityStyle {
	msg = strings.TrimSpace(msg)
	level, _, _ := strings.Cut(msg, " ")
	switch strings.ToLower(strings.Trim(level, "[]:")) {
	case "warn", "warning":
		return warningStyle
	case "error", "fatal":
		return errorStyle
	case "info":
		return infoStyle
	}
	if ext == "out" {
		return infoStyle
	}
	for _, prefix := range []string{"config ignored:", "yggsync: the connection ended:", "yggsync: no locks here:", "yggsync: the item has changed meanwhile", "warning:"} {
		if strings.HasPrefix(msg, prefix) {
			return warningStyle
		}
	}
	return errorStyle
}

// Match the daemon's timestamp and quoted file key before using its
// message. A filename containing "warning" must not determine severity.
func parseLog(line, ext, id string) (logLine, bool) {
	stamp, body := time.Time{}, line
	if len(line) > 20 {
		if at, err := time.ParseInLocation("2006/01/02 15:04:05", line[:19], time.Local); err == nil {
			stamp = at
			body = line[20:]
		}
	}
	msg := body
	folder, rest, _ := strings.Cut(body, " ")
	quoted, err := strconv.QuotedPrefix(rest)
	if err == nil && strings.HasPrefix(rest[len(quoted):], ": ") {
		if id != "" && id != folder {
			return logLine{}, false
		}
		msg = rest[len(quoted)+2:]
		if id != "" {
			body = rest
		}
	} else if id != "" {
		return logLine{}, false
	}
	return logLine{stamp, logStyle(ext, msg), body}, true
}

func readLogs(home, id string) []logLine {
	var lines []logLine
	for _, ext := range []string{"out", "err"} {
		path := daemon.LogPath(home, ext)
		data, err := logTail(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				lines = append(lines, logLine{style: errorStyle, text: err.Error()})
			}
			continue
		}
		for _, line := range strings.Split(data, "\n") {
			if line == "" {
				continue
			}
			if l, ok := parseLog(line, ext, id); ok {
				lines = append(lines, l)
			}
		}
	}
	slices.Reverse(lines)
	slices.SortStableFunc(lines, func(a, b logLine) int { return b.at.Compare(a.at) })
	return lines
}

func logTail(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	off := max(int64(0), st.Size()-(64<<10))
	buf, err := io.ReadAll(io.NewSectionReader(f, off, st.Size()-off))
	if err != nil {
		return "", err
	}
	text := string(buf)
	if off != 0 {
		_, text, _ = strings.Cut(text, "\n")
	}
	return text, nil
}

func (m *classic) showLogs(lines []logLine) {
	if len(lines) == 0 {
		m.message(tr("NoEntries"))
		return
	}
	c := new(column)
	for _, l := range lines {
		c.items = append(c.items, m.logEntry(l))
	}
	m.navigation(c, false)
	m.push(c)
}

func (m *classic) logEntry(l logLine) entry {
	return l.style.row(l.at, l.text, func() {
		title := tr(l.style.key)
		if !l.at.IsZero() {
			title += " · " + l.at.Local().Format("02.01.2006 15:04:05")
		}
		m.message(title + "\n" + profile.Clean(l.text))
	})
}
