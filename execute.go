package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// runMenu executes a menu command and returns the text to display.
func runMenu(ctx context.Context, home string, args []string) menuResult {
	var msg string
	var err error
	switch args[0] {
	case "conflicts":
		var b strings.Builder
		err = command(ctx, home, args, &b, nil, nil)
		msg = b.String()
	case "resolve", "device", "share", "unshare", "rule", "exclude", "unexclude":
		err = execute(ctx, home, args)
	case "daemon":
		msg, err = control(home, args[1])
	case "logs":
		for _, ext := range []string{"out", "err"} {
			p := logPath(home, ext)
			msg += p + "\n"
			f, e := os.Open(p)
			if e != nil {
				msg += e.Error() + "\n"
				continue
			}
			if st, e := f.Stat(); e == nil {
				buf := make([]byte, 4096)
				n, _ := f.ReadAt(buf, max(0, st.Size()-4096))
				msg += string(buf[:n]) + "\n"
			}
			f.Close()
		}
	default:
		exe, e := os.Executable()
		err = e
		if e == nil {
			b, e := exec.CommandContext(ctx, exe, append([]string{"-home", home}, args...)...).Output()
			msg = string(b)
			err = e
		}
	}
	if e, ok := err.(*exec.ExitError); ok && len(e.Stderr) > 0 {
		msg = string(e.Stderr)
	}
	return menuResult{args: args, text: strings.TrimSpace(msg), err: err}
}

type menuResult struct {
	archive *archive
	args    []string
	text    string
	err     error
}
