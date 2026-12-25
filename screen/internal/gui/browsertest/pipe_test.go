// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const answerTime = 30 * time.Second

type message struct {
	ID      int             `json:"id,omitempty"`
	Session string          `json:"sessionId,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type pipe struct {
	to io.WriteCloser

	writing sync.Mutex

	mu      sync.Mutex
	last    int
	waiting map[int]chan message
	pages   map[string]func(message)
	ended   chan struct{}
}

func newPipe(to io.WriteCloser, from io.Reader) *pipe {
	p := &pipe{to: to, waiting: map[int]chan message{}, pages: map[string]func(message){}, ended: make(chan struct{})}
	go p.read(from)
	return p
}

func (p *pipe) read(from io.Reader) {
	defer close(p.ended)
	r := bufio.NewReaderSize(from, 1<<20)
	for {
		line, err := r.ReadBytes(0)
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(line[:len(line)-1], &m) != nil {
			return
		}
		p.mu.Lock()
		answer, heard := p.waiting[m.ID], p.pages[m.Session]
		if m.ID != 0 {
			delete(p.waiting, m.ID)
		}
		p.mu.Unlock()
		switch {
		case m.ID != 0 && answer != nil:
			answer <- m
		case m.ID == 0 && heard != nil:
			heard(m)
		}
	}
}

func (p *pipe) listen(session string, heard func(message)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if heard == nil {
		delete(p.pages, session)
		return
	}
	p.pages[session] = heard
}

func (p *pipe) call(session, method string, params, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	answer := make(chan message, 1)
	p.mu.Lock()
	p.last++
	id := p.last
	p.waiting[id] = answer
	p.mu.Unlock()
	line, err := json.Marshal(message{ID: id, Session: session, Method: method, Params: raw})
	if err != nil {
		return err
	}
	p.writing.Lock()
	_, err = p.to.Write(append(line, 0))
	p.writing.Unlock()
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	limit := time.NewTimer(answerTime)
	defer limit.Stop()
	select {
	case m := <-answer:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	case <-p.ended:
		return errors.New(method + ": the browser ended")
	case <-limit.C:
		return fmt.Errorf("%s: no answer in %v", method, answerTime)
	}
}
