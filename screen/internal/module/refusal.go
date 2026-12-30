// SPDX-License-Identifier: GPL-2.0-or-later

package module

import "github.com/Bananenbaas/commander/screen/internal/device"

func RefusalLines(n DeviceName, r device.Refusal) []string {
	switch r.Kind {
	case device.Firmware:
		version := ""
		if r.Version != "" {
			version = " (version " + r.Version + ")"
		}
		return []string{
			n.AtStart() + " is connected, but Commander doesn't support its firmware" + version + " yet.",
			"Check for a Commander update.",
			"If there's no update, select Help to report the problem.",
		}
	case device.Incomplete:
		return []string{NotResponding(n), UnplugAdvice(n)}
	}
	return nil
}

func RefusalReason(n DeviceName, r device.Refusal) string {
	switch r.Kind {
	case device.Firmware:
		return "Commander doesn't support " + n.Possessive() + " firmware yet."
	case device.Incomplete:
		return NotResponding(n)
	}
	return ""
}

func HeldLines(n DeviceName, program string, canClose bool) []string {
	lines := []string{program + " is controlling " + n.InSentence() + "."}
	if canClose {
		lines = append(lines, "Close "+program+" to use "+n.InSentence()+" in Commander.")
	}
	return lines
}

func NotResponding(n DeviceName) string { return n.AtStart() + " isn't responding." }

func UnplugAdvice(n DeviceName) string {
	return "Unplug " + n.InSentence() + " and plug it back in."
}
