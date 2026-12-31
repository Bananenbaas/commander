// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

var aByte = regexp.MustCompile("(?i)^[0-9a-f]{2}$")

type noteLines struct {
	r     *runner
	names []string
	rest  string
}

func (r *runner) noteLines() *noteLines {
	looksLikeAByte := func(name string) bool { return aByte.MatchString(strings.TrimSpace(name)) }
	return &noteLines{r: r, names: slices.DeleteFunc(slices.Clone(r.sys.Personal), looksLikeAByte)}
}

func (n *noteLines) Write(b []byte) (int, error) {
	n.rest += string(b)
	for {
		line, after, ok := strings.Cut(n.rest, "\n")
		if !ok {
			return len(b), n.r.rep.err
		}
		n.r.note("%s", hidePersonal(line, n.names))
		n.rest = after
	}
}

func (r *runner) readFirst(j *job) error {
	r.describe(j)
	j.read = true
	if j.why != "" {
		r.note("No colors: %s", r.outside(j.why))
	}
	if r.rep.err != nil {
		return r.rep.err
	}
	r.say("")
	text := fmt.Sprintf(textReadingOf, j.name)
	if seconds := j.dev.slowReads(); seconds > 0 {
		text += " " + fmt.Sprintf(textTakes, seconds)
	}
	r.say(text)
	if j.dev.ReadOnly {
		return r.readBoard(j)
	}
	own := slices.DeleteFunc(slices.Clone(j.group), func(c device.HIDCollection) bool {
		return j.color && c.Path != j.path && j.dev.takes(c)
	})
	res, err := r.requests(j, own)
	if err != nil {
		return err
	}
	if j.unread != "" {
		r.note(textSkipped, j.unread, j.name)
		r.both(fmt.Sprintf(textDeviceSkipped, j.name))
		return r.stopTyped()
	}
	r.throughReceiver(j, res.Name)
	for _, l := range res.Summary {
		r.note("%s", r.outside(l))
	}
	if j.color && !res.Asked && res.Silence == deviceread.NotSilent {
		answered, err := r.readAhead(j)
		if err != nil {
			return err
		}
		res.Asked = answered
	}
	if j.color && res.Silence != deviceread.NotSilent {
		res.Silence = deviceread.SilentPlain
	}
	r.told(j, res)
	if r.rep.err != nil {
		return r.rep.err
	}
	return r.stopTyped()
}

func (r *runner) readAhead(j *job) (answered bool, err error) {
	if len(j.dev.Reads) == 0 || j.dev.Watch != nil && len(j.dev.Watch.Devices) > 0 {
		return false, nil
	}
	if err = r.open(j); err == nil {
		err = r.reads(j)
		r.close(j)
	}
	answered = len(j.answers) > 0
	j.answers, j.before = Answers{}, newBefore()
	var blocked *BlockedError
	var open *openError
	if errors.As(err, &blocked) || errors.As(err, &open) || errors.Is(err, errGone) || errors.Is(err, errUnknown) {
		r.note(textReadLater, r.outside(err.Error()))
		return answered, nil
	}
	return answered, err
}

func (r *runner) told(j *job, res deviceread.Result) {
	j.silent, j.asked = res.Silence != deviceread.NotSilent, res.Asked
	switch {
	case j.silent:
		j.told = fmt.Sprintf(textSilent, j.name)
	case res.Asked:
		j.told = textOnlyRead
	default:
		j.told = fmt.Sprintf(textReadDone, j.name)
	}
	r.both(readResult(j.name, res))
}

func readResult(name string, res deviceread.Result) string {
	switch res.Silence {
	case deviceread.SilentLogitech:
		return fmt.Sprintf(textSilent, name) + " " + fmt.Sprintf(textSwitchOn, textGHUB)
	case deviceread.SilentRazer:
		return fmt.Sprintf(textSilent, name) + " " + fmt.Sprintf(textSwitchOn, textSynapse)
	case deviceread.SilentKraken:
		return fmt.Sprintf(textSilent, name) + " " + textNeedsStart
	case deviceread.SilentPlain:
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

func dryAccess(out io.Writer) deviceread.Access {
	return deviceread.Access{
		OpenReports: func(c device.HIDCollection) (deviceread.ReportTransport, error) {
			return &dryReports{c: c, out: out}, nil
		},
		Sleep: func(time.Duration) {},
		Clock: time.Now,
	}
}

func (d *dryReports) Write(report []byte) error {
	d.last = report
	fmt.Fprintln(d.out, exchange{kind: device.OutputReport, size: len(report), sent: report}.dry("packet"))
	return nil
}

func (d *dryReports) Read(time.Duration) ([]byte, error) {
	answer := make([]byte, d.c.InputLen)
	answer[0], answer[1] = d.last[0]+1, d.last[1]
	return answer, nil
}

func (d *dryReports) Flush() error { return nil }

func (d *dryReports) Close() error { return nil }
