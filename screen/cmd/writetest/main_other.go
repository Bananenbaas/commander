// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "The Commander write test runs on Windows only.")
	os.Exit(1)
}
