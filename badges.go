package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
	"golang.org/x/text/unicode/norm"
)

// Finder reads this disposable snapshot. It never needs the device key or index.
type badgeSnapshot struct {
	Updated int64             `json:"updated"`
	Roots   []string          `json:"roots"`
	Files   map[string]string `json:"files"`
}

func badgePath(home string) (string, error) {
	dir, e := os.UserCacheDir()
	if e != nil {
		return "", e
	}
	id := sha256.Sum256([]byte(home))
	return filepath.Join(dir, "io.svanichkin.ysync", fmt.Sprintf("%x.json", id[:8])), nil
}
func finderSetting(home, action string) (bool, error) {
	if runtime.GOOS != "darwin" {
		return false, errors.New("Finder requires macOS")
	}
	flag := filepath.Join(home, "finder.enabled")
	switch action {
	case "enable":
		if _, e := readKey(home); e != nil {
			return false, e
		}
		if e := os.WriteFile(flag, nil, 0600); e != nil {
			return false, e
		}
		return true, nil
	case "disable":
		if e := os.Remove(flag); e != nil && !os.IsNotExist(e) {
			return false, e
		}
		p, e := badgePath(home)
		if e != nil {
			return false, e
		}
		if e = os.Remove(p); os.IsNotExist(e) {
			e = nil
		}
		return false, e
	case "status":
		_, e := os.Stat(flag)
		if os.IsNotExist(e) {
			return false, nil
		}
		return e == nil, e
	}
	return false, usage("finder")
}
func snapshot(ctx context.Context, c config, n *y.Node, fs map[string]*folder.Folder) (badgeSnapshot, error) {
	s := badgeSnapshot{Updated: time.Now().Unix(), Files: map[string]string{}}
	for name, f := range fs {
		root := c.Shares[name].Path
		s.Roots = append(s.Roots, root)
		if f.Waiting() {
			continue
		}
		pending, e := f.Conflicts()
		if e != nil {
			return s, e
		}
		for _, it := range n.Items(name) {
			if ctx.Err() != nil {
				return s, ctx.Err()
			}
			if strings.HasPrefix(it.Key, ".yggsync/") {
				continue
			}
			state := "local"
			if len(n.Copies(name, it.Key)) > 0 {
				state = "copy"
			}
			s.Files[norm.NFC.String(filepath.Join(root, it.Key))] = state
		}
		for _, x := range pending {
			s.Files[norm.NFC.String(filepath.Join(root, x.Path))] = "conflict"
		}
	}
	return s, nil
}
func publishBadges(path string, s badgeSnapshot) error {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".badges-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = errors.Join(json.NewEncoder(f).Encode(s), f.Close()); e == nil {
		e = os.Rename(f.Name(), path)
	}
	return e
}
func startBadges(parent context.Context, home string, c config, n *y.Node, fs map[string]*folder.Folder) func() {
	if runtime.GOOS != "darwin" {
		return func() {}
	}
	path, e := badgePath(home)
	if e != nil {
		log.Print(e)
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		defer os.Remove(path)
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			if on, e := finderSetting(home, "status"); e != nil {
				log.Print(e)
			} else if on {
				s, err := snapshot(ctx, c, n, fs)
				if err == nil {
					err = publishBadges(path, s)
				}
				if err != nil && ctx.Err() == nil {
					log.Printf("Finder: %v", err)
				}
			} else {
				os.Remove(path)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { cancel(); <-stopped }
}
