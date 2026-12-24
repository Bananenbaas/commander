// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
)

func TestProgressLines(t *testing.T) {
	var out bytes.Buffer
	ctx := withProgressLines(context.Background(), &out)
	for _, p := range []apply.Progress{
		{Stage: apply.StagePictures, Done: 0, Total: 2},
		{Stage: apply.StagePictures, Done: 0, Total: 2},
		{Stage: apply.StageButtons, Done: 0, Total: 2},
		{Stage: apply.StagePictures, Done: 1, Total: 2},
		{Stage: apply.StageButtons, Done: 1, Total: 2},
		{Stage: "something new"},
		{Stage: apply.StageStored},
		{Stage: apply.StageDefaults, Done: 4, Total: 5},
		{Stage: apply.StageFinishing},
	} {
		apply.ReportProgress(ctx, p)
	}
	want := "Sending pictures to the KB7: 1 of 2\n" +
		"Saving buttons: profile 1 of 2\n" +
		"Sending pictures to the KB7: 2 of 2\n" +
		"Saving buttons: profile 2 of 2\n" +
		"Saving lighting and names\n" +
		"Restoring default settings: profile 5 of 5\n" +
		"Finishing\n"
	if got := out.String(); got != want {
		t.Errorf("printed:\n%s\nwant:\n%s", got, want)
	}
	if bytes.ContainsRune(out.Bytes(), '\r') {
		t.Error("a carriage return in the progress lines")
	}
}
