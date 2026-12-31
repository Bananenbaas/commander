// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"cmp"
	"os"
	"os/exec"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const attributeJobList = 0x0002000D

func create(cmd *exec.Cmd, job windows.Handle) (made windows.ProcessInformation, err error) {
	if cmd.Err != nil {
		return made, cmd.Err
	}
	path, err := exec.LookPath(cmd.Path)
	if err != nil {
		return made, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return made, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return made, err
	}
	var dir *uint16
	if cmd.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(cmd.Dir); err != nil {
			return made, err
		}
	}
	env, err := envBlock(cmd.Environ())
	if err != nil {
		return made, err
	}
	pipes, err := inheritable(cmd.Stdin, cmd.Stdout, cmd.Stderr)
	defer func() {
		for _, h := range pipes {
			windows.CloseHandle(h)
		}
	}()
	if err != nil {
		return made, err
	}
	with, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return made, err
	}
	defer with.Delete()
	if err := with.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&pipes[0]), uintptr(len(pipes))*unsafe.Sizeof(pipes[0])); err != nil {
		return made, err
	}
	if err := with.Update(attributeJobList, unsafe.Pointer(&job), unsafe.Sizeof(job)); err != nil {
		return made, err
	}
	var start windows.StartupInfoEx
	start.Cb = uint32(unsafe.Sizeof(start))
	start.Flags = windows.STARTF_USESTDHANDLES | windows.STARTF_USESHOWWINDOW
	start.ShowWindow = windows.SW_HIDE
	start.StdInput, start.StdOutput, start.StdErr = pipes[0], pipes[1], pipes[2]
	start.ProcThreadAttributeList = with.List()
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED | windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT)
	if err := windows.CreateProcess(name, line, nil, nil, true, flags, &env[0], dir, &start.StartupInfo, &made); err != nil {
		return made, &os.PathError{Op: "CreateProcess", Path: path, Err: err}
	}
	return made, nil
}

func inheritable(files ...any) (out []windows.Handle, err error) {
	self := windows.CurrentProcess()
	for _, f := range files {
		var h windows.Handle
		if err := windows.DuplicateHandle(self, windows.Handle(f.(*os.File).Fd()), self, &h, 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return out, os.NewSyscallError("DuplicateHandle", err)
		}
		out = append(out, h)
	}
	return out, nil
}

func envBlock(env []string) (block []uint16, err error) {
	name := func(one string) string {
		name, _, _ := strings.Cut(one, "=")
		return strings.ToUpper(name)
	}
	slices.SortStableFunc(env, func(a, b string) int { return cmp.Compare(name(a), name(b)) })
	for _, one := range env {
		text, err := windows.UTF16FromString(one)
		if err != nil {
			return nil, err
		}
		block = append(block, text...)
	}
	return append(block, 0), nil
}
