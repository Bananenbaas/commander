// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"context"
	"testing"
	"time"
)

type systemInstance struct {
	*fakeInstance
	changes, resumes int
}

func (i *systemInstance) DevicesChanged() { i.changes++ }
func (i *systemInstance) Resumed()        { i.resumes++ }

type systemModule struct {
	*fakeModule
	inst *systemInstance
}

func (m systemModule) Start(context.Context, Host) (Instance, error) { return m.inst, nil }

func TestOnlyRunningModulesHearOfTheSystem(t *testing.T) {
	inst := &systemInstance{fakeInstance: &fakeInstance{}}
	r, err := NewRegistry([]Module{mod("plain", 1), systemModule{mod("board", 2), inst}}, Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.DevicesChanged()
	r.Resumed()
	if inst.changes != 0 || inst.resumes != 0 {
		t.Fatalf("told before the start: %+v", inst)
	}
	r.Start(context.Background(), host)
	r.DevicesChanged()
	r.DevicesChanged()
	r.Resumed()
	if inst.changes != 2 || inst.resumes != 1 {
		t.Errorf("told %d changes and %d resumes", inst.changes, inst.resumes)
	}
	if err := r.SetOn("board", false, time.Second); err != nil {
		t.Fatal(err)
	}
	r.DevicesChanged()
	r.Resumed()
	if inst.changes != 2 || inst.resumes != 1 {
		t.Error("told while it is off")
	}
}
