// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package winsvc

import "testing"

func TestStateOfARealService(t *testing.T) {
	st, err := System().State("EventLog")
	if err != nil {
		t.Fatalf("EventLog: %v", err)
	}
	if !st.Installed || st.Start != StartAuto {
		t.Fatalf("EventLog = %+v", st)
	}
	st, err = System().State("commander_no_such_service")
	if err != nil || st.Installed {
		t.Fatalf("a missing service = %+v, %v", st, err)
	}
}
