// SPDX-License-Identifier: GPL-2.0-or-later

// Package winsvc reads and switches the few Windows services Commander
// knows, and one program without a service, RGB Fusion, which it can only
// switch off. Its table is the allow-list: a name that is not in it is refused
// before anything is asked of Windows, so no other service or program can ever
// be read or switched through this package.
//
// Reading a service's state needs no administrator rights. Switching one
// does: Commander starts itself elevated for that one change (see
// cmd/commander), and only when the user chose the button. Nothing here
// switches a service on its own.
package winsvc

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/procs"
)

// Service is one service, or one program, Commander knows.
type Service struct {
	Name    string // the service's name in Windows, or the program's file name
	Display string // its display name, as texts name it
	Device  string // the id of the device whose page shows it
	Help    string // the anchor of its section in docs/vendor-services.md, without "#"
	Program bool
}

// HelpPage is the page for users about the services of the table, as
// GitHub shows docs/vendor-services.md of the main branch.
const HelpPage = "https://github.com/Bananenbaas/commander/blob/main/docs/vendor-services.md"

// HelpURL is the address of the service's section on HelpPage.
func (s Service) HelpURL() string {
	return HelpPage + "#" + s.Help
}

// known is the table, one service per device at most.
//
// logi_lamparray_service comes with G HUB, starts with Windows and runs on
// while G HUB is closed; while it runs it can leave the lamps of the G703
// off (measured on 2026-12-04, see docs/design/g703-lighting.md).
//
// BaseCampService comes with Mountain Base Camp (its program is
// BaseCamp.Service.exe) and also talks to the DisplayPad, so buttons and
// pictures can fail while it runs (see docs/design/displaypad.md).
var known = []Service{
	{Name: "logi_lamparray_service", Display: "Logitech LampArray Service", Device: "g703", Help: "logitech-lamparray-service"},
	{Name: "BaseCampService", Display: "BaseCampService", Device: "displaypad", Help: "base-camp-service"},
	{Name: procs.RGBFusionApp, Display: procs.RGBFusionApp, Device: "motherboard", Help: "gigabyte-rgb-fusion", Program: true},
}

// Known returns the table.
func Known() []Service {
	return slices.Clone(known)
}

// Lookup finds a service of the table by its exact name.
func Lookup(name string) (Service, bool) {
	for _, s := range known {
		if s.Name == name {
			return s, true
		}
	}
	return Service{}, false
}

// ForDevice finds the service of the table that belongs to a device.
func ForDevice(device string) (Service, bool) {
	for _, s := range known {
		if s.Device == device {
			return s, true
		}
	}
	return Service{}, false
}

// Start is how Windows starts a service.
type Start int

const (
	StartOther    Start = iota // not known, or a driver's start mode
	StartAuto                  // with Windows
	StartManual                // only when asked
	StartDisabled              // never
)

// State is a service as Windows reports it.
type State struct {
	Installed bool // false: Windows has no service of that name
	Running   bool // anything but stopped
	// Pending: the service is starting, stopping, pausing or continuing
	// (Windows' START_PENDING, STOP_PENDING, PAUSE_PENDING and
	// CONTINUE_PENDING). It is not ready for a stop or a start then, and
	// Commander sends it neither. Running is true as well.
	Pending bool
	Start   Start
}

// SwitchedOff reports whether the service is as Commander's Off leaves it:
// installed, not running, and started only when asked.
func (s State) SwitchedOff() bool {
	return s.Installed && !s.Running && s.Start == StartManual
}

var (
	// ErrUnknown is a name that is not in the table.
	ErrUnknown = errors.New("winsvc: not a service Commander knows")
	// ErrUnsupported is a switch on a system without Windows services.
	ErrUnsupported = errors.New("winsvc: this system has no Windows services")
	ErrOnlyOff     = errors.New("winsvc: a program can only be switched off")
	// ErrRefused is a switch the user did not allow at Windows' permission
	// prompt: nothing was started and nothing was changed. The run with
	// administrator rights (cmd/commander) returns it.
	ErrRefused = errors.New("the permission prompt was refused")
	// ErrRunNotEnded is a run with administrator rights that Commander
	// stopped waiting for while it may still be switching the service
	// (cmd/commander returns it). What it did, and when it ends, is not
	// known; it ends within LongestSwitch of its start.
	ErrRunNotEnded = errors.New("the run with administrator rights did not end in time")
)

// LongestSwitch is the longest time Off or On can take in the run with
// administrator rights. Off waits at most stopWait for the stop, On at most
// startWait for the start, and each control sent to a service (a stop, a
// start, the start Off sends back when it cannot set the start type) is
// assumed to return within the 30 s that Windows gives a service to answer
// one: at most 30 + 20 + 30 s for Off, 30 + 20 s for On. 90 s leaves a
// margin over the longer; the 30 s per control is Windows' default, not a
// measurement of the services in the table.
const LongestSwitch = 90 * time.Second

// Step is the part of a switch that failed.
type Step uint8

// The steps of a switch, in the order Off and On take them. The numbers
// travel in the exit code of the run with administrator rights
// (cmd/commander), so a step keeps its number once it has one.
const (
	StepNone      Step = iota // not known
	StepOpen                  // opening the service control manager or the service
	StepStatus                // reading the service's status or configuration
	StepStop                  // asking the service to stop
	StepStopWait              // waiting for the service to report that it stopped
	StepSetStart              // changing the service's start
	StepStart                 // asking Windows to start the service
	StepStartWait             // waiting for the service to report that it runs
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

// Known reports whether s is one of the steps above.
func (s Step) Known() bool {
	return s > StepNone && s < stepEnd
}

func (s Step) String() string {
	if s.Known() {
		return stepNames[s]
	}
	return fmt.Sprintf("step %d", uint8(s))
}

// Windows' error numbers that a switch tells apart.
const (
	errServiceRequestTimeout  = 1053 // ERROR_SERVICE_REQUEST_TIMEOUT
	errServiceAlreadyRunning  = 1056 // ERROR_SERVICE_ALREADY_RUNNING
	errServiceCannotAcceptCtl = 1061 // ERROR_SERVICE_CANNOT_ACCEPT_CTRL
	errServiceNotActive       = 1062 // ERROR_SERVICE_NOT_ACTIVE
)

// errnoNames are the symbolic names of the Windows errors a switch can
// meet, so the log names an error the same in every language of Windows.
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

// ErrnoText names a Windows error number for the log: "Windows error 1061
// (ERROR_SERVICE_CANNOT_ACCEPT_CTRL)", or without the name for a number
// that is not in errnoNames.
func ErrnoText(n uint32) string {
	if name, ok := errnoNames[n]; ok {
		return fmt.Sprintf("Windows error %d (%s)", n, name)
	}
	return fmt.Sprintf("Windows error %d", n)
}

// SwitchError is a switch that failed, with the step it failed in and what
// Windows said. The run with administrator rights carries it to Commander
// in its exit code (cmd/commander), which keeps Step, Errno, Timeout and
// Pending, not Err.
type SwitchError struct {
	Step    Step
	Errno   uint32 // Windows' error number; 0 when Windows gave none
	Timeout bool   // the service did not report the state asked for within the wait
	Pending bool   // the service was starting or stopping, so nothing was sent to it
	Err     error  // the error itself, when there is one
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
	return e.Step.String() + ": " + why
}

func (e *SwitchError) Unwrap() error { return e.Err }

// NotResponding reports whether the service does not respond: it did not
// accept the control (ERROR_SERVICE_CANNOT_ACCEPT_CTRL, seen on 2026-12-09
// from Base Camp's service after its stop had crashed), did not answer the
// start in time (ERROR_SERVICE_REQUEST_TIMEOUT), or did not reach the
// state asked for within the wait.
func (e *SwitchError) NotResponding() bool {
	return e.Timeout || e.Errno == errServiceCannotAcceptCtl || e.Errno == errServiceRequestTimeout
}

func (e *SwitchError) WindowOpen() bool {
	return e.Step == StepWindow && e.Errno == 0 && e.Err == nil
}

// Backend is what reads and switches a service: Windows itself (System),
// or a fake in tests.
type Backend interface {
	// State reads the service. A service Windows does not have is a State
	// that is not Installed, and no error.
	State(name string) (State, error)
	// Off stops the service and sets its start to manual. It returns once
	// the service reports that it stopped. An error of the switch itself
	// is a *SwitchError.
	Off(name string) error
	// On sets the service's start to automatic and starts it. It returns
	// once the service reports that it runs. An error of the switch itself
	// is a *SwitchError.
	On(name string) error
}

// Control reads and switches the services of the table through a Backend.
// The zero value uses Windows.
type Control struct {
	Backend Backend // nil: System()
}

func (c Control) backend() Backend {
	if c.Backend != nil {
		return c.Backend
	}
	return System()
}

// check refuses a name that is not in the table.
func check(name string) error {
	if _, ok := Lookup(name); !ok {
		return fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	return nil
}

// State reads a service of the table. It needs no administrator rights.
func (c Control) State(name string) (State, error) {
	if err := check(name); err != nil {
		return State{}, err
	}
	return c.backend().State(name)
}

// Off stops a service of the table and sets its start to manual, or ends a
// program of the table and removes its startup entry, so it no longer starts
// with Windows. It needs administrator rights.
func (c Control) Off(name string) error {
	if err := check(name); err != nil {
		return err
	}
	return c.backend().Off(name)
}

// On sets the start of a service of the table to automatic and starts it,
// and returns once it runs. It needs administrator rights.
func (c Control) On(name string) error {
	if err := check(name); err != nil {
		return err
	}
	if s, _ := Lookup(name); s.Program {
		return fmt.Errorf("%w: %q", ErrOnlyOff, name)
	}
	return c.backend().On(name)
}
