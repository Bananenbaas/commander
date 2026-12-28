// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"bufio"
	"context"
	"encoding/json"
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

type request struct {
	line []byte
	sent chan struct{}
}

type pipe struct {
	writes  chan request
	life    context.Context
	end     context.CancelCauseFunc
	mu      sync.Mutex
	last    int
	waiting map[int]chan message
	pages   map[string]func(message)
	failed  map[string]error
}

func newPipe(to io.Writer, from io.Reader) *pipe {
	life, end := context.WithCancelCause(context.Background())
	p := &pipe{
		writes:  make(chan request),
		life:    life,
		end:     end,
		waiting: map[int]chan message{},
		pages:   map[string]func(message){},
		failed:  map[string]error{},
	}
	go p.write(to)
	go p.read(from)
	return p
}

func (p *pipe) write(to io.Writer) {
	for {
		select {
		case <-p.life.Done():
			return
		case req := <-p.writes:
			if _, err := to.Write(req.line); err != nil {
				p.end(fmt.Errorf("writing to the browser: %w", err))
				return
			}
			close(req.sent)
		}
	}
}

func (p *pipe) read(from io.Reader) {
	r := bufio.NewReaderSize(from, 1<<20)
	for {
		line, err := r.ReadBytes(0)
		if err != nil {
			p.end(fmt.Errorf("reading from the browser: %w", err))
			return
		}
		var m message
		if err := json.Unmarshal(line[:len(line)-1], &m); err != nil {
			p.end(fmt.Errorf("invalid browser message: %w", err))
			return
		}
		p.mu.Lock()
		answer, heard := p.waiting[m.ID], p.pages[m.Session]
		if answer != nil {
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
		delete(p.failed, session)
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
	if err := p.failed[session]; err != nil {
		p.mu.Unlock()
		return err
	}
	p.last++
	id := p.last
	p.waiting[id] = answer
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.waiting, id)
		p.mu.Unlock()
	}()
	line, err := json.Marshal(message{ID: id, Session: session, Method: method, Params: raw})
	if err != nil {
		return err
	}
	limit := time.NewTimer(answerTime)
	defer limit.Stop()
	req := request{line: append(line, 0), sent: make(chan struct{})}
	select {
	case p.writes <- req:
	case <-p.life.Done():
		return fmt.Errorf("%s: %w", method, context.Cause(p.life))
	case <-limit.C:
		err := fmt.Errorf("%s: waiting %v to write to the browser", method, answerTime)
		p.end(err)
		return err
	}
	select {
	case m := <-answer:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	case <-p.life.Done():
		return fmt.Errorf("%s: %w", method, context.Cause(p.life))
	case <-limit.C:
		return p.timeout(req, method, session)
	}
}

func (p *pipe) timeout(req request, method, session string) error {
	select {
	case <-req.sent:
		err := fmt.Errorf("%s: no answer in %v (session %q)", method, answerTime, session)
		p.fail(session, err)
		return err
	default:
		err := fmt.Errorf("%s: writing to the browser took %v", method, answerTime)
		p.end(err)
		return err
	}
}

func (p *pipe) fail(session string, err error) {
	if session == "" {
		p.end(err)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pages[session] != nil {
		p.failed[session] = err
	}
}
