// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW: a console program gets no console
// window.
const createNoWindow = 0x08000000

// hide starts the program without a window.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
