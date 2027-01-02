package tui

import (
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/svanichkin/ysync/internal/engine"
)

func isServiceCommand(name string) bool { return name == "daemon" || name == "autostart" }

// runMenu executes a menu command and returns the text to display.
func runMenu(ctx context.Context, home string, args []string) menuResult {
	var msg string
	var err error
	switch args[0] {
	case "conflicts":
		var b strings.Builder
		err = engine.Command(ctx, home, args, &b)
		msg = b.String()
	case "resolve", "device", "share", "unshare", "rule", "exclude", "unexclude":
		err = engine.Execute(ctx, home, args)
	case "logs":
		var id string
		if len(args) > 1 {
			id = args[1]
		}
		return menuResult{args: args, logs: readLogs(home, id)}
	default:
		// Run daemon changes through the CLI so quitting the menu mid-restart
		// cannot interrupt the transition between stopping and starting.
		exe, e := os.Executable()
		err = e
		if e == nil {
			var cmd *exec.Cmd
			argv := append([]string{"-home", home}, args...)
			if isServiceCommand(args[0]) {
				cmd = exec.Command(exe, argv...)
			} else {
				cmd = exec.CommandContext(ctx, exe, argv...)
			}
			b, e := cmd.Output()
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
	logs    []logLine
	changes *changePage
	archive *engine.Archive
	args    []string
	text    string
	err     error
}
