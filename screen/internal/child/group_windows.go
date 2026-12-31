// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	createNoWindow = 0x08000000
	closeWait      = 2 * time.Second
)

type group struct {
	mu  sync.Mutex
	job windows.Handle
}

func Refused(err error) bool {
	for _, e := range []windows.Errno{
		windows.ERROR_ACCESS_DENIED,
		windows.ERROR_VIRUS_INFECTED,
		windows.ERROR_ELEVATION_REQUIRED,
		windows.ERROR_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY,
		windows.ERROR_ACCESS_DISABLED_BY_POLICY,
	} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func startGroup(cmd *exec.Cmd, o Options) (*group, error) {
	job, err := newJob(o.Alone)
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | windows.CREATE_SUSPENDED}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	if err := joinJob(job, uint32(cmd.Process.Pid), o.Image); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		windows.CloseHandle(job)
		return nil, err
	}
	return &group{job: job}, nil
}

func newJob(alone bool) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	basic := &limits.BasicLimitInformation
	basic.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if alone {
		basic.LimitFlags |= windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
		basic.ActiveProcessLimit = 1
	} else {
		basic.LimitFlags |= windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	}
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func (g *group) terminate() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job != 0 {
		windows.TerminateJobObject(g.job, 1)
	}
}

func (g *group) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job != 0 {
		endJob(g.job)
		g.job = 0
	}
}

func endJob(job windows.Handle) {
	defer windows.CloseHandle(job)
	var processes struct {
		Total, Count uint32
		IDs          [128]uintptr
	}
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(&processes)), uint32(unsafe.Sizeof(processes)), nil)
	var handles []windows.Handle
	if err == nil || err == windows.ERROR_MORE_DATA {
		for _, pid := range processes.IDs[:processes.Count] {
			h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
			if err == nil {
				handles = append(handles, h)
			}
		}
	}
	windows.TerminateJobObject(job, 1)
	end := time.Now().Add(closeWait)
	for _, h := range handles {
		windows.WaitForSingleObject(h, uint32(max(0, time.Until(end).Milliseconds())))
		windows.CloseHandle(h)
	}
}

func joinJob(job windows.Handle, pid uint32, image *os.File) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		return err
	}
	return letRun(process, pid, image)
}

func StartChecked(program string, args []string, image *os.File) (*os.Process, error) {
	cmd := exec.Command(program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := uint32(cmd.Process.Pid)
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err == nil {
		err = letRun(process, pid, image)
		windows.CloseHandle(process)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	return cmd.Process, nil
}

func letRun(process windows.Handle, pid uint32, image *os.File) error {
	if image != nil {
		if err := runs(process, image); err != nil {
			return err
		}
	}
	threads, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(threads)
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Thread32First(threads, &entry); err == nil; err = windows.Thread32Next(threads, &entry) {
		if entry.OwnerProcessID == pid {
			thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
			if err != nil {
				return err
			}
			defer windows.CloseHandle(thread)
			_, err = windows.ResumeThread(thread)
			return err
		}
	}
	return err
}

func runs(process windows.Handle, image *os.File) error {
	path := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(path))
	if err := windows.QueryFullProcessImageName(process, windows.PROCESS_NAME_NATIVE, &path[0], &size); err != nil {
		return fmt.Errorf("which file runs: %w", err)
	}
	name := `\\?\GLOBALROOT` + windows.UTF16ToString(path[:size])
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fmt.Errorf("%w: %s can't be opened: %v", ErrOtherFile, name, err)
	}
	running := os.NewFile(uintptr(h), name)
	defer running.Close()
	want, err := image.Stat()
	if err != nil {
		return err
	}
	got, err := running.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(want, got) {
		return fmt.Errorf("%w: %s", ErrOtherFile, name)
	}
	return nil
}
