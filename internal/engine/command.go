package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/svanichkin/ygg"
	"github.com/svanichkin/ysync/internal/profile"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

func Execute(ctx context.Context, home string, args []string) error {
	return Command(ctx, home, args, io.Discard)
}

// Command routes all command output to the caller, including in an interactive session.
func Command(ctx context.Context, home string, args []string, out io.Writer) error {
	return run(ctx, home, args, out, nil, nil)
}

// RunSession uses the supervisor's validated configuration snapshot when supplied.
func RunSession(ctx context.Context, home string, snapshot *profile.Config, ready func() error) error {
	return run(ctx, home, []string{"start"}, io.Discard, snapshot, ready)
}

func run(ctx context.Context, home string, args []string, out io.Writer, snapshot *profile.Config, ready func() error) (err error) {
	if len(args) == 0 {
		return profile.UsageError("")
	}
	cmd, a := args[0], args[1:]
	if home == "" {
		return errors.New("empty state directory")
	}
	if cmd == "init" && len(a) == 0 {
		if err := profile.InitHome(home); err != nil {
			return err
		}
		cmd = "address"
	}
	home, err = profile.Canonical(home)
	if err != nil {
		return fmt.Errorf("state directory (run ysync init first): %w", err)
	}
	key, err := profile.ReadKey(home)
	if err != nil {
		return err
	}
	addr := profile.Address(key)
	if cmd == "address" && len(a) == 0 {
		fmt.Fprintln(out, addr)
		return nil
	}
	if cmd == "config" && len(a) == 0 {
		file := filepath.Join(home, "config.json")
		b, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		fmt.Fprintf(out, "%s\n%s", file, b)
		return nil
	}
	// Config edits never open the running node's index.
	switch cmd {
	case "rule", "share", "only", "include", "exclude", "unexclude", "policy", "listen", "peer":
		return profile.ApplyEdit(ctx, home, cmd, a)
	case "unshare", "device", "status", "conflicts", "resolve", "history", "verify":
		release, e := profile.AcquireIndex(ctx, home)
		if e != nil {
			return e
		}
		defer release()
	}
	var c profile.Config
	if snapshot != nil {
		c = *snapshot
	} else if cmd != "device" && cmd != "unshare" {
		c, err = profile.Load(home)
		if err != nil {
			return err
		}
		if cmd != "history" {
			if err = c.Validate(home); err != nil {
				return err
			}
		}
	}
	cfg := y.Config{Exclude: c.Filters(), Shared: c.Shared(), Key: key, Address: addr, Dir: filepath.Join(home, "state"), OnError: func(name, k string, e error) { log.Printf("%s %q: %v", name, k, e) }}
	var peerCount func() int
	var network *ygg.Node
	if cmd == "start" || cmd == "sync" {
		if len(a) != 0 {
			return profile.UsageError(cmd)
		}
		profile.ConfigureCatalog(ctx, home, addr, &cfg)
		cfg.DeviceName = func() string {
			current, err := profile.Load(home)
			if err != nil {
				return ""
			}
			if name := current.Names[addr]; name != "" {
				return name
			}
			return profile.DefaultDeviceName()
		}
		cfg.OnDeviceName = func(peer, name string) { profile.LearnDeviceName(home, peer, name) }
		net, e := openOverlay(home, key, c)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, net.Close()) }()
		peerCount = func() int { return ActivePeers(net.Core.GetPeers()) }
		cfg.Network = net
		network = net
	}
	n, err := y.Open(cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, n.Close()) }()
	// A large initial scan can take minutes. Report live links as soon as the
	// node opens, without declaring the sync session ready prematurely.
	var denied atomic.Pointer[string]
	if cmd == "start" && ready != nil {
		defer reportPeers(home, peerCount, n.OnlineDevices, denied.Load)()
	}
	if network != nil && c.AutomaticNetwork() {
		defer startDirectLinks(network, addr, n.Devices(), n.OnlineDevices)()
	}
	if cmd == "unshare" {
		return profile.Unshare(ctx, home, n, a)
	}
	if cmd == "device" {
		if len(a) == 1 && a[0] == "list" {
			for _, d := range n.Devices() {
				fmt.Fprintln(out, d)
			}
			return nil
		}
		return profile.EditDevice(ctx, home, n, a)
	}
	switch cmd {
	case "history":
		if len(a) != 0 {
			return profile.UsageError(cmd)
		}
		for ev, e := range n.History() {
			if e != nil {
				return e
			}
			fmt.Fprintf(out, "%s %s %s %q deleted=%t\n", time.UnixMilli(ev.At).Format(time.RFC3339), ev.What, ev.Change.Collection, ev.Change.Key, ev.Change.Deleted)
		}
		return nil
	case "resolve":
		if len(a) != 3 {
			return profile.UsageError(cmd)
		}
	case "conflicts":
		if len(a) > 1 {
			return profile.UsageError(cmd)
		}
	case "start", "sync", "status", "verify":
		if len(a) != 0 {
			return profile.UsageError(cmd)
		}
	default:
		return profile.UsageError(cmd)
	}
	if len(c.Shares) == 0 && cmd != "start" {
		return errors.New("no folders configured, run ysync share NAME DIRECTORY")
	}
	fs := map[string]*folder.Folder{}
	var handlers map[string]folder.Resolver
	if cmd == "start" || cmd == "sync" {
		if programs := ResolverPrograms(); len(programs) > 0 {
			scratch, e := os.MkdirTemp("", "ysync-resolver-")
			if e != nil {
				return e
			}
			// Folder.Close waits for pending resolvers before this cleanup runs.
			defer os.RemoveAll(scratch)
			handlers = resolverHandlers(programs, scratch)
		}
	}
	names := slices.Sorted(maps.Keys(c.Shares))
	if cmd == "resolve" || cmd == "conflicts" && len(a) == 1 {
		if _, ok := c.Shares[a[0]]; !ok {
			return fmt.Errorf("unknown folder %q", a[0])
		}
		names = []string{a[0]}
	}
	for _, name := range names {
		s := c.Shares[name]
		opts, e := s.Options(5*time.Second, c.Rules, handlers)
		if e != nil {
			return e
		}
		f, e := folder.Share(n, name, s.Path, opts)
		if e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		fs[name] = f
		if ready != nil && c.AutomaticNetwork() {
			e = scanWhenReadable(ctx, s.Path, f.Scan, &denied)
		} else {
			e = f.Scan(ctx)
		}
		if e != nil {
			return fmt.Errorf("scan %s: %w", name, e)
		}
	}
	switch cmd {
	case "start":
		defer profile.WatchCatalog(ctx, home, n)()
		if ready != nil {
			defer startMonitor(home, c, n, fs, network.Core.GetPeers)()
			if e := ready(); e != nil {
				return e
			}
		} else {
			log.Printf("ysync %s, %d folders, %d devices", addr, len(fs), len(n.Devices()))
		}
		stop := startBadges(ctx, home, c, n, fs)
		defer stop()
		return serve(ctx, n, fs)
	case "sync":
		if len(n.Devices()) == 0 {
			return errors.New("no linked devices")
		}
		return n.Sync(ctx)
	case "verify":
		return n.Verify(ctx)
	}
	for _, name := range names {
		conflicts, e := fs[name].Conflicts()
		if e != nil {
			return e
		}
		if cmd == "status" {
			fmt.Fprintf(out, "%s %q items=%d conflicts=%d\n", name, c.Shares[name].Path, len(n.Items(name)), len(conflicts))
			for _, s := range n.Status(name) {
				fmt.Fprintf(out, "  %s behind=%t last=%s\n", s.Device, s.Behind, s.Last.Format(time.RFC3339))
			}
			continue
		}
		for _, x := range conflicts {
			id := fmt.Sprintf("%x", sha256.Sum256([]byte(x.Earlier)))[:24]
			if cmd == "conflicts" {
				fmt.Fprintf(out, "%s %s %q earlier=%q\n", name, id, x.Path, x.Earlier)
				continue
			}
			if name == a[0] && id == a[1] {
				ans, ok := map[string]folder.Answer{"later": folder.Later, "earlier": folder.Earlier, "both": folder.Both}[a[2]]
				if !ok {
					return profile.UsageError(cmd)
				}
				return fs[name].Resolve(ctx, x, ans)
			}
		}
	}
	if cmd == "resolve" {
		return errors.New("no such conflict, run ysync conflicts")
	}
	return nil
}

// The automatic daemon has published its waiting marker. Keep the node and
// its peer report alive, but never serve a partially scanned collection.
func scanWhenReadable(ctx context.Context, name string, scan func(context.Context) error, denied *atomic.Pointer[string]) error {
	defer denied.Store(nil)
	for {
		err := scan(ctx)
		if !errors.Is(err, os.ErrPermission) {
			return err
		}
		if denied.Swap(&name) == nil {
			log.Printf("scan %s: %v; waiting for folder access", name, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}
