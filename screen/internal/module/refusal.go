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

type Holder struct {
	Program string
	Stays   bool
}

type Help struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

var WindowsLighting = Holder{Program: "Windows Dynamic Lighting"}

func HeldLines(n DeviceName, h Holder) []string {
	wayOut := "Close " + h.Program
	if h == WindowsLighting {
		wayOut = "Turn off Dynamic Lighting in Windows Settings"
	}
	return []string{h.Program + " is controlling " + n.InSentence() + ".", wayOut + " to use " + n.InSentence() + " in Commander."}
}

func HeldHelp(h Holder) *Help {
	switch {
	case h == WindowsLighting:
		return &Help{"About Dynamic Lighting", `In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices".`}
	case h.Stays:
		return &Help{"About " + h.Program, h.Program + " keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}
	}
	return nil
}

func NotResponding(n DeviceName) string { return n.AtStart() + " isn't responding." }

func UnplugAdvice(n DeviceName) string {
	return "Unplug " + n.InSentence() + " and plug it back in."
}
