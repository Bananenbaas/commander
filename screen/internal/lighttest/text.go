// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

const (
	reportPrefix = "lighttest"

	textTitle = "Commander lighting test"
	textIntro = "This test changes the colors of your devices, one part at a time, and asks what you see.\n" +
		"It never sends a command that saves colors on a device, or one for a fan or a pump.\n" +
		"Nothing is sent until you choose a device. To stop, type stop and press Enter, at any time. You still get a report."
	textDry = "Dry run: nothing is opened and nothing is sent. These are all the steps, and every packet they send."

	TextWindowsOnly = "The Commander lighting test runs on Windows only. Use -dry to see its steps."
	TextDryFlag     = "show every step and packet without opening a device"

	textDevices   = "Connected devices:"
	textRow       = "%d. %s: %s"
	textColors    = "colors"
	textReadOnly  = "read only"
	textWhich     = "Which devices do you want to test? Type their numbers with spaces between them (for example 1 3), or all, and press Enter."
	textRange     = "Type numbers from 1 to %d with spaces between them, or all."
	textNoList    = "The connected devices couldn't be listed, so the test ends here."
	textNoDevices = "No devices found. Connect the device and start the test again."
	textSteps     = "Steps: %d. Each step shows one color. Press Enter to begin."
	textNoSteps   = "None of these devices has a color test, so only what Windows knows about them goes in the report. Press Enter to go on."

	textBegin    = "Now the %s."
	textReadDone = "%s: read."

	textRunning     = "Running now: %s. Close it, also in the system tray, and press Enter."
	textUnchecked   = "The test couldn't check which programs are running, so nothing is sent. Press Enter to try again."
	textGone        = "The %s isn't connected anymore. Connect it again and press Enter."
	textNotOpened   = "The %s couldn't be opened. Close other programs that use it and press Enter."
	textSkip        = "To go on without the %s for now, type s and press Enter."
	textSkipForGood = "To leave the %s out, type s and press Enter."
	textAside       = "Back to the %s, which still has colors to show."

	textStep     = "Step %d of %d: %s goes %s."
	textFirst    = "If any light changed, press Enter. If nothing changed, type n and press Enter."
	textNext     = "Press Enter to go on."
	textTooSoon  = "Look for 2 seconds first, then press Enter."
	textNotTaken = "The %s didn't take that color, so this part is skipped."
	textGivenUp  = "The %s didn't take two colors in a row, so the test goes on without it."
	textUnknown  = "The %s didn't answer as expected, so its colors aren't tested."

	textQuestion     = "What did you see on %s?"
	textAnswerRight  = "The right colors: %s"
	textAnswerOther  = "Other colors"
	textAnswerSome   = "Only some of the lights changed"
	textAnswerNone   = "Nothing"
	textAnswerElse   = "Something else"
	textAnswerRow    = "  %d  %s"
	textHowToAnswer  = "Type the number and press Enter. If you took a photo, add p (for example 1 p). To see these colors again, type r."
	textWhichColors  = "Which colors did you see, in order? Type them and press Enter."
	textDescribe     = "What did you see? Describe it in a few words and press Enter."
	textNotTested    = "not tested"
	textWasNotTaken  = "the device didn't take the color"
	textNoneTyped    = textAnswerNone + " (n at the first color)"
	textNotAsked     = "shown, no question"
	textNameLeftOut  = "(name left out)"
	textDoneWithOne  = "The %s is done."
	textBackNotSent  = "The command that brings back the old lighting couldn't be sent."
	textNextDevice   = "Press Enter to go on with the next device."
	textNothingShown = "The test didn't change any colors."

	textStopped   = "You stopped the test."
	textDone      = "The test is done."
	textFailed    = "Something went wrong in the test itself, so it ends here."
	textCantSave  = "The report couldn't be saved any further, so the test ends here."
	textNoReport  = "The test can't save its report in this folder. Move the program to a folder where you can save files, and start it again."
	textReport    = "The report is saved as %s, next to this program."
	textCutReport = "The report %s, next to this program, isn't complete."
	textAsk       = "Open the page to report it on GitHub? Type y or n and press Enter."
	textShown     = "The folder with the report is open. Drag the report and your photos into the box on the GitHub page, then press Submit."
	textDrag      = "Drag the report and your photos into the box on the GitHub page, then press Submit."
	textClose     = "Press Enter to close."

	textTurnOff   = "Dynamic Lighting in Windows is on for the %s. Turn it off in Windows Settings, under Personalization, Dynamic Lighting, and press Enter."
	textCantCheck = "The test couldn't check whether Dynamic Lighting is on in Windows, so nothing is sent. Press Enter to try again."

	textWindowsLighting = "Dynamic Lighting in Windows: %s for all devices, %s for this one"
	textNotOffered      = "Dynamic Lighting in Windows: not offered by this device"
	textNotChecked      = "Dynamic Lighting in Windows: couldn't be checked (%s)"
	textOn              = "on"
	textOff             = "off"
	textNotSet          = "not set"

	textX570         = "Gigabyte X570 lighting controller"
	textGigabyte     = "Gigabyte lighting controller"
	textEveryZone    = "every zone"
	textZoneNumber   = "zone %d"
	textGigabyteBack = "Your lights stay as they are now. The test never sent the command that saves colors on the motherboard.\n" +
		"To get your old lighting back, open RGB Fusion and set it again. On newer motherboards, RGB Fusion is part of Gigabyte Control Center.\n" +
		"Without RGB Fusion: shut down the computer, switch off its power supply for 10 seconds, and start it again. That should bring back what the motherboard has saved, but it hasn't been tested yet."
	textInformation  = "information about the controller"
	textMoreOrders   = "color order of strip connectors 3 to 6"
	textController   = "Controller %s, version %s"
	textStrips       = "Set up for this many LEDs per strip connector: %s"
	textOrders       = "Color order it has stored: strip connectors %s; motherboard %s"
	textMoreStrips   = "Color order it has stored for strip connectors 3 to 6: %s"
	textSupport      = "Can hand its lights to Dynamic Lighting in Windows: %s"
	textUnknownCount = "unknown"
	textYes          = "yes"
	textNo           = "no"

	textIssueTitle = "Lighting test: %s"
	textIssueBody  = "Drag the report here: %s\nYour photos can go here too.\n\nDevices:"
)
