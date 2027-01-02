package engine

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
	"slices"
	"strings"
	"time"

	"github.com/svanichkin/ysync/internal/profile"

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
func FinderSetting(home, action string) (bool, error) {
	if runtime.GOOS != "darwin" {
		return false, errors.New("Finder requires macOS")
	}
	flag := filepath.Join(home, "finder.enabled")
	switch action {
	case "enable":
		if _, e := profile.ReadKey(home); e != nil {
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
	return false, profile.UsageError("finder")
}

type inventoryKey struct{ folder, peer string }
type inventories map[inventoryKey]*y.Inventory

func (views inventories) snapshot(ctx context.Context, c profile.Config, n *y.Node, fs map[string]*folder.Folder) (badgeSnapshot, error) {
	s := badgeSnapshot{Updated: time.Now().Unix(), Files: map[string]string{}}
	online := n.OnlineDevices()
	for key := range views {
		if !slices.Contains(online, key.peer) {
			delete(views, key)
		}
	}
	query, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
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
		missing := make(map[string]bool)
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
			} else {
				missing[it.Key] = true
			}
			s.Files[norm.NFC.String(filepath.Join(root, it.Key))] = state
		}
		// A batch receipt can lag behind files already installed on the peer.
		for _, peer := range online {
			k := inventoryKey{name, peer}
			if len(missing) == 0 {
				if v := views[k]; v != nil {
					v.ClearMatches()
				}
				continue
			}
			if views[k] == nil {
				views[k] = new(y.Inventory)
			}
			view := views[k]
			if !view.Refresh(query, n, name, peer, missing) {
				continue
			}
			for key := range missing {
				if view.Matches(key) {
					s.Files[norm.NFC.String(filepath.Join(root, key))] = "copy"
				}
			}
		}
		for _, x := range pending {
			s.Files[norm.NFC.String(filepath.Join(root, x.Path))] = "conflict"
		}
	}
	return s, nil
}
func publishSnapshot(path string, s any) error {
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
func startBadges(parent context.Context, home string, c profile.Config, n *y.Node, fs map[string]*folder.Folder) func() {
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
		views := inventories{}
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			if on, e := FinderSetting(home, "status"); e != nil {
				log.Print(e)
			} else if on {
				s, err := views.snapshot(ctx, c, n, fs)
				if err == nil {
					err = publishSnapshot(path, s)
				}
				if err != nil && ctx.Err() == nil {
					log.Printf("Finder: %v", err)
				}
			} else {
				clear(views)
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
