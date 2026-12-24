// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package winsvc

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const testProgram = "COMMANDER_TEST_PROGRAM"

func TestProgramThatWaits(t *testing.T) {
	if os.Getenv(testProgram) == "" {
		t.Skip("only as the program of TestEndARealProgram")
	}
	fmt.Println("runs")
	io.Copy(io.Discard, os.Stdin)
}

func TestWhereRGBFusionIs(t *testing.T) {
	a, err := rgbFusion()
	if err != nil {
		t.Fatal(err)
	}
	x86, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFilesX86, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := app{
		name: "RGBFusion.exe", folder: x86 + `\GIGABYTE\RGBFusion`, starter: "RunLed.exe",
		root: registry.LOCAL_MACHINE, key: `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`, value: "SelLed",
	}
	if a != want {
		t.Errorf("%+v, want %+v", a, want)
	}
}

func startCopy(t *testing.T, file string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(file, "-test.run=^TestProgramThatWaits$")
	cmd.Env = append(os.Environ(), testProgram+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		cmd.Wait()
	})
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatalf("the program answered %q, %v", line, err)
	}
	return cmd
}

func TestEndARealProgram(t *testing.T) {
	path := fmt.Sprintf(`Software\Commander test %d`, os.Getpid())
	k, existed, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	if existed {
		k.Close()
		t.Fatalf("%s is there already", path)
	}
	t.Cleanup(func() {
		k.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Errorf("the test's key stays behind: %v", err)
		}
	})
	dir := t.TempDir()
	a := app{name: fmt.Sprintf("commander-ended-%d.exe", os.Getpid()), folder: dir, starter: "RunLed.exe",
		root: registry.CURRENT_USER, key: path, value: "SelLed"}
	set := func(name, value string) {
		t.Helper()
		if err := k.SetStringValue(name, value); err != nil {
			t.Fatal(err)
		}
	}
	state := func(want State) {
		t.Helper()
		if got, err := a.state(); err != nil || got != want {
			t.Errorf("state %+v, %v, want %+v", got, err, want)
		}
	}
	state(State{Start: StartManual})

	cmd := startCopy(t, filepath.Join(dir, a.name))
	ours := filepath.Join(dir, "RunLed.exe")
	set("Other", ours)
	set("SelLed", ours)
	state(State{Installed: true, Running: true, Start: StartAuto})

	elsewhere := a
	elsewhere.folder = filepath.Dir(dir)
	var se *SwitchError
	if err := endProgram(elsewhere, realClock); !errors.As(err, &se) || se.Step != StepCheck || se.Errno != 0 {
		t.Errorf("a program of that name in another folder: %v", err)
	}
	set("SelLed", `C:\Windows\notepad.exe`)
	state(State{Installed: true, Running: true, Start: StartOther})
	if err := endProgram(a, realClock); !errors.As(err, &se) || se.Step != StepReadStartup || se.Errno != 0 {
		t.Errorf("a startup entry for something else: %v", err)
	}
	if err := k.SetDWordValue("SelLed", 1); err != nil {
		t.Fatal(err)
	}
	if st, err := a.readStartup(); err != nil || st != StartOther {
		t.Errorf("a startup entry that is no text: %v, %v", st, err)
	}
	set("SelLed", ours)
	state(State{Installed: true, Running: true, Start: StartAuto})

	if err := endProgram(a, realClock); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Errorf("the program ended with %v", err)
	}
	state(State{Installed: true, Start: StartManual})
	if v, _, err := k.GetStringValue("Other"); err != nil || v != ours {
		t.Errorf("another value of the key: %q, %v", v, err)
	}
	if err := endProgram(a, realClock); err != nil {
		t.Errorf("with nothing left to do: %v", err)
	}
	set("SelLed", ours)
	state(State{Installed: true, Start: StartAuto})
	if err := endProgram(a, realClock); err != nil {
		t.Errorf("with only the startup entry left: %v", err)
	}
	state(State{Installed: true, Start: StartManual})
	a.key += `\missing`
	if st, err := a.readStartup(); err != nil || st != StartManual {
		t.Errorf("a missing key: %v, %v", st, err)
	}
}

func TestAStartupKeyThatIsReplacedStays(t *testing.T) {
	path := fmt.Sprintf(`Software\Commander test key %d`, os.Getpid())
	a := app{folder: t.TempDir(), starter: "RunLed.exe", root: registry.CURRENT_USER, key: path, value: "SelLed"}
	create := func(command string) {
		t.Helper()
		k, existed, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		if existed {
			t.Fatalf("%s is there already", path)
		}
		if err := k.SetStringValue("SelLed", command); err != nil {
			t.Fatal(err)
		}
	}
	create(filepath.Join(a.folder, a.starter))
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Errorf("the test's key stays behind: %v", err)
		}
	})
	entry, err := a.openStartup()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.close()
	if st, err := entry.read(); err != nil || st != StartAuto {
		t.Fatalf("%v, %v", st, err)
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
		t.Fatal(err)
	}
	create(`C:\Windows\notepad.exe`)
	entry.remove()
	if st, err := a.readStartup(); err != nil || st != StartOther {
		t.Errorf("the new entry: %v, %v", st, err)
	}
}

func TestAFolderThatOnlyLooksTheSame(t *testing.T) {
	dir := t.TempDir()
	name := fmt.Sprintf("commander-folder-%d.exe", os.Getpid())
	ours, other := filepath.Join(dir, "Files"), filepath.Join(dir, "File\u017f")
	for _, d := range []string{ours, other} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := app{name: name, folder: ours, starter: "RunLed.exe", root: registry.CURRENT_USER,
		key: fmt.Sprintf(`Software\Commander test missing %d`, os.Getpid()), value: "SelLed"}
	cmd := startCopy(t, filepath.Join(other, name))
	var se *SwitchError
	if err := endProgram(a, realClock); !errors.As(err, &se) || se.Step != StepCheck || se.Errno != 0 {
		t.Errorf("a program in %s: %v", other, err)
	}
	a.folder = filepath.Join(strings.ToUpper(dir), "FILE\u017f")
	if err := endProgram(a, realClock); err != nil {
		t.Errorf("the same folder in capitals: %v", err)
	}
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Errorf("the program ended with %v", err)
	}
}
