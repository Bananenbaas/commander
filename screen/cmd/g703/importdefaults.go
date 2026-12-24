// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// runImportDefaults makes a sector file the mouse defaults of a
// configuration folder. It only reads the mouse.
func runImportDefaults(args []string, stdout, stderr io.Writer, open func() (*hidpp.Device, error)) int {
	fs := flag.NewFlagSet("import-defaults", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sectorFlag := fs.String("sector", "0", "")
	takenFlag := fs.String("taken", "", "")
	usage := func(err error) int {
		fmt.Fprintf(stderr, "g703: import-defaults: %v\n\n%s", err, usageText)
		return 2
	}

	// The flags may come after the two arguments.
	var pos []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(stdout, usageText)
				return 0
			}
			return usage(err)
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if len(pos) != 2 {
		return usage(fmt.Errorf("want a configuration folder and a sector file, got %d arguments", len(pos)))
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(*sectorFlag, "0x"), 16, 16)
	if err != nil {
		return usage(fmt.Errorf("--sector %q is not a sector number in hex", *sectorFlag))
	}
	taken := time.Now()
	if *takenFlag != "" {
		taken, err = time.ParseInLocation("2006-01-02", *takenFlag, time.Local)
		if err != nil {
			return usage(fmt.Errorf("--taken %q is not a date as YYYY-MM-DD", *takenFlag))
		}
	}

	config, file := pos[0], pos[1]
	if st, err := os.Stat(config); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "g703: %s is not a folder\n", config)
		return 1
	}
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(stderr, "g703: %v\n", err)
		return 1
	}
	logf := func(format string, args ...any) { fmt.Fprintf(stderr, format+"\n", args...) }
	if err := supervisor.Convert(config, logf); err != nil {
		fmt.Fprintf(stderr, "g703: %v\n", err)
		return 1
	}
	o := &mouse.Owner{Dir: config, Open: open, Running: procs.Running}
	sector, err := o.ImportDefaults(data, uint16(n), taken)
	if err != nil {
		fmt.Fprintf(stderr, "g703: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Default settings saved from %s for sector %04x.\n", file, sector)
	return 0
}
