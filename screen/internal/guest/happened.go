// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"time"
)

type (
	happened any
	deed     any

	caller chan reply
	runNo  int
	inRun  struct{ run runNo }

	reply struct {
		got any
		err error
	}
)

func (r inRun) number() runNo { return r.run }

type (
	tick struct{}

	startAsked    struct{}
	againAsked    struct{}
	takeOverAsked struct{ who caller }
	closeAsked    struct{ who caller }
	stopAsked     struct {
		who  caller
		why  Why
		wait time.Duration
	}
	useAsked struct {
		who caller
		at  Place
		to  *Instance
	}
	listAsked  struct{}
	skipAsked  struct{ numbers []string }
	letGoAsked struct {
		who  caller
		of   Use
		wait time.Duration
	}
	callAsked struct {
		who  caller
		name callName
		of   Use
		args any
		wait time.Duration
	}

	fileChecked struct{ inRun }
	startFailed struct {
		inRun
		not *notStarted
	}
	startedUp struct {
		inRun
		proc *process
	}
	lineRead struct {
		inRun
		m     message
		wrong *refused
	}
	outputEnded struct {
		inRun
		err error
	}
	errorLine struct {
		inRun
		text string
	}
	errorsEnded struct{ inRun }
	lineWritten struct {
		inRun
		err error
	}
	pieceKept struct {
		inRun
		id  Count
		of  Use
		err error
	}
	processEnded struct {
		inRun
		exit error
	}
	processFreed struct{ inRun }
	keysTold     struct{ n int }
)

type (
	wakeAt   struct{ at time.Time }
	answerTo struct {
		who caller
		reply
	}
	quit struct{}

	checkFile    struct{ inRun }
	dropFile     struct{ inRun }
	startProcess struct{ inRun }
	writeLine    struct {
		inRun
		id   Count
		m    message
		line []byte
	}
	closeInput  struct{ inRun }
	hangUp      struct{ inRun }
	watchExit   struct{ inRun }
	endProcess  struct{ inRun }
	freeProcess struct{ inRun }
	keepPiece   struct {
		inRun
		id Count
		of Use
		p  Piece
	}

	tellPress struct {
		of Use
		p  Press
	}
	tellRelease struct {
		unit Unit
		why  string
	}
	tellWhenDone struct{ n int }
	tellEvent    struct{ e Event }
	tellListed   struct {
		run int
		err error
	}
	tellBlamed struct{ usb string }
	tellNow    struct{ now Now }
	tellStatus struct {
		unit Unit
		to   *Instance
		s    Status
	}
	note struct{ text string }
)
