// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestReadWhileSavingButtons)
}

type lateMove struct {
	profiles bool
	order    string
}

func TestReadWhileSavingButtons(t *testing.T) {
	each(t, map[string]lateMove{
		"read on return":              {true, "read"},
		"Discard and switch profiles": {true, "discard switch"},
		"Undo after both reads":       {true, "undo both"},
		"save both again":             {true, "again"},
		"read both profiles":          {true, "both"},
		"Undo on return":              {true, "undo"},
		"Discard on return":           {true, "discard"},
		"refusal after returning":     {true, "refuse"},
		"read on focus":               {false, "read"},
		"read twice":                  {false, "twice"},
		"answer before the read":      {false, "answer"},
		"Undo before the read":        {false, "undo first"},
		"Undo after the read":         {false, "undo"},
		"Undo after the answer":       {false, "undo last"},
		"Discard after the read":      {false, "discard last"},
		"read without a later edit":   {false, "unchanged"},
		"refusal before the read":     {false, "refuse first"},
		"refusal after the read":      {false, "refuse"},
		"save again after the read":   {false, "again"},
		"outside change at the spot":  {false, "outside"},
	}, func(t *testing.T, c lateMove) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		call := "saveDeviceProfile"
		if c.profiles {
			p.dragAndDrop(at(0), keyed("profile:0"), still)
			call = "saveDeviceProfiles"
		} else {
			moved(p)
		}
		refused := strings.HasPrefix(c.order, "refuse")
		plan := object{"wait": true, "early": c.order != "discard switch"}
		if refused {
			plan["file"] = "save.failed"
		}
		p.next(call, plan)
		p.next("alive", object{"wait": true})
		clicking(saveButton)(p)
		p.forward(time.Minute)
		if c.order == "discard" || c.order == "discard switch" {
			clicking(saveDiscard)(p)
			if c.order == "discard switch" {
				p.showsKB7(1)
			}
		} else if c.profiles {
			p.dragAndDrop(at(3), keyed("profile:1"), still)
		} else if c.order != "unchanged" {
			movedBack(p)
		}
		checkLateMove(t, p, c, call)
	})
}

func checkLateMove(t *testing.T, p *page, c lateMove, call string) {
	t.Helper()
	answer := func() {
		p.release(call, 1)
		p.forward(time.Second)
	}
	first := c.order == "answer" || c.order == "refuse first"
	if first {
		answer()
	}
	switch c.order {
	case "undo first":
		p.triesToUndo()
	case "both", "undo both":
		p.showsKB7(0)
		p.showsKB7(1)
	case "outside":
		buttons := severalOf()
		buttons[1] = aButton(8, "Siren", nil)
		p.next("deviceProfile", aProfile("outside", buttons...))
	}
	p.wake()
	if c.order == "twice" {
		p.wake()
	}
	if c.order == "outside" {
		same(t, "the notice", strings.Contains(p.say(".bnote"), outsideLine), true)
		answer()
		return
	}
	if c.order == "undo" || c.order == "undo both" {
		p.undoes()
	} else if c.order == "discard last" {
		clicking(saveDiscard)(p)
	}
	back := !strings.HasPrefix(c.order, "undo") && !strings.HasPrefix(c.order, "discard") && c.order != "unchanged"
	if back {
		same(t, "the move back after reading", p.titlesShown(), theSeven)
	}
	if c.order == "again" {
		clicking(saveButton)(p)
		same(t, "saves before the answer", len(p.saves()), 1)
	}
	if !first {
		answer()
	}
	if c.order == "undo last" {
		p.undoes()
	}
	if c.order != "again" {
		p.triesToSave()
	}
	p.bar("after saving again", "")
	if c.profiles {
		p.showsKB7(0)
		want := theSeven
		if !back {
			want = "Gear Boost Hail Gear Lamp - Map - - - - -"
		}
		same(t, "the destination file", p.titlesShown(), want)
		p.showsKB7(1)
	} else {
		p.wake()
	}
	want := theSeven
	if !back {
		want = "Gear - Hail - Lamp - Map - Boost - - -"
		if c.profiles {
			want = "- Boost Hail - Lamp - Map - - - - -"
		}
	}
	same(t, "the source file", p.titlesShown(), want)
}
