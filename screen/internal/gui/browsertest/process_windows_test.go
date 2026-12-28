// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func browserPath() (string, error) {
	for _, base := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if dir := os.Getenv(base); dir != "" {
			exe := filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe")
			if fi, err := os.Stat(exe); err == nil && fi.Mode().IsRegular() {
				return exe, nil
			}
		}
	}
	return "", errors.New("Microsoft Edge is not installed")
}

type process struct {
	cmd     *exec.Cmd
	job     windows.Handle
	listing sync.Mutex
	list    []uintptr
}

var jobLimits = windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
	BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
}

func startProcess(exe string, args []string, in, out, log *os.File) (*process, error) {
	job, err := killedWithUs()
	if err != nil {
		return nil, err
	}
	handles := []syscall.Handle{syscall.Handle(in.Fd()), syscall.Handle(out.Fd())}
	for _, h := range handles {
		if err := windows.SetHandleInformation(windows.Handle(h), windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			windows.CloseHandle(job)
			return nil, fmt.Errorf("handing the pipes to the browser: %w", err)
		}
	}
	args = append(args, fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", handles[0], handles[1]))
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED, AdditionalInheritedHandles: handles}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	p := &process{cmd: cmd, job: job}
	if err := p.release(); err != nil {
		cmd.Process.Kill()
		p.stop()
		return nil, err
	}
	return p, nil
}

func killedWithUs() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("making the browser's job: %w", err)
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&jobLimits)), uint32(unsafe.Sizeof(jobLimits))); err != nil {
		windows.CloseHandle(job)
		return 0, fmt.Errorf("setting the browser's job: %w", err)
	}
	return job, nil
}

func (p *process) release() error {
	pid := uint32(p.cmd.Process.Pid)
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return fmt.Errorf("opening the browser: %w", err)
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(p.job, h); err != nil {
		return fmt.Errorf("putting the browser in its job: %w", err)
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err = windows.Thread32First(snap, &entry); err == nil; err = windows.Thread32Next(snap, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(thread)
		_, err = windows.ResumeThread(thread)
		return err
	}
	return fmt.Errorf("finding the browser's thread: %w", err)
}

func (p *process) stop() {
	windows.TerminateJobObject(p.job, 1)
	p.cmd.Wait()
	windows.CloseHandle(p.job)
}

func (p *process) members() ([]int, error) {
	p.listing.Lock()
	defer p.listing.Unlock()
	if p.list == nil {
		p.list = make([]uintptr, 256)
	}
	for {
		size := uint32(len(p.list)) * uint32(unsafe.Sizeof(p.list[0]))
		err := windows.QueryInformationJobObject(p.job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&p.list[0])), size, nil)
		if errors.Is(err, windows.ERROR_MORE_DATA) && len(p.list) < 1<<16 {
			p.list = make([]uintptr, 2*len(p.list))
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("listing the browser's processes: %w", err)
		}
		break
	}
	listed := *(*uint32)(unsafe.Add(unsafe.Pointer(&p.list[0]), 4))
	first := 8 / int(unsafe.Sizeof(p.list[0]))
	var out []int
	for _, pid := range p.list[first : first+int(listed)] {
		out = append(out, int(pid))
	}
	return out, nil
}

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	state, err := windows.WaitForSingleObject(h, 0)
	return err == nil && state == uint32(windows.WAIT_TIMEOUT)
}
