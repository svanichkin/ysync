package main

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func copyText(value string) error {
	var command []string
	switch runtime.GOOS {
	case "darwin":
		command = []string{"pbcopy"}
	case "windows":
		command = []string{"clip.exe"}
	default:
		for _, args := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
			if _, err := exec.LookPath(args[0]); err == nil {
				command = args
				break
			}
		}
	}
	if len(command) == 0 {
		return errors.New("Буфер обмена недоступен")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin = strings.NewReader(value)
	return cmd.Run()
}

func (m *classic) addressMenu(parent *column, title, value string) {
	c := new(column)
	m.copyRow(c, value, value)
	m.sub(parent, title, c)
}

func (m *classic) copyRow(c *column, label, value string) {
	i := len(c.items)
	c.minWidth = max(c.minWidth, len([]rune("Скопировано"))+3)
	c.add(label, nil, func() {
		if err := copyText(value); err != nil {
			m.message(err.Error())
			return
		}
		m.copied = &c.items[i]
		m.copyReset = time.After(1200 * time.Millisecond)
	})
	c.items[i].icon = "⧉"
}
