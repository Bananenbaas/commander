// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"github.com/wailsapp/go-webview2/pkg/edge"

	"github.com/Bananenbaas/commander/screen/internal/bridge"
)

const (
	wmEndSession = 0x0016
	wmEnd        = wmApp + 4
)

func (w *window) closeAfterAsking() {
	if !w.ready || !w.unsaved {
		w.close()
		return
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
		w.unsaved = unsaved
	}
	return ok
}

func (w *window) pageFailed(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
	kind, err := args.GetProcessFailedKind()
	if err != nil || kind <= edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_UNRESPONSIVE {
		w.unsaved = false
	}
}
