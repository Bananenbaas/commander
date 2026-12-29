// SPDX-License-Identifier: GPL-2.0-or-later

package winsvc

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type Service struct {
	Name    string
	Display string
	Device  string
	Help    string
	Program bool
}

const HelpPage = "https://github.com/Bananenbaas/commander/blob/main/docs/vendor-services.md"

func (s Service) HelpURL() string {
	return HelpPage + "#" + s.Help
}

var known = []Service{
	{Name: "logi_lamparray_service", Display: "Logitech LampArray Service", Device: "g703", Help: "logitech-lamparray-service"},
	{Name: "BaseCampService", Display: "BaseCampService", Device: "displaypad", Help: "base-camp-service"},
	{Name: procs.RGBFusionApp, Display: procs.RGBFusionApp, Device: "motherboard", Help: "gigabyte-rgb-fusion", Program: true},
}

func Known() []Service {
	return slices.Clone(known)
}

func Lookup(name string) (Service, bool) {
	for _, s := range known {
		if s.Name == name {
			return s, true
		}
	}
	return Service{}, false
}

func ForDevice(device string) (Service, bool) {
	for _, s := range known {
		if s.Device == device || device == "everest" && s.Device == "displaypad" {
			s.Device = device
			return s, true
		}
	}
	return Service{}, false
}

type Start int

const (
	StartOther Start = iota
	StartAuto
	StartManual
	StartDisabled
	StartDelayed
)

func (s Start) CanRestore() bool {
	return s == StartAuto || s == StartManual || s == StartDelayed
}

type State struct {
	Installed bool
	Running   bool
	Pending   bool
	Start     Start
}

func (s State) SwitchedOff() bool {
	return s.Installed && !s.Running && s.Start == StartManual
}

var (
	ErrUnknown     = errors.New("winsvc: not a service Commander knows")
	ErrUnsupported = errors.New("winsvc: this system has no Windows services")
	ErrOnlyOff     = errors.New("winsvc: a program can only be switched off")
	ErrRefused     = errors.New("the permission prompt was refused")
	ErrRunNotEnded = errors.New("the run with administrator rights did not end in time")
)

const LongestSwitch = 90 * time.Second

type Step uint8

const (
	StepNone Step = iota
	StepOpen
	StepStatus
	StepStop
	StepStopWait
	StepSetStart
	StepStart
	StepStartWait
	StepFind
	StepCheck
	StepWindow
	StepReadStartup
	StepRemoveStartup
	StepEnd
	StepEndWait
	stepEnd
)

var stepNames = [stepEnd]string{"", "open", "status", "stop", "wait for stop", "set start", "start", "wait for start",
	"find program", "check program", "look for window", "read startup entry", "remove startup entry", "end program", "wait for program to end"}

var stepReasons = map[Step]string{
	StepCheck:       "it isn't the program Commander knows, so nothing was changed",
	StepWindow:      "its window is open, so it was left running",
	StepReadStartup: "it starts something else, so it was left as it is",
}

func (s Step) Known() bool {
	return s > StepNone && s < stepEnd
}

func (s Step) String() string {
	if s.Known() {
		return stepNames[s]
	}
	return fmt.Sprintf("step %d", uint8(s))
}

const (
	errServiceRequestTimeout  = 1053
	errServiceAlreadyRunning  = 1056
	errServiceCannotAcceptCtl = 1061
	errServiceNotActive       = 1062
)

var errnoNames = map[uint32]string{
	5:    "ERROR_ACCESS_DENIED",
	6:    "ERROR_INVALID_HANDLE",
	87:   "ERROR_INVALID_PARAMETER",
	1051: "ERROR_DEPENDENT_SERVICES_RUNNING",
	1052: "ERROR_INVALID_SERVICE_CONTROL",
	1053: "ERROR_SERVICE_REQUEST_TIMEOUT",
	1054: "ERROR_SERVICE_NO_THREAD",
	1055: "ERROR_SERVICE_DATABASE_LOCKED",
	1056: "ERROR_SERVICE_ALREADY_RUNNING",
	1057: "ERROR_INVALID_SERVICE_ACCOUNT",
	1058: "ERROR_SERVICE_DISABLED",
	1060: "ERROR_SERVICE_DOES_NOT_EXIST",
	1061: "ERROR_SERVICE_CANNOT_ACCEPT_CTRL",
	1062: "ERROR_SERVICE_NOT_ACTIVE",
	1064: "ERROR_EXCEPTION_IN_SERVICE",
	1066: "ERROR_SERVICE_SPECIFIC_ERROR",
	1068: "ERROR_SERVICE_DEPENDENCY_FAIL",
	1069: "ERROR_SERVICE_LOGON_FAILED",
	1072: "ERROR_SERVICE_MARKED_FOR_DELETE",
	1115: "ERROR_SHUTDOWN_IN_PROGRESS",
	1223: "ERROR_CANCELLED",
}

func ErrnoText(n uint32) string {
	if name, ok := errnoNames[n]; ok {
		return fmt.Sprintf("Windows error %d (%s)", n, name)
	}
	return fmt.Sprintf("Windows error %d", n)
}

type SwitchError struct {
	Step    Step
	Errno   uint32
	Timeout bool
	Pending bool
	Err     error
	Manual  bool
	Also    *SwitchError
}

func (e *SwitchError) Error() string {
	var why string
	switch {
	case e.Pending:
		why = "the service was starting or stopping, so nothing was sent to it"
	case e.Timeout && e.Step == StepEndWait:
		why = "it did not end in time"
	case e.Timeout:
		why = "the service did not report it in time"
	case e.Errno != 0:
		why = ErrnoText(e.Errno)
	case e.Err != nil:
		why = e.Err.Error()
	case stepReasons[e.Step] != "":
		why = stepReasons[e.Step]
	default:
		why = "failed"
	}
	line := e.Step.String() + ": " + why
	if e.Manual {
		return line + ", startup set to Manual"
	}
	if e.Also != nil {
		return line + ", " + e.Also.Error()
	}
	return line
}

func (e *SwitchError) Unwrap() error { return e.Err }

func (e *SwitchError) NotResponding() bool {
	return e.Timeout || e.Errno == errServiceCannotAcceptCtl || e.Errno == errServiceRequestTimeout
}

func (e *SwitchError) WindowOpen() bool {
	return e.Step == StepWindow && e.Errno == 0 && e.Err == nil
}

type Backend interface {
	State(name string) (State, error)
	Off(name string) error
	On(name string, mode Start) error
}

type Control struct {
	Backend Backend
}

func (c Control) backend() Backend {
	if c.Backend != nil {
		return c.Backend
	}
	return System()
}

func check(name string) error {
	if _, ok := Lookup(name); !ok {
		return fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	return nil
}

func (c Control) State(name string) (State, error) {
	if err := check(name); err != nil {
		return State{}, err
	}
	return c.backend().State(name)
}

func (c Control) Off(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return c.backend().Off(name)
}

func (c Control) On(name string, mode Start) error {
	if err := check(name); err != nil {
		return err
	}
	if s, _ := Lookup(name); s.Program {
		return fmt.Errorf("%w: %q", ErrOnlyOff, name)
	}
	if !mode.CanRestore() {
		return errors.New("invalid service startup type")
	}
	return c.backend().On(name, mode)
}
