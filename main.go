package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/term"
	"io"
	"log"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/svanichkin/ygg"
	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
)

var serviceCommand func(string, string) error

const help = `ysync [-home DIR] [-lang CODE] COMMAND

  (no arguments)                  interactive settings in a terminal
  -d                              start a detached daemon
  --daemon                        run under a supervisor and log beside ysync
  daemon start|stop|restart|status
  service install|remove          Windows Service (administrator)
  finder enable|disable|status    Finder badges on macOS
  autostart enable|disable|status  manage login startup for the current user
  init                            generate a device identity and config
  address                         print this device's Yggdrasil address
  device add ADDRESS              link a device
  device remove ADDRESS           unlink a device
  device exclude|unexclude ADDRESS NAME PATH
  device share ADDRESS NAME DIR    add a new folder for just this peer
  device allow|deny ADDRESS NAME   enable or disable a folder for a device
  device list                     list linked devices
  listen add|remove URI           accept a Yggdrasil link, e.g. tcp://0.0.0.0:9200
  peer add|remove URI             connect to a Yggdrasil link
  share NAME DIRECTORY [PATH...]  share all or selected relative subtrees
  unshare NAME                    stop sharing locally and keep files
  only NAME [PATH...]             replace subscriptions (no paths means all)
  include NAME PATH               subscribe to a file or subtree
  unexclude NAME PATH             remove an exclusion without changing includes
  exclude NAME PATH               omit a file or subtree (takes priority)
  policy NAME auto|ask|both|newest
  rule @|NAME SELECTOR ACTION     @ for global, e.g. rule @ text merge
  config                          print config path and settings
  start                           run continuously until interrupted
  sync                            scan and exchange once with running peers
  status                          scan and show local status and last receipts
  conflicts [NAME]                list pending conflicts
  resolve NAME ID later|earlier|both
  history                         list recorded changes
  verify                          verify stored data and journal

Use YSYNC_HOME or -home for a separate identity. Stop the daemon before changing
settings or opening the database in another process. See README.md.`

func main() {
	log.SetFlags(0)
	home := os.Getenv("YSYNC_HOME")
	if home == "" {
		dir, e := os.UserConfigDir()
		if e != nil {
			log.Fatal(e)
		}
		home = filepath.Join(dir, "ysync")
	}
	flag.StringVar(&home, "home", home, "state directory")
	detached := flag.Bool("d", false, "start a detached daemon")
	watcher := flag.Bool("watch", false, "supervise a local daemon")
	background := flag.Bool("daemon", false, "run synchronization service")
	flag.Usage = func() { fmt.Println(help) }
	language := flag.String("lang", "", "menu language")
	flag.Parse()
	useLanguage(*language)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var err error
	home, err = filepath.Abs(home)
	if err != nil {
		log.Fatal(err)
	}
	switch {
	case *watcher:
		if *detached || *background || flag.NArg() != 0 {
			log.Fatal("--watch takes no commands")
		}
		err = watch(ctx, home)
	case *detached:
		if *background || flag.NArg() != 0 {
			log.Fatal("-d takes no commands")
		}
		err = execute(ctx, home, []string{"daemon", "start"})
	case *background:
		if flag.NArg() != 0 {
			log.Fatal("--daemon takes no commands")
		}
		err = daemon(ctx, home)
	case flag.NArg() == 0 && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())):
		err = interfaceUI(ctx, home)
	default:
		err = execute(ctx, home, flag.Args())
	}
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func execute(ctx context.Context, home string, args []string) error {
	return command(ctx, home, args, os.Stdout, nil, nil)
}
func command(ctx context.Context, home string, args []string, out io.Writer, snapshot *config, ready func() error) (err error) {
	if len(args) == 0 || args[0] == "help" {
		fmt.Println(help)
		return nil
	}
	cmd, a := args[0], args[1:]
	if home == "" {
		return errors.New("empty state directory")
	}
	if cmd == "service" && serviceCommand != nil && len(a) == 1 {
		return serviceCommand(home, a[0])
	}
	if cmd == "init" && len(a) == 0 {
		return initHome(home)
	}
	if cmd == "daemon" && len(a) == 1 {
		state, e := control(home, a[0])
		if e == nil {
			fmt.Println(state)
		}
		return e
	}
	if cmd == "finder" && len(a) == 1 {
		enabled, e := finderSetting(home, a[0])
		if e == nil {
			fmt.Printf("finder=%t\n", enabled)
		}
		return e
	}
	if cmd == "autostart" && len(a) == 1 {
		if a[0] == "enable" {
			if _, e := readKey(home); e != nil {
				return e
			}
		}
		enabled, e := autostart(home, a[0])
		if e == nil {
			fmt.Printf("autostart=%t\n", enabled)
		}
		return e
	}
	home, err = canonical(home)
	if err != nil {
		return fmt.Errorf("state directory (run ysync init first): %w", err)
	}
	key, err := readKey(home)
	if err != nil {
		return err
	}
	addr := address(key)
	if cmd == "address" && len(a) == 0 {
		fmt.Println(addr)
		return nil
	}
	if cmd == "config" && len(a) == 0 {
		file := filepath.Join(home, "config.json")
		b, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		fmt.Printf("%s\n%s", file, b)
		return nil
	}
	// Config edits never open the running node's index.
	switch cmd {
	case "rule", "share", "only", "include", "exclude", "unexclude", "policy", "listen", "peer":
		lock, e := waitLock(ctx, home, "config.lock")
		if e != nil {
			return e
		}
		defer lock.Close()
		c, e := load(home)
		if e != nil {
			return e
		}
		if e = c.edit(cmd, a); e != nil {
			return e
		}
		if e = c.validate(home); e != nil {
			return e
		}
		return save(home, c)
	case "unshare", "device", "status", "conflicts", "resolve", "history", "verify":
		release, e := acquireIndex(ctx, home)
		if e != nil {
			return e
		}
		defer release()
	}
	var c config
	if snapshot != nil {
		c = *snapshot
	} else if cmd != "device" && cmd != "unshare" {
		c, err = load(home)
		if err != nil {
			return err
		}
		if cmd != "history" {
			if err = c.validate(home); err != nil {
				return err
			}
		}
	}
	cfg := y.Config{Exclude: c.filters(), Shared: c.shared(), Key: key, Address: addr, Dir: filepath.Join(home, "state"), OnError: func(name, k string, e error) { log.Printf("%s %q: %v", name, k, e) }}
	var peerCount func() int
	var network *ygg.Node
	if cmd == "start" || cmd == "sync" {
		if len(a) != 0 {
			return usage(cmd)
		}
		configureCatalog(ctx, home, addr, &cfg)
		cfg.DeviceName = func() string {
			current, err := load(home)
			if err != nil {
				return ""
			}
			if name := current.Names[addr]; name != "" {
				return name
			}
			return defaultDeviceName()
		}
		cfg.OnDeviceName = func(peer, name string) { learnDeviceName(home, peer, name) }
		net, e := openOverlay(home, key, c)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, net.Close()) }()
		peerCount = func() int { return activePeers(net.Core.GetPeers()) }
		cfg.Network = net
		network = net
	}
	n, err := y.Open(cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, n.Close()) }()
	if network != nil && c.automaticNetwork() {
		defer startDirectLinks(network, addr, n.Devices(), n.OnlineDevices)()
	}
	if cmd == "unshare" {
		if len(a) < 1 || len(a) > 2 || !validName.MatchString(a[0]) {
			return usage(cmd)
		}
		lock, e := waitLock(ctx, home, "config.lock")
		if e != nil {
			return e
		}
		defer lock.Close()
		current, e := load(home)
		if e != nil {
			return e
		}
		s, ok := current.Shares[a[0]]
		if !ok || len(a) == 2 && a[1] != s.Path {
			return errors.New(tr("Disconnected"))
		}
		delete(current.Shares, a[0])
		if e = current.validate(home); e != nil {
			return e
		}
		if e = save(home, current); e != nil {
			return e
		}
		// Release this ID only after the updated configuration is durable.
		if e = folder.Forget(n, a[0]); e != nil {
			return fmt.Errorf(tr("CleanupFailed"), e)
		}
		return nil
	}
	if cmd == "device" {
		if len(a) == 1 && a[0] == "list" {
			for _, d := range n.Devices() {
				fmt.Println(d)
			}
			return nil
		}
		return editDevice(ctx, home, n, a)
	}
	switch cmd {
	case "history":
		if len(a) != 0 {
			return usage(cmd)
		}
		for ev, e := range n.History() {
			if e != nil {
				return e
			}
			fmt.Printf("%s %s %s %q deleted=%t\n", time.UnixMilli(ev.At).Format(time.RFC3339), ev.What, ev.Change.Collection, ev.Change.Key, ev.Change.Deleted)
		}
		return nil
	case "resolve":
		if len(a) != 3 {
			return usage(cmd)
		}
	case "conflicts":
		if len(a) > 1 {
			return usage(cmd)
		}
	case "start", "sync", "status", "verify":
		if len(a) != 0 {
			return usage(cmd)
		}
	default:
		return usage(cmd)
	}
	if len(c.Shares) == 0 && cmd != "start" {
		return errors.New("no folders configured, run ysync share NAME DIRECTORY")
	}
	fs := map[string]*folder.Folder{}
	var handlers map[string]folder.Resolver
	if cmd == "start" || cmd == "sync" {
		if programs := resolverPrograms(); len(programs) > 0 {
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
		opts, e := s.options(5*time.Second, c.Rules, handlers)
		if e != nil {
			return e
		}
		f, e := folder.Share(n, name, s.Path, opts)
		if e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		fs[name] = f
		if e = f.Scan(ctx); e != nil {
			return fmt.Errorf("scan %s: %w", name, e)
		}
	}
	switch cmd {
	case "start":
		defer watchCatalog(ctx, home, n)()
		if ready != nil {
			stopReport := reportPeers(home, peerCount, n.OnlineDevices)
			defer stopReport()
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
			fmt.Printf("%s %q items=%d conflicts=%d\n", name, c.Shares[name].Path, len(n.Items(name)), len(conflicts))
			for _, s := range n.Status(name) {
				fmt.Printf("  %s behind=%t last=%s\n", s.Device, s.Behind, s.Last.Format(time.RFC3339))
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
					return usage(cmd)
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

func usage(cmd string) error {
	return fmt.Errorf("invalid command or arguments for %q, see ysync help", cmd)
}

func (c *config) edit(cmd string, a []string) error {
	if cmd == "rule" {
		return c.editRule(a)
	}
	if cmd == "share" {
		if len(a) < 2 {
			return usage(cmd)
		}
		if _, ok := c.Shares[a[0]]; ok {
			return errors.New("folder already configured")
		}
		dir, e := canonical(a[1])
		if e != nil {
			return e
		}
		c.Shares[a[0]] = share{Path: dir, Include: slices.Clone(a[2:]), Policy: "auto"}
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
		return usage(cmd)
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
			return usage(cmd)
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

func address(key ed25519.PrivateKey) string { return y.AddressOf(key.Public().(ed25519.PublicKey)) }
