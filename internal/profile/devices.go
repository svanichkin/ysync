package profile

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/svanichkin/ysync/internal/lang"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

func DefaultDeviceName() string {
	host, _ := os.Hostname()
	return Clean(strings.TrimSuffix(host, ".local"))
}

func LearnDeviceName(home, peer, name string) {
	name = strings.TrimSpace(name)
	if name == "" || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return
	}
	lock, err := configWriteLock(home)
	if err != nil {
		return
	}
	defer lock.Close()
	c, err := Load(home)
	if err != nil || c.Names[peer] == name {
		return
	}
	if c.SetName(peer, name) == nil {
		_ = Save(home, c)
	}
}

func (c *Config) SetName(d, label string) error {
	if label == "" || Clean(label) != label || len([]rune(label)) > 64 {
		return errors.New(lang.T("CheckName"))
	}
	if c.Names == nil {
		c.Names = map[string]string{}
	}
	c.Names[d] = label
	return nil
}

func SaveName(home, addr, old, label string) error {
	lock, err := configWriteLock(home)
	if err != nil {
		return err
	}
	defer lock.Close()
	cfg, err := Load(home)
	if err != nil {
		return err
	}
	if cfg.Names[addr] != old {
		return errors.New(lang.T("NameChanged"))
	}
	if label == "" {
		delete(cfg.Names, addr)
	} else if err := cfg.SetName(addr, label); err != nil {
		return err
	}
	return Save(home, cfg)
}

func (c Config) Filters() map[string]map[string][]string {
	out := make(map[string]map[string][]string)
	for name, s := range c.Shares {
		if len(s.PeerExclude) > 0 {
			out[name] = s.PeerExclude
		}
	}
	return out
}

func (c Config) Shared() map[string][]string {
	out := make(map[string][]string, len(c.Shares))
	for name, s := range c.Shares {
		out[name] = s.Devices
	}
	return out
}

// The caller owns access.lock and session.lock until the config and device
// list have both been saved. Re-linking never restores old grants.
func EditDevice(ctx context.Context, home string, n *y.Node, a []string) error {
	if len(a) < 2 {
		return UsageError("device")
	}
	addr, err := netip.ParseAddr(a[1])
	if err != nil || addr.Zone() != "" || !netip.MustParsePrefix("200::/8").Contains(addr) || addr.String() == n.Address() {
		return errors.New(lang.T("CheckAddress"))
	}
	d := addr.String()
	linked := slices.Contains(n.Devices(), d)
	lock, err := WaitLock(ctx, home, "config.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	c, err := Load(home)
	if err != nil {
		return err
	}
	switch a[0] {
	case "add", "remove":
		if len(a) != 2 {
			return UsageError("device")
		}
		if a[0] == "add" && linked {
			return nil
		}
		delete(c.Groups, d)
		delete(c.Names, d)
		for name, s := range c.Shares {
			delete(s.Groups, d)
			delete(s.PeerExclude, d)
			s.Devices = slices.DeleteFunc(s.Devices, func(p string) bool { return p == d })
			c.Shares[name] = s
		}
		if err = Save(home, c); err != nil {
			return err
		}
		if a[0] == "add" {
			return n.Add(d)
		}
		return n.Remove(d)
	case "exclude", "unexclude", "replace-exclusion":
		replace := a[0] == "replace-exclusion"
		if !linked || (replace && len(a) != 6) || (!replace && (len(a) < 4 || len(a) > 5)) {
			return UsageError("device")
		}
		s, ok := c.Shares[a[2]]
		if !ok || !slices.Contains(s.Devices, d) || len(a) >= 5 && a[4] != s.Path {
			return errors.New(lang.T("NotConnected"))
		}
		p, err := rulePath(a[3])
		if err != nil {
			return err
		}
		if s.PeerExclude == nil {
			s.PeerExclude = map[string][]string{}
		}
		paths := s.PeerExclude[d]
		if replace {
			i := slices.Index(paths, a[5])
			if i < 0 {
				return errors.New(lang.T("ExclusionChanged"))
			}
			if paths[i] == p {
				return nil
			}
			if slices.Contains(paths, p) {
				return errors.New(lang.T("PathExcluded"))
			}
			paths[i] = p
		} else {
			paths = slices.DeleteFunc(paths, func(v string) bool { return v == p })
			if a[0] == "exclude" {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			delete(s.PeerExclude, d)
		} else {
			s.PeerExclude[d] = paths
		}
		c.Shares[a[2]] = s
		return Save(home, c)
	case "repath":
		if !linked || len(a) < 7 {
			return UsageError("device")
		}
		id := a[2]
		s, ok := c.Shares[id]
		if !ok || s.GroupFor(d) != a[3] || s.Path != a[4] || !slices.Contains(s.Devices, d) || !slices.Equal(s.Devices, a[6:]) {
			return errors.New(lang.T("DevicesChanged"))
		}
		next, err := Canonical(a[5])
		if err != nil {
			return err
		}
		next, err = c.FolderScope(home, d, id, filepath.Base(s.Path)).Prepare(next)
		if err != nil {
			return err
		}
		if next == s.Path {
			return nil
		}
		if inside(s.Path, next) || inside(next, s.Path) {
			return errors.New(lang.T("ChooseSeparate"))
		}
		s.Path = next
		c.Shares[id] = s
		if err := c.Validate(home); err != nil {
			return err
		}
		return saveRelocatedFolder(home, n, c, id)
	case "remove-group":
		if !linked || len(a) != 3 {
			return UsageError("device")
		}
		groups := c.GroupsFor(d)
		g, ok := groups[a[2]]
		if !ok || g.Deleted {
			return errors.New(lang.T("GroupRemoved"))
		}
		c.detachGroup(d, a[2])
		groups[a[2]] = SyncGroup{Deleted: true}
		c.putGroups(d, groups)
		return Save(home, c)
	case "bind":
		if len(a) != 6 || !linked {
			return UsageError("device")
		}
		old, exists := c.Shares[a[2]]
		if err := c.BindFolder(home, d, a[3], a[2], a[4], a[5]); err != nil {
			return err
		}
		if exists && old.Path != c.Shares[a[2]].Path {
			return saveRelocatedFolder(home, n, c, a[2])
		}
		return Save(home, c)
	case "share":
		if len(a) != 4 || !linked {
			return UsageError("device")
		}
		if err := c.Edit("share", a[2:]); err != nil {
			return err
		}
		if err := c.Validate(home); err != nil {
			return err
		}
		s := c.Shares[a[2]]
		c.grantDefault(d, n.Address(), &s)
		s.Devices = []string{d}
		c.Shares[a[2]] = s
		return Save(home, c)
	case "allow", "deny":
		if !linked {
			return errors.New(lang.T("Unlinked"))
		}
		if len(a) < 3 || len(a) > 4 {
			return UsageError("device")
		}
		s, ok := c.Shares[a[2]]
		if !ok || len(a) == 4 && a[3] != s.Path {
			return errors.New(lang.T("FolderChanged"))
		}
		s.Devices = slices.DeleteFunc(s.Devices, func(p string) bool { return p == d })
		if a[0] == "deny" {
			delete(s.Groups, d)
		}
		if a[0] == "allow" {
			c.grantDefault(d, n.Address(), &s)
			s.Devices = append(s.Devices, d)
			slices.Sort(s.Devices)
		}
		c.Shares[a[2]] = s
		return Save(home, c)
	}
	return UsageError("device")
}

func saveRelocatedFolder(home string, n *y.Node, c Config, id string) error {
	s := c.Shares[id]
	opts, err := s.Options(5*time.Second, c.Rules, nil)
	if err != nil {
		return err
	}
	// Adopt exactly once while the daemon has yielded its index. A missing
	// mount on a later start must still be treated as unavailable.
	opts.Adopt = true
	f, err := folder.Share(n, id, s.Path, opts)
	if err != nil {
		return err
	}
	return errors.Join(Save(home, c), f.Close())
}

func SavedDevices(home string) ([]string, error) {
	return y.SavedDevices(filepath.Join(home, "state"))
}
