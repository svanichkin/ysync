package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/svanichkin/yggsync/folder"
)

// Only programs explicitly configured by the local process owner can run.
// Config files select a handler by name, never a command line.
func ResolverPrograms() map[string]string {
	programs := map[string]string{}
	for _, env := range os.Environ() {
		key, exe, _ := strings.Cut(env, "=")
		action := "external"
		if key != "YSYNC_RESOLVER" {
			name, ok := strings.CutPrefix(key, "YSYNC_RESOLVER_")
			if !ok {
				continue
			}
			action += ":" + strings.ToLower(name)
		}
		if !filepath.IsAbs(exe) || (folder.Rules{"default": action}).Validate() != nil {
			continue
		}
		programs[action] = exe
	}
	return programs
}

func resolverHandlers(programs map[string]string, scratch string) map[string]folder.Resolver {
	handlers := map[string]folder.Resolver{}
	for action, exe := range programs {
		handlers[action] = func(ctx context.Context, now, earlier string) (string, error) {
			path, err := runResolver(ctx, scratch, exe, now, earlier)
			if err != nil {
				log.Printf("%s: %v", action, err)
			}
			return path, err
		}
	}
	return handlers
}

func copyVersion(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("resolver needs regular files")
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	opened, err := in.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(st, opened) {
		return errors.New("resolver input changed")
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// The helper sees copies and creates a separate result. The library rechecks
// both versions before installing the result.
func runResolver(ctx context.Context, scratch, exe, now, earlier string) (string, error) {
	dir, err := os.MkdirTemp(scratch, "conflict-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	a, b, out := filepath.Join(dir, "now"), filepath.Join(dir, "earlier"), filepath.Join(dir, "result")
	if err = copyVersion(now, a); err != nil {
		return "", err
	}
	if err = copyVersion(earlier, b); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, a, b, out)
	cmd.Dir = dir
	if err = cmd.Run(); err != nil {
		return "", fmt.Errorf("resolver: %w", err)
	}
	st, err := os.Lstat(out)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("resolver did not produce a regular file")
	}
	result, err := os.CreateTemp(scratch, "result-")
	if err != nil {
		return "", err
	}
	path := result.Name()
	if err = result.Close(); err == nil {
		err = os.Rename(out, path)
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}
