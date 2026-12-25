// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"time"

	"github.com/wailsapp/go-webview2/pkg/edge"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
)

const (
	wmEndSession = 0x0016
	wmEnd        = wmApp + 4

	pageSilence = 5 * time.Second
)

func (w *window) closeAfterAsking() {
	silent := !w.asked.IsZero() && time.Since(w.asked) >= pageSilence
	if !w.ready || !w.unsaved || silent {
		w.close()
		return
	}
	if w.asked.IsZero() {
		w.asked = time.Now()
	}
	w.enqueue(EventLine(bridge.Message{Event: closeCall}), true)
	procPostMessage.Call(w.hwnd, wmShow, 0, 0)
}

func (w *window) close() {
	if w.embedding {
		w.closeAsked = true
		return
	}
	w.ready = false
	procDestroyWindow.Call(w.hwnd)
}

func (w *window) closing(msg string) bool {
	unsaved, end, ok := closingOf(msg)
	if ok && end {
		procPostMessage.Call(w.hwnd, wmEnd, 0, 0)
	} else if ok {
		w.unsaved, w.asked = unsaved, time.Time{}
	}
	return ok
}

func (w *window) pageFailed(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
	kind, err := args.GetProcessFailedKind()
	if err != nil || kind <= edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_UNRESPONSIVE {
		w.unsaved = false
	}
}
