// SPDX-License-Identifier: GPL-2.0-or-later

package lighttest

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/devicetest"
)

type noteLines struct {
	r    *runner
	rest string
}

func (n *noteLines) Write(b []byte) (int, error) {
	n.rest += string(b)
	for {
		line, after, ok := strings.Cut(n.rest, "\n")
		if !ok {
			return len(b), n.r.rep.err
		}
		n.r.note("%s", n.r.outside(line))
		n.rest = after
	}
}

func (r *runner) readOnly(j *job) error {
	if r.ctx.Err() != nil {
		r.ended = true
		return errStopped
	}
	r.describe(j)
	if j.why != "" {
		r.note("No colors: %s", r.outside(j.why))
	}
	if r.rep.err != nil {
		return r.rep.err
	}
	r.say("")
	r.say(fmt.Sprintf(textReadingOf, j.name))
	first := j.group[0]
	res := devicetest.Requests(&noteLines{r: r}, devicetest.Device{Vendor: first.Vendor, Product: first.Product, Name: j.name, Collections: j.group}, r.sys.Access)
	for _, l := range res.Summary {
		r.note("%s", r.outside(l))
	}
	r.both(readResult(j.name, res))
	return r.rep.err
}

func readResult(name string, res devicetest.Result) string {
	switch res.Silence {
	case devicetest.SilentLogitech:
		return fmt.Sprintf(textSilent, name) + " " + fmt.Sprintf(textSwitchOn, textGHUB)
	case devicetest.SilentRazer:
		return fmt.Sprintf(textSilent, name) + " " + fmt.Sprintf(textSwitchOn, textSynapse)
	case devicetest.SilentKraken:
		return fmt.Sprintf(textSilent, name) + " " + textNeedsStart
	case devicetest.SilentPlain:
		return fmt.Sprintf(textSilent, name)
	}
	if res.Asked {
		return fmt.Sprintf(textReadItself, name)
	}
	return fmt.Sprintf(textReadDone, name)
}

type dryReports struct {
	c    device.HIDCollection
	out  io.Writer
	last []byte
}

func dryAccess(out io.Writer) devicetest.Access {
	return devicetest.Access{
		OpenReports: func(c device.HIDCollection) (devicetest.ReportTransport, error) {
			return &dryReports{c: c, out: out}, nil
		},
		Sleep: func(time.Duration) {},
		Clock: time.Now,
	}
}

func (d *dryReports) Write(report []byte) error {
	d.last = report
	fmt.Fprintln(d.out, exchange{kind: device.OutputReport, data: report}.dry("packet"))
	return nil
}

func (d *dryReports) Read(time.Duration) ([]byte, error) {
	answer := make([]byte, d.c.InputLen)
	answer[0], answer[1] = d.last[0]+1, d.last[1]
	return answer, nil
}

func (d *dryReports) Flush() error { return nil }

func (d *dryReports) Close() error { return nil }
