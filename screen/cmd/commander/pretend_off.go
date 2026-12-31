// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !pretend

package main

const isTestVersion = false

func pretendProgram(string, bool) (pretending, bool) { return pretending{}, false }
