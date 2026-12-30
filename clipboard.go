package main

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func copyAddress(value string) error {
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
	c.minWidth = max(len(value), len([]rune("Скопировано"))) + 3
	c.add(value, nil, func() {
		if err := copyAddress(value); err != nil {
			m.message(err.Error())
			return
		}
		m.copied = &c.items[0]
		m.copyReset = time.After(1200 * time.Millisecond)
	})
	c.items[0].icon = "⧉"
	m.sub(parent, title, c)
}
