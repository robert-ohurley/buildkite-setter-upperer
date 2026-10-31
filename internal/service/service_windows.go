package service

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// withService opens the service and calls f with it.
func withService(f func(*mgr.Service) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(Name)
	if err != nil {
		return err
	}
	defer s.Close()
	return f(s)
}

func Exists() bool {
	return withService(func(*mgr.Service) error { return nil }) == nil
}

func Running() bool {
	return withService(func(s *mgr.Service) error {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State != svc.Running {
			return errors.New("not running")
		}
		return nil
	}) == nil
}

// Create registers exe as an auto-start service running as account, restarted
// by SCM 5s after any failure, including a non-zero exit.
func Create(exe, account, password string, args ...string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.CreateService(Name, exe, mgr.Config{
		DisplayName:      "Buildkite Agent",
		Description:      "Runs buildkite-agent. Managed by bksetup.",
		StartType:        mgr.StartAutomatic,
		ServiceStartName: account,
		Password:         password,
	}, args...)
	if err != nil {
		return err
	}
	defer s.Close()
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, 24*60*60); err != nil {
		return err
	}
	return s.SetRecoveryActionsOnNonCrashFailures(true)
}

func Start() error {
	return withService(func(s *mgr.Service) error { return s.Start() })
}

// Stop asks the service to stop and waits up to timeout for it to finish.
func Stop(timeout time.Duration) error {
	return withService(func(s *mgr.Service) error {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == svc.Stopped {
			return nil
		}
		if st.State != svc.StopPending {
			if _, err := s.Control(svc.Stop); err != nil {
				return err
			}
		}
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if st, err = s.Query(); err != nil {
				return err
			}
			if st.State == svc.Stopped {
				return nil
			}
			time.Sleep(time.Second)
		}
		return fmt.Errorf("%s did not stop within %s", Name, timeout)
	})
}

func Delete() error {
	return withService(func(s *mgr.Service) error { return s.Delete() })
}

var (
	advapi32                  = windows.NewLazySystemDLL("advapi32.dll")
	procLsaOpenPolicy         = advapi32.NewProc("LsaOpenPolicy")
	procLsaAddAccountRights   = advapi32.NewProc("LsaAddAccountRights")
	procLsaClose              = advapi32.NewProc("LsaClose")
	procLsaNtStatusToWinError = advapi32.NewProc("LsaNtStatusToWinError")
)

type lsaUnicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        *uint16
}

type lsaObjectAttributes struct {
	Length                   uint32
	RootDirectory            uintptr
	ObjectName               uintptr
	Attributes               uint32
	SecurityDescriptor       uintptr
	SecurityQualityOfService uintptr
}

// GrantServiceLogon gives account SeServiceLogonRight. CreateService doesn't,
// and without it the service fails to start with error 1069.
func GrantServiceLogon(account string) error {
	sid, _, _, err := windows.LookupSID("", account)
	if err != nil {
		return err
	}
	const policyCreateAccount, policyLookupNames = 0x10, 0x800
	attrs := lsaObjectAttributes{}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var policy uintptr
	st, _, _ := procLsaOpenPolicy.Call(0, uintptr(unsafe.Pointer(&attrs)),
		policyCreateAccount|policyLookupNames, uintptr(unsafe.Pointer(&policy)))
	if st != 0 {
		return lsaError("LsaOpenPolicy", st)
	}
	defer procLsaClose.Call(policy)

	name, err := windows.UTF16FromString("SeServiceLogonRight")
	if err != nil {
		return err
	}
	right := lsaUnicodeString{
		Length:        uint16((len(name) - 1) * 2),
		MaximumLength: uint16(len(name) * 2),
		Buffer:        &name[0],
	}
	st, _, _ = procLsaAddAccountRights.Call(policy, uintptr(unsafe.Pointer(sid)), uintptr(unsafe.Pointer(&right)), 1)
	if st != 0 {
		return lsaError("LsaAddAccountRights", st)
	}
	return nil
}

func lsaError(op string, status uintptr) error {
	code, _, _ := procLsaNtStatusToWinError.Call(status)
	return fmt.Errorf("%s: %w", op, syscall.Errno(code))
}
