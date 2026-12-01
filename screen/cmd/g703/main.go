// SPDX-License-Identifier: GPL-2.0-or-later

// Command g703 is a console tool for the Logitech G703 on its receiver,
// for the owner's measurements and for taking a sector file kept from
// before a write as the mouse defaults. It is not released with Commander.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const usageText = `Usage:
  g703 measure [--out FILE]
      Asks the mouse, on its cable or its receiver, a fixed list of
      questions and prints every raw answer, with the time it took, then
      the running Logitech processes and the date. It only reads: nothing
      is written to the mouse. With --out the same text also goes to FILE,
      which must not exist yet.

  g703 import-defaults <config-folder> <sector-file> [--sector N] [--taken YYYY-MM-DD]
      Makes a sector file kept from before a write the mouse defaults in
      Commander's configuration folder. It only reads the mouse. It refuses
      when the folder holds mouse defaults already, and a file that differs
      from what the mouse holds outside the button bindings. --sector is
      the profile sector in hex (0001); without it, the profile in use.
      --taken is the day the file was kept; without it, today.
`

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr, hidpp.Open, processNames))
}

// processNames lists the names of the running processes.
func processNames() ([]string, error) {
	ps, err := procs.List()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(ps))
	for _, p := range ps {
		names = append(names, p.Name)
	}
	return names, nil
}

// realMain runs the command line and returns the exit code: 0 on success,
// 1 on an error, 2 for a command line that is not understood.
func realMain(args []string, stdout, stderr io.Writer, open func() (*hidpp.Device, error), procNames func() ([]string, error)) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	case "measure":
		return runMeasure(args[1:], stdout, stderr, open, procNames)
	case "import-defaults":
		return runImportDefaults(args[1:], stdout, stderr, open)
	}
	fmt.Fprintf(stderr, "g703: unknown command %q\n\n%s", args[0], usageText)
	return 2
}

func runMeasure(args []string, stdout, stderr io.Writer, open func() (*hidpp.Device, error), procNames func() ([]string, error)) int {
	fs := flag.NewFlagSet("measure", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usageText)
			return 0
		}
		if err == nil {
			err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
		}
		fmt.Fprintf(stderr, "g703: measure: %v\n\n%s", err, usageText)
		return 2
	}

	w := stdout
	if *out != "" {
		f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			fmt.Fprintf(stderr, "g703: %v\n", err)
			return 1
		}
		defer f.Close()
		w = io.MultiWriter(stdout, f)
	}

	d, err := open()
	if err != nil {
		fmt.Fprintf(stderr, "g703: %v\n", err)
		return 1
	}
	names, err := procNames()
	if err != nil {
		fmt.Fprintf(stderr, "g703: the process list could not be read: %v\n", err)
		names = nil
	} else if names == nil {
		names = []string{}
	}
	err = measure(w, d, names, time.Now())
	if cerr := d.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		fmt.Fprintf(stderr, "g703: %v\n", err)
		return 1
	}
	return 0
}
