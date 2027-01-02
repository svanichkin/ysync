package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/svanichkin/ysync/internal/daemon"
	"github.com/svanichkin/ysync/internal/engine"
	"github.com/svanichkin/ysync/internal/profile"
	"github.com/svanichkin/ysync/internal/tui"
	"golang.org/x/term"
)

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
	tui.UseLanguage(*language)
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
		err = daemon.Watch(ctx, home)
	case *detached:
		if *background || flag.NArg() != 0 {
			log.Fatal("-d takes no commands")
		}
		err = runCLI(ctx, home, []string{"daemon", "start"})
	case *background:
		if flag.NArg() != 0 {
			log.Fatal("--daemon takes no commands")
		}
		err = daemon.Run(ctx, home)
	case flag.NArg() == 0 && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())):
		err = tui.Run(ctx, home)
	default:
		err = runCLI(ctx, home, flag.Args())
	}
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, home string, args []string) error {
	if len(args) == 0 || args[0] == "help" {
		fmt.Println(help)
		return nil
	}
	cmd, a := args[0], args[1:]
	if home == "" {
		return errors.New("empty state directory")
	}
	if cmd == "service" && len(a) == 1 {
		return daemon.ServiceCommand(home, a[0])
	}
	if cmd == "daemon" && len(a) == 1 {
		state, e := daemon.Control(home, a[0])
		if e == nil {
			fmt.Println(state)
		}
		return e
	}
	if cmd == "finder" && len(a) == 1 {
		enabled, e := engine.FinderSetting(home, a[0])
		if e == nil {
			fmt.Printf("finder=%t\n", enabled)
		}
		return e
	}
	if cmd == "autostart" && len(a) == 1 {
		if a[0] == "enable" {
			if _, e := profile.ReadKey(home); e != nil {
				return e
			}
		}
		enabled, e := daemon.Autostart(home, a[0])
		if e == nil {
			fmt.Printf("autostart=%t\n", enabled)
		}
		return e
	}
	return engine.Command(ctx, home, args, os.Stdout)
}
