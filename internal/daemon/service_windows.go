package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/svanichkin/ysync/internal/profile"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

type serviceWorker struct{ home string }

func (w serviceWorker) Execute(_ []string, changes <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	// SCM may already have queued recovery before daemon stop arrived.
	// Reject only that recovery, preserving normal boot and explicit starts.
	marker := filepath.Join(w.home, "service.stopped")
	if _, err := os.Stat(marker); err == nil {
		reason, e := svc.DynamicStartReason()
		if e != nil || reason&svc.StartReasonRestartOnFailure != 0 {
			return false, 0
		}
		if e = os.Remove(marker); e != nil && !os.IsNotExist(e) {
			return true, 1
		}
	} else if !os.IsNotExist(err) {
		return true, 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exit := make(chan error, 1)
	go func() { exit <- Run(ctx, w.home) }()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- current
	for {
		select {
		case c := <-changes:
			switch c.Cmd {
			case svc.Interrogate:
				status <- current
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending, WaitHint: 30000}
				cancel()
				<-exit
				return false, 0
			}
		case e := <-exit:
			if e != nil {
				return true, 1
			}
			return false, 0
		}
	}
}

// Open with only the rights needed for this operation. Never control an
// unrelated service whose name happens to match the profile.
func installed(home string, access uint32) (*mgr.Service, error) {
	h, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return nil, e
	}
	defer windows.CloseServiceHandle(h)
	name := agentLabel(home)
	handle, e := windows.OpenService(h, windows.StringToUTF16Ptr(name), access|windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
	if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	s := &mgr.Service{Name: name, Handle: handle}
	cfg, e := s.Config()
	if e != nil {
		s.Close()
		return nil, e
	}
	exe, e := os.Executable()
	if e != nil || cfg.BinaryPathName != syscall.EscapeArg(exe)+" -home "+syscall.EscapeArg(home)+" service run" {
		s.Close()
		return nil, fmt.Errorf("different service registered for %s", name)
	}
	return s, nil
}

func ServiceCommand(home, action string) error {
	name := agentLabel(home)
	switch action {
	case "run":
		return svc.Run(name, serviceWorker{home})
	case "remove":
		s, e := installed(home, windows.DELETE)
		if e != nil || s == nil {
			return e
		}
		defer s.Close()
		st, e := s.Query()
		if e != nil {
			return e
		}
		if st.State != svc.Stopped {
			return errors.New("stop the daemon before removing the service")
		}
		return s.Delete()
	case "install":
		if _, e := profile.ReadKey(home); e != nil {
			return e
		}
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		if ok, e := loginEntry(name, exe, home, "status"); e != nil {
			return e
		} else if ok {
			return errors.New("disable login startup before installing the service")
		}
		if on, e := supervisedOrRunning(home); e != nil {
			return e
		} else if on {
			return errors.New("stop the daemon first")
		}
		m, e := mgr.Connect()
		if e != nil {
			return e
		}
		defer m.Disconnect()
		s, e := m.CreateService(name, exe, mgr.Config{StartType: mgr.StartAutomatic, ServiceStartName: `NT AUTHORITY\LocalService`}, "-home", home, "service", "run")
		if e != nil {
			return e
		}
		defer s.Close()
		e = s.SetRecoveryActions([]mgr.RecoveryAction{{Type: mgr.ServiceRestart, Delay: 10 * time.Second}}, 86400)
		if e == nil {
			e = s.SetRecoveryActionsOnNonCrashFailures(true)
		}
		if e != nil {
			return errors.Join(e, s.Delete())
		}
		return nil
	}
	return profile.UsageError("service")
}

func autostartOS(name, exe, home, action string) (bool, error) {
	var rights uint32
	if action != "status" {
		rights = windows.SERVICE_CHANGE_CONFIG
	}
	s, e := installed(home, rights)
	if e != nil {
		return false, e
	}
	if s == nil {
		return loginEntry(name, exe, home, action)
	}
	defer s.Close()
	c, e := s.Config()
	if e != nil {
		return false, e
	}
	if action != "status" {
		c.StartType = mgr.StartManual
		if action == "enable" {
			c.StartType = mgr.StartAutomatic
		}
		e = s.UpdateConfig(c)
	}
	return c.StartType == mgr.StartAutomatic, e
}
func managedControl(home, action string) (string, bool, error) {
	s, e := installed(home, windows.SERVICE_START|windows.SERVICE_STOP)
	if e != nil || s == nil {
		return "", false, e
	}
	defer s.Close()
	lock, e := profile.Lock(home, "service.lock")
	if e != nil {
		return "", true, e
	}
	defer lock.Close()
	marker := filepath.Join(home, "service.stopped")
	if action == "stop" {
		if e = os.Mkdir(marker, 0700); e != nil && !os.IsExist(e) {
			return "", true, e
		}
	} else if e = os.Remove(marker); e != nil && !os.IsNotExist(e) {
		return "", true, e
	}
	st, e := s.Query()
	if e != nil {
		return "", true, e
	}
	if st.State != svc.Stopped {
		if action == "start" {
			state, e := directControl(home, "status")
			return state, true, e
		}
		if st.State != svc.StopPending {
			if _, e = s.Control(svc.Stop); e != nil {
				return "", true, e
			}
		}
		until := time.Now().Add(30 * time.Second)
		for st.State != svc.Stopped {
			if time.Now().After(until) {
				return "", true, errors.New("service stop pending")
			}
			time.Sleep(100 * time.Millisecond)
			st, e = s.Query()
			if e != nil {
				return "", true, e
			}
		}
	}
	if action == "stop" {
		return "stopped", true, nil
	}
	previous, _ := os.ReadFile(filepath.Join(home, "daemon.ready"))
	if e = s.Start(); e != nil {
		return "", true, e
	}
	state, e := awaitDaemon(home, previous, nil)
	return state, true, e
}

func managerPending(home string) (bool, error) {
	s, e := installed(home, 0)
	if e != nil || s == nil {
		return false, e
	}
	defer s.Close()
	st, e := s.Query()
	if e != nil {
		return false, e
	}
	if st.State != svc.Stopped {
		return true, nil
	}
	if st.Win32ExitCode == 0 || st.Win32ExitCode == uint32(windows.ERROR_SERVICE_NEVER_STARTED) {
		return false, nil
	}
	_, e = os.Stat(filepath.Join(home, "service.stopped"))
	if os.IsNotExist(e) {
		return true, nil
	}
	return false, e
}
