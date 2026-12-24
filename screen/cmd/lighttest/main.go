// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/lighttest"
)

var version = "dev"

func main() {
	dry := flag.Bool("dry", false, lighttest.TextDryFlag)
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *dry {
		os.Exit(lighttest.Run(context.Background(), lighttest.DrySystem(lighttest.AllDevices(), os.Stdout)))
	}
	sys, err := realSystem()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	sys.Version = version
	sys.In = lighttest.NewInput(ctx, os.Stdin, time.Now)
	sys.Out = os.Stdout
	sys.Now = time.Now
	sys.Sleep = time.Sleep
	code := lighttest.Run(ctx, sys)
	stop()
	os.Exit(code)
}
