package profile

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/svanichkin/yggsync/folder"
	"github.com/svanichkin/ysync/internal/lang"

	y "github.com/svanichkin/yggsync"
)

func UsageError(cmd string) error {
	return fmt.Errorf("invalid command or arguments for %q, see ysync help", cmd)
}

func (c *Config) Edit(cmd string, a []string) error {
	if cmd == "rule" {
		return c.editRule(a)
	}
	if cmd == "share" {
		if len(a) < 2 {
			return UsageError(cmd)
		}
		if _, ok := c.Shares[a[0]]; ok {
			return errors.New("folder already configured")
		}
		dir, e := Canonical(a[1])
		if e != nil {
			return e
		}
		c.Shares[a[0]] = Share{Path: dir, Include: slices.Clone(a[2:]), Policy: "auto"}
		return nil
	}
	if cmd == "only" && len(a) > 0 {
		s, ok := c.Shares[a[0]]
		if !ok {
			return fmt.Errorf("unknown folder %q", a[0])
		}
		s.Include = slices.Clone(a[1:])
		c.Shares[a[0]] = s
		return nil
	}
	if len(a) != 2 {
		return UsageError(cmd)
	}
	if cmd == "listen" || cmd == "peer" {
		list := &c.Peers
		if cmd == "listen" {
			list = &c.Listen
		}
		switch a[0] {
		case "add":
			if !slices.Contains(*list, a[1]) {
				*list = append(*list, a[1])
			}
		case "remove":
			*list = slices.DeleteFunc(*list, func(v string) bool { return v == a[1] })
		default:
			return UsageError(cmd)
		}
		return nil
	}
	s, ok := c.Shares[a[0]]
	if !ok {
		return fmt.Errorf("unknown folder %q", a[0])
	}
	if cmd == "policy" {
		s.Policy = a[1]
		s.Rules = nil
	} else {
		p, e := rulePath(a[1])
		if e != nil {
			return e
		}
		if cmd == "unexclude" {
			s.Exclude = slices.DeleteFunc(s.Exclude, func(v string) bool { return v == p })
			c.Shares[a[0]] = s
			return nil
		}
		add := &s.Include
		if cmd == "exclude" {
			add = &s.Exclude
		} else {
			s.Exclude = slices.DeleteFunc(s.Exclude, func(v string) bool { return strings.TrimSuffix(v, "/**") == p })
		}
		if !slices.Contains(*add, p) {
			*add = append(*add, p)
		}
	}
	c.Shares[a[0]] = s
	return nil
}

func Address(key ed25519.PrivateKey) string { return y.AddressOf(key.Public().(ed25519.PublicKey)) }

// ApplyEdit serializes profile changes without opening the running node's index.
func ApplyEdit(ctx context.Context, home, cmd string, a []string) error {
	lock, e := WaitLock(ctx, home, "config.lock")
	if e != nil {
		return e
	}
	defer lock.Close()
	c, e := Load(home)
	if e != nil {
		return e
	}
	if e = c.Edit(cmd, a); e != nil {
		return e
	}
	if e = c.Validate(home); e != nil {
		return e
	}
	return Save(home, c)
}

// Unshare requires exclusive access to the index. The files on disk stay in place.
func Unshare(ctx context.Context, home string, n *y.Node, a []string) error {
	if len(a) < 1 || len(a) > 2 || !ValidName.MatchString(a[0]) {
		return UsageError("unshare")
	}
	lock, e := WaitLock(ctx, home, "config.lock")
	if e != nil {
		return e
	}
	defer lock.Close()
	current, e := Load(home)
	if e != nil {
		return e
	}
	s, ok := current.Shares[a[0]]
	if !ok || len(a) == 2 && a[1] != s.Path {
		return errors.New(lang.T("Disconnected"))
	}
	delete(current.Shares, a[0])
	if e = current.Validate(home); e != nil {
		return e
	}
	if e = Save(home, current); e != nil {
		return e
	}
	// Release this ID only after the updated configuration is durable.
	if e = folder.Forget(n, a[0]); e != nil {
		return fmt.Errorf(lang.T("CleanupFailed"), e)
	}
	return nil
}
