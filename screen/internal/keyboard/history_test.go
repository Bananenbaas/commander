// SPDX-License-Identifier: GPL-2.0-or-later

package keyboard

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type timedStream struct {
	*device.Fake
}

func (s timedStream) WriteStream(f [64]byte) error {
	time.Sleep(time.Millisecond)
	return s.Fake.WriteStream(f)
}

func (s timedStream) ReadStream(wait time.Duration) ([64]byte, error) {
	f, err := s.Fake.ReadStream(wait)
	if errors.Is(err, device.ErrTimeout) {
		time.Sleep(wait)
	} else {
		time.Sleep(2 * time.Millisecond)
	}
	return f, err
}

func TestLightingHistoryIncludesDrainedAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var lines []string
		trace := device.NewTrace(func(format string, args ...any) {
			lines = append(lines, fmt.Sprintf(format, args...))
		})
		f := &device.Fake{}
		f.QueueStream(lightAck(1), lightAck(0xff), lightAck(2), [64]byte{0xab, 0xcd},
			lightAck(0xff), lightAck(5), lightAck(6), lightAck(3))
		f.FailAt(device.OpReadStream, 4, device.ErrTimeout)
		k := New(trace.Wrap(timedStream{f}, "run"))
		if err := k.StreamLights(new(proto.LightPayload)); !errors.Is(err, device.ErrTimeout) {
			t.Fatalf("want missed answer, got %v", err)
		}
		f.QueueStream([64]byte{0xa5, 0xf2})
		if _, err := k.d.ReadStream(time.Millisecond); err != nil {
			t.Fatal(err)
		}
		trace.Missed()
		got := strings.Join(lines, "\n")
		t.Log("\n" + got)
		for _, want := range []string{"set 1 bank 1 write 1ms", "answer bank 1 2ms", "answer 32 ff 2ms",
			"answer bank 2 2ms (4ms after write)", "answer none 100ms", "answer other 2ms", "answer bank 6 2ms",
			"drain bank 3 2ms", "drain none 1ms", "stream-in picture 2ms ok"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q", want)
			}
		}
		if strings.Contains(got, "ab cd") || len(f.Frames()) != 6 {
			t.Errorf("unexpected history or frame count %d", len(f.Frames()))
		}
	})
}
