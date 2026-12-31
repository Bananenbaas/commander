// SPDX-License-Identifier: GPL-2.0-or-later

package bridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

type Message struct {
	ID     int64           `json:"id,omitempty"`
	Call   string          `json:"call,omitempty"`
	Args   json.RawMessage `json:"args,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
	Event  string          `json:"event,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

const MaxLine = 1 << 20

var ErrLineTooLong = errors.New("bridge: line longer than MaxLine")

var ErrClosed = errors.New("bridge: connection closed")

type Handler func(ctx context.Context, call string, args json.RawMessage) (any, error)

func Encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

type writer struct {
	mu sync.Mutex
	w  io.Writer
}

func (w *writer) send(m Message) error {
	b, err := Encode(m)
	if err != nil {
		return err
	}
	if len(b) > MaxLine {
		return ErrLineTooLong
	}
	b = append(b, '\n')
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err = w.w.Write(b)
	return err
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		line = append(line, chunk...)
		if len(bytes.TrimRight(line, "\r\n")) > MaxLine {
			return nil, ErrLineTooLong
		}
		switch {
		case err == nil:
			return bytes.TrimRight(line, "\r\n"), nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		default:
			return nil, err
		}
	}
}

const MaxCalls = 16

func Serve(ctx context.Context, conn io.ReadWriteCloser, h Handler, events <-chan Message) error {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(ctx, func() { defer panics.Log(); conn.Close() })
	out := &writer{w: conn}
	var wg sync.WaitGroup
	slots := make(chan struct{}, MaxCalls)

	readErr := make(chan error, 1)
	readDone := make(chan struct{})
	unsent := make(chan struct{}, 1)
	go func() {
		defer panics.Log()
		defer close(readDone)
		r := bufio.NewReaderSize(conn, 64<<10)
		for {
			line, err := readLine(r)
			if err != nil {
				readErr <- err
				return
			}
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var m Message
			if err := json.Unmarshal(line, &m); err != nil {
				if out.send(Message{Error: "bad message: " + err.Error()}) != nil {
					readErr <- io.ErrClosedPipe
					return
				}
				continue
			}
			if m.Call == "" {
				if out.send(Message{ID: m.ID, Error: "bad message: neither a call nor a known answer"}) != nil {
					readErr <- io.ErrClosedPipe
					return
				}
				continue
			}
			select {
			case slots <- struct{}{}:
			default:
				if out.send(Message{ID: m.ID, Error: "busy"}) != nil {
					readErr <- io.ErrClosedPipe
					return
				}
				continue
			}
			wg.Add(1)
			go func() {
				defer panics.Log()
				defer wg.Done()
				ans := answer(ctx, h, m)
				<-slots
				err := out.send(ans)
				if errors.Is(err, ErrLineTooLong) {
					err = out.send(Message{ID: m.ID, Error: "bad result: " + ErrLineTooLong.Error()})
				}
				if err != nil {
					select {
					case unsent <- struct{}{}:
					default:
					}
				}
			}()
		}
	}()

	var result error
loop:
	for {
		select {
		case <-ctx.Done():
			result = ctx.Err()
			break loop
		case <-unsent:
			break loop
		case err := <-readErr:
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
				result = err
			}
			break loop
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if err := out.send(ev); err != nil && !errors.Is(err, ErrLineTooLong) {
				break loop
			}
		}
	}
	if err := ctx.Err(); err != nil {
		result = err
	}
	cancel()
	stop()
	conn.Close()
	<-readDone
	wg.Wait()
	return result
}

func answer(ctx context.Context, h Handler, m Message) (ans Message) {
	ans.ID = m.ID
	defer func() {
		if p := recover(); p != nil {
			ans = Message{ID: m.ID, Error: fmt.Sprintf("internal error: %v", p)}
		}
	}()
	res, err := h(ctx, m.Call, m.Args)
	switch {
	case err != nil:
		ans.Error = err.Error()
	case res != nil:
		b, merr := Encode(res)
		if merr != nil {
			ans.Error = "bad result: " + merr.Error()
		} else {
			ans.Result = b
		}
	}
	return ans
}

type Client struct {
	conn    io.ReadWriteCloser
	out     *writer
	nextID  atomic.Int64
	mu      sync.Mutex
	pending map[int64]chan Message
	events  chan Message
	done    chan struct{}
	once    sync.Once
}

func NewClient(conn io.ReadWriteCloser) *Client {
	c := &Client{
		conn:    conn,
		out:     &writer{w: conn},
		pending: map[int64]chan Message{},
		events:  make(chan Message, 64),
		done:    make(chan struct{}),
	}
	panics.Go(c.read)
	return c
}

func (c *Client) read() {
	r := bufio.NewReaderSize(c.conn, 64<<10)
	for {
		line, err := readLine(r)
		if err != nil {
			break
		}
		var m Message
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		switch {
		case m.Event != "":
			for sent := false; !sent; {
				select {
				case c.events <- m:
					sent = true
				default:
					select {
					case <-c.events:
					default:
					}
				}
			}
		case m.ID != 0:
			c.mu.Lock()
			ch := c.pending[m.ID]
			delete(c.pending, m.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		}
	}
	c.conn.Close()
	c.once.Do(func() { close(c.done) })
	close(c.events)
}

func (c *Client) Call(ctx context.Context, call string, args any) (json.RawMessage, error) {
	select {
	case <-c.done:
		return nil, ErrClosed
	default:
	}
	m := Message{ID: c.nextID.Add(1), Call: call}
	if args != nil {
		b, err := Encode(args)
		if err != nil {
			return nil, fmt.Errorf("bridge: encode args: %w", err)
		}
		m.Args = b
	}
	ch := make(chan Message, 1)
	c.mu.Lock()
	c.pending[m.ID] = ch
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.pending, m.ID)
		c.mu.Unlock()
	}
	if err := c.out.send(m); err != nil {
		forget()
		return nil, err
	}
	select {
	case ans := <-ch:
		if ans.Error != "" {
			return nil, errors.New(ans.Error)
		}
		return ans.Result, nil
	case <-ctx.Done():
		forget()
		return nil, ctx.Err()
	case <-c.done:
		forget()
		return nil, ErrClosed
	}
}

func (c *Client) Events() <-chan Message { return c.events }

func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) Close() error {
	err := c.conn.Close()
	<-c.done
	return err
}
