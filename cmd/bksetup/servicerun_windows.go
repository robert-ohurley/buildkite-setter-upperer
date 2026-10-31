package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"

	"buildkite-setter-upperer/internal/service"
)

// serviceRun is what SCM starts. It runs buildkite-agent.exe as a child and
// turns a service stop into the Ctrl-Break the agent treats as a graceful stop.
func serviceRun() error {
	return svc.Run(service.Name, agentService{})
}

type agentService struct{}

const stopGrace = 2 * time.Minute

func (agentService) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	p := hostPaths()

	logf, err := os.OpenFile(p.Log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return true, 1
	}
	defer logf.Close()

	cmd := exec.Command(p.Bin, "start", "--config", p.Cfg)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.Env = childEnv()
	// A console of its own so it can receive Ctrl-Break; a group of its own so
	// the event goes only to it.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_CONSOLE | windows.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(logf, "bksetup: start buildkite-agent: %v\n", err)
		return true, 1
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case err := <-exited:
			// Exit non-zero so SCM's recovery actions restart us.
			fmt.Fprintf(logf, "bksetup: buildkite-agent exited unexpectedly: %v\n", err)
			return true, 1
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending, WaitHint: uint32((stopGrace + 10*time.Second).Milliseconds())}
				stopChild(cmd.Process, exited, logf)
				return false, 0
			}
		}
	}
}

func stopChild(proc *os.Process, exited <-chan error, logf io.Writer) {
	if err := ctrlBreak(proc.Pid); err != nil {
		fmt.Fprintf(logf, "bksetup: ctrl-break: %v; killing buildkite-agent\n", err)
		proc.Kill()
		<-exited
		return
	}
	select {
	case <-exited:
	case <-time.After(stopGrace):
		fmt.Fprintf(logf, "bksetup: buildkite-agent still running after %s; killing it\n", stopGrace)
		proc.Kill()
		<-exited
	}
}

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole         = kernel32.NewProc("AttachConsole")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
	procSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")
)

// ctrlBreak sends CTRL_BREAK_EVENT to pid's process group. The sender has to
// share the child's console, so attach to it and ignore the event ourselves.
func ctrlBreak(pid int) error {
	procFreeConsole.Call()
	if r, _, err := procAttachConsole.Call(uintptr(pid)); r == 0 {
		return fmt.Errorf("AttachConsole: %w", err)
	}
	defer procFreeConsole.Call()
	procSetConsoleCtrlHandler.Call(0, 1)
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
}

// childEnv replaces PATH with the machine PATH from the registry. SCM's
// environment is fixed at boot, so tools installed since (git) wouldn't be found.
func childEnv() []string {
	env := os.Environ()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, registry.QUERY_VALUE)
	if err != nil {
		return env
	}
	defer k.Close()
	raw, _, err := k.GetStringValue("Path")
	if err != nil {
		return env
	}
	path, err := registry.ExpandString(raw)
	if err != nil {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+path)
}
