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

	"github.com/Bananenbaas/commander/screen/internal/devicetest"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

var version = "dev"

func main() {
	dry := flag.Bool("dry", false, devicetest.TextDryFlag)
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *dry {
		os.Exit(devicetest.Run(context.Background(), devicetest.DrySystem(devicetest.AllDevices(), os.Stdout)))
	}
	sys, err := realSystem()
	if err != nil {
		fmt.Fprintln(os.Stderr, testtool.Plain(err))
		os.Exit(1)
	}
	closed, stopClosed := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	ctx, stop := signal.NotifyContext(closed, os.Interrupt)
	sys.Version = version
	sys.In = devicetest.NewInput(ctx, os.Stdin, time.Now)
	sys.Out = os.Stdout
	sys.Now = time.Now
	sys.Sleep = time.Sleep
	sys.Hold = hold(closed)
	code := devicetest.Run(ctx, sys)
	stop()
	stopClosed()
	os.Exit(code)
}

func hold(closed context.Context) func(time.Duration) {
	return func(d time.Duration) {
		again := make(chan os.Signal, 1)
		signal.Notify(again, os.Interrupt)
		defer signal.Stop(again)
		select {
		case <-closed.Done():
		case <-again:
		case <-time.After(d):
		}
	}
}
