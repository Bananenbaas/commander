// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

const (
	lookFor    = 2 * time.Second
	quietFor   = 3 * time.Second
	holdFor    = 30 * time.Second
	refusedMax = 2
	addressMax = 2000
	clockForm  = "15:04:05.000"

	stepsPerMinute = 5
)

var (
	errGone     = errors.New("devicetest: the device isn't connected")
	errAside    = errors.New("devicetest: put aside")
	errGivenUp  = errors.New("devicetest: two colors in a row weren't taken")
	errUnknown  = errors.New("devicetest: not the expected device")
	errNotFound = errors.New("devicetest: nothing to test")
)

type openError struct{ err error }

func (e *openError) Error() string { return "the device couldn't be opened: " + e.err.Error() }
func (e *openError) Unwrap() error { return e.err }

type System struct {
	Version    string
	Windows    string
	Board      string
	Personal   []string
	Devices    []Device
	Dry        bool
	In         Input
	Out        io.Writer
	List       func() ([]device.HIDCollection, error)
	Open       func(device.HIDCollection, Use) (Handle, error)
	Programs   func() ([]string, error)
	Report     func(name string) (io.WriteCloser, error)
	OpenURL    func(address string) error
	ShowReport func(name string) error
	Now        func() time.Time
	Sleep      func(time.Duration)
	Hold       func(time.Duration)

	WindowsLighting func(path string) (WindowsLighting, error)
	Access          deviceread.Access
}

type runner struct {
	ctx   context.Context
	sys   System
	rep   *report
	name  string
	jobs  []*job
	done  int
	used  int
	ended bool

	watching *watching
	owed     *Watch
	lost     map[*Watch]bool
	needed   map[*Watch]bool
	seen     map[*Watch]map[string]string
	still    []*Watch
}

func Run(ctx context.Context, sys System) int {
	r := &runner{ctx: ctx, sys: sys, rep: &report{}, lost: map[*Watch]bool{}, needed: map[*Watch]bool{}, seen: map[*Watch]map[string]string{}}
	r.say(textTitle)
	if sys.Dry {
		r.say(textDry)
	} else {
		r.name = reportPrefix + "-" + sys.Now().Format("2006-01-02-150405") + ".txt"
		w, err := sys.Report(r.name)
		if err != nil {
			r.say(textNoReport)
			r.waitToClose()
			return 1
		}
		r.rep.w = w
	}
	r.say(textIntro)
	r.header()
	return r.finish(r.steps())
}

func (r *runner) header() {
	r.note("%s %s", textTitle, r.sys.Version)
	r.note("Date %s", r.sys.Now().Format("2006-01-02 15:04 -0700"))
	if r.sys.Windows != "" {
		r.note("%s", r.sys.Windows)
	}
	if r.sys.Board != "" {
		r.note("Motherboard %s", r.outside(r.sys.Board))
	}
	r.note("Bytes are hexadecimal. \"+ 62 x 00\" stands for the zero bytes at the end of a report. Serial and chip numbers are shown as xx.")
	r.note("%s", textEndsWith)
}

func (r *runner) steps() (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v", v)
		}
	}()
	if err := r.choose(); err != nil {
		return err
	}
	for _, j := range r.jobs {
		if err := r.readFirst(j); err != nil {
			return err
		}
	}
	colors := slices.DeleteFunc(slices.Clone(r.jobs), func(j *job) bool { return !j.color })
	var later []*job
	asked := true
	for i, j := range colors {
		if !asked {
			if err := r.wait(textNextDevice); err != nil {
				return err
			}
		}
		if out, err := r.leftOut(j); err != nil {
			return err
		} else if out {
			continue
		}
		r.watch(j.dev.Watch)
		r.begin(j)
		aside, err := r.one(j, false)
		if err != nil {
			return err
		}
		if aside {
			later = append(later, j)
		}
		if asked, err = r.leave(j, colors[i+1:]); err != nil {
			return err
		}
	}
	for i, j := range later {
		if out, err := r.leftOut(j); err != nil {
			return err
		} else if out {
			continue
		}
		r.both("")
		r.both(fmt.Sprintf(textAside, j.name))
		if err := r.wait(textNext); err != nil {
			return err
		}
		if out, err := r.leftOut(j); err != nil {
			return err
		} else if out {
			continue
		}
		r.watch(j.dev.Watch)
		if _, err := r.one(j, true); err != nil {
			return err
		}
		if _, err := r.leave(j, later[i+1:]); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) leftOut(j *job) (out bool, err error) {
	w := j.dev.Watch
	if !r.lost[w] {
		return false, nil
	}
	if r.owed == w {
		err = r.startAgain(w, true)
	}
	j.over = true
	r.both(fmt.Sprintf(textDeviceSkipped, j.name))
	return true, err
}

func (r *runner) leave(j *job, rest []*job) (asked bool, err error) {
	w := j.dev.Watch
	switch {
	case w == nil:
		return false, nil
	case r.owed != w:
		return true, nil
	case !r.lost[w] && len(rest) > 0 && rest[0].dev.Watch == w:
		if !r.runs(w) {
			r.say("")
			r.both(w.Later)
		}
		return false, nil
	}
	return true, r.startAgain(w, true)
}

func (r *runner) list() ([]device.HIDCollection, error) {
	cs, err := r.sys.List()
	return readable(cs), err
}

func readable(cs []device.HIDCollection) []device.HIDCollection {
	return slices.DeleteFunc(slices.Clone(cs), func(c device.HIDCollection) bool { return c.Unread })
}

func (r *runner) choose() error {
	cs, err := r.sys.List()
	if err != nil {
		r.both(textNoList)
		r.note("Cause: %s", r.outside(err.Error()))
		return errNotFound
	}
	all := jobsFrom(r.sys.Devices, readable(cs), r.sys.Personal)
	if len(all) == 0 {
		r.both(textNoDevices)
		return errNotFound
	}
	r.say("")
	r.say(textDevices)
	for i, j := range all {
		r.say(fmt.Sprintf(textRow, i+1, j.label(), j.kind()))
	}
	r.say("")
	text := textWhich
	for r.jobs == nil {
		r.say(text)
		l, err := r.line(r.sys.Now(), "all")
		if err != nil {
			return err
		}
		for _, i := range pick(l, len(all)) {
			r.jobs = append(r.jobs, all[i])
		}
		text = fmt.Sprintf(textRange, len(all))
	}
	r.running()
	colors := 0
	for _, j := range r.jobs {
		if j.dev.Watch != nil {
			r.see(j.dev.Watch, cs)
		}
		if j.color {
			colors++
		}
		r.note("Chosen: %s, %s", j.label(), j.kind())
	}
	total := r.total()
	if total == 0 {
		return r.wait(textNoSteps)
	}
	r.note("Steps: %d", total)
	text = textSteps
	if slices.ContainsFunc(r.jobs, func(j *job) bool { return j.dev.Does != "" }) {
		text = textStepsWithDeck
	}
	r.say(fmt.Sprintf(text, total, max((total+stepsPerMinute-1)/stepsPerMinute, 2)))
	if colors > 1 {
		r.say(textSplit)
	}
	return r.wait(textStart)
}

func (r *runner) describe(j *job) {
	r.note("")
	r.note("Device %s, release %04x", j.label(), j.group[0].Release)
	if names := windowsNames(j.group); names != "" {
		r.note(textWindowsName, r.outside(names))
	}
	r.note("What Windows lists for it (nothing is sent for this):")
	for _, c := range j.group {
		for _, l := range collectionLines(c) {
			r.note("%s", l)
		}
	}
	for _, l := range r.windowsLightingLines(j) {
		r.note("%s", l)
	}
	if names, err := r.running(); err == nil {
		if found := programsIn(names, j.dev.Background); len(found) > 0 {
			r.note(textAlsoRunning, strings.Join(found, ", "))
		}
	}
}

func (r *runner) begin(j *job) {
	r.say("")
	r.note("")
	r.both(fmt.Sprintf(textBegin, j.name))
	if j.dev.Intro != "" {
		r.say(j.dev.Intro)
	}
	c, ok := find(j, j.group)
	if ok {
		r.note("The commands go to the collection with usage page %04x usage %04x.", c.UsagePage, c.Usage)
	}
}

func (r *runner) one(j *job, final bool) (aside bool, err error) {
	err = r.test(j, final)
	r.count()
	j.over = final || !errors.Is(err, errAside)
	switch {
	case err == nil:
		r.both(fmt.Sprintf(textDoneWithOne, j.name))
	case errors.Is(err, errAside):
		if !final {
			r.note("Put aside for now.")
			return true, nil
		}
		r.note("Left out.")
	case errors.Is(err, errTrouble):
		if err := r.startAgain(j.dev.Watch, true); err != nil {
			return false, err
		}
	case errors.Is(err, errGivenUp):
		r.both(fmt.Sprintf(textGivenUp, j.name, j.whatOf(max(j.next-1, 0))))
	case errors.Is(err, errUnknown):
		r.both(fmt.Sprintf(textUnknown, j.name))
		r.note("Cause: %s", r.outside(err.Error()))
	default:
		return false, err
	}
	r.wayBack(j)
	return false, nil
}

func (r *runner) test(j *job, final bool) error {
	for {
		err := r.pass(j)
		text := r.pauseText(j, err)
		if text == "" {
			return err
		}
		r.close(j)
		r.note("%s Paused: %s", r.clock(), r.outside(err.Error()))
		var blocked *BlockedError
		unset := errors.As(err, &blocked) && blocked.Unset
		again, err := r.pause(j, text, final)
		if err != nil {
			return err
		}
		if !again {
			return errAside
		}
		if unset {
			j.looked = true
			r.note("%s", textLooked)
			for _, l := range r.windowsLightingLines(j) {
				r.note("%s", l)
			}
		}
	}
}

func (r *runner) pauseText(j *job, err error) string {
	var blocked *BlockedError
	var open *openError
	switch {
	case errors.As(err, &blocked) && blocked.Windows && blocked.Err != nil:
		return textCantCheck
	case errors.As(err, &blocked) && blocked.Unset:
		return fmt.Sprintf(textMaybeOn, j.name)
	case errors.As(err, &blocked) && blocked.Windows:
		return fmt.Sprintf(textTurnOff, j.name)
	case errors.As(err, &blocked) && blocked.Err != nil:
		return textUnchecked
	case errors.As(err, &blocked):
		others := slices.Clone(blocked.Programs)
		var texts []string
		for _, p := range j.dev.Programs {
			if i := slices.Index(others, p.Name); i >= 0 && p.Hint != "" && slices.ContainsFunc(blocked.Files, p.is) {
				others = slices.Delete(others, i, i+1)
				texts = append(texts, p.Hint)
			}
		}
		if len(others) > 0 {
			them := "it"
			if len(others) > 1 {
				them = "them"
			}
			texts = slices.Insert(texts, 0, fmt.Sprintf(textRunning, strings.Join(others, ", "), them))
		}
		return strings.Join(texts, "\n")
	case errors.Is(err, errGone):
		return fmt.Sprintf(textGone, j.name)
	case errors.As(err, &open):
		return fmt.Sprintf(textNotOpened, j.name)
	}
	return ""
}

func (r *runner) pause(j *job, text string, final bool) (again bool, err error) {
	skip := textSkip
	if final {
		skip = textSkipForGood
	}
	shown := r.sys.Now()
	for {
		r.say("")
		r.say(text)
		r.say(fmt.Sprintf(skip, j.name))
		l, err := r.line(shown, "s")
		if err != nil {
			return false, err
		}
		switch strings.ToLower(l) {
		case "":
			return true, nil
		case "s":
			return false, nil
		}
	}
}

func (r *runner) pass(j *job) error {
	if err := r.checkWatched(true); err != nil {
		return err
	}
	if err := r.connect(j); err != nil {
		return err
	}
	for ; j.next < len(j.dev.Zones); r.advance(j) {
		err := r.zone(j)
		var refused *DeviceError
		if errors.As(err, &refused) {
			if err := r.reopen(j); err != nil {
				return err
			}
			err = r.zone(j)
		}
		if err == nil {
			continue
		}
		if !errors.As(err, &refused) {
			return err
		}
		if !r.present(j) {
			return errGone
		}
		if j.results[j.next] == textNotTested {
			j.results[j.next] = map[bool]string{true: textCommandNotTaken, false: textWasNotTaken}[j.dev.Zones[j.next].Guide != nil]
		}
		if j.refused++; j.refused >= refusedMax {
			r.advance(j)
			return errGivenUp
		}
		r.both(fmt.Sprintf(textNotTaken, j.name, j.what()))
	}
	return nil
}

func (r *runner) reopen(j *job) error {
	if !r.present(j) {
		return errGone
	}
	r.both(fmt.Sprintf(textAgain, j.name, j.what()))
	r.close(j)
	return r.connect(j)
}

func (r *runner) connect(j *job) error {
	if j.gate != nil {
		return nil
	}
	if r.rep.err != nil {
		return r.rep.err
	}
	if err := r.open(j); err != nil {
		return err
	}
	if seconds := j.dev.slowReads(); seconds > 0 {
		r.say(fmt.Sprintf(textReadingOf, j.name) + " " + fmt.Sprintf(textTakes, seconds))
	}
	return r.reads(j)
}

func (r *runner) open(j *job) error {
	cs, err := r.list()
	if err != nil {
		return fmt.Errorf("%w: %w", errGone, err)
	}
	c, ok := find(j, cs)
	if !ok {
		return errGone
	}
	g, err := newGate(j.dev, c)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnknown, err)
	}
	g.before = j.before
	err = g.open(r.sys.Open, hooks{
		guard: r.guard(j, cs),
		note:  r.exchange,
		sleep: r.sys.Sleep,
		now:   r.sys.Now,
	})
	var blocked *BlockedError
	if errors.As(err, &blocked) || errors.Is(err, errTrouble) || errors.Is(err, errNotSaved) {
		return err
	}
	if err != nil {
		return &openError{err: err}
	}
	j.gate, j.started = g, false
	return nil
}

func (r *runner) reads(j *job) error {
	j.answers = Answers{}
	for _, rd := range j.dev.Reads {
		r.note("Read: %s", rd.Name)
		if !j.gate.offers(rd) {
			r.note("%s", textNotOfferedRead)
			continue
		}
		if r.rep.err != nil {
			return r.rep.err
		}
		answer, err := j.gate.read(rd)
		var failed *DeviceError
		if errors.As(err, &failed) {
			if !r.present(j) {
				return errGone
			}
			r.note("No answer.")
			if rd.Needed {
				return fmt.Errorf("%w: %w", errUnknown, err)
			}
			continue
		}
		if err != nil {
			return err
		}
		if rd.Check != nil {
			if err := rd.Check(answer); err != nil {
				r.note("%s%s", textNotExpected, r.outside(err.Error()))
				if rd.Needed {
					return fmt.Errorf("%w: %w", errUnknown, err)
				}
				continue
			}
		}
		j.answers[rd.Name] = answer
		if rd.Facts != nil {
			for _, f := range rd.Facts(answer) {
				r.note("%s", f)
			}
		}
	}
	if j.dev.Ready != nil {
		if err := j.dev.Ready(j.answers); err != nil {
			return fmt.Errorf("%w: %w", errUnknown, err)
		}
	}
	return nil
}

func (r *runner) present(j *job) bool {
	cs, err := r.list()
	if err != nil {
		r.note("The connected devices couldn't be listed: %s", r.outside(err.Error()))
		return true
	}
	for _, c := range cs {
		if c.Path == j.path && j.dev.takes(c) {
			return true
		}
	}
	return false
}

func (r *runner) zone(j *job) error {
	z := j.dev.Zones[j.next]
	if z.Guide != nil {
		return r.guided(j, z)
	}
	if z.Fit != nil {
		f := z.Fit(z.Shows, j.answers)
		if f.Note != "" {
			r.note("%s: %s", z.Name, f.Note)
		}
		if f.Skip != "" {
			r.both(fmt.Sprintf(textSkips, z.Name, f.Skip))
			j.results[j.next] = f.Skip
			return nil
		}
		z.Shows = f.Shows
	}
	if j.works && len(z.Second) > 0 {
		r.note("With the second form of the last packet, which worked before.")
		z.Shows = z.Second
		if err := r.showZone(j, z); err != nil {
			return err
		}
		r.sayDark(j)
		j.results[j.next] = fmt.Sprintf(textSecondForm, j.results[j.next])
		return nil
	}
	if err := r.showZone(j, z); err != nil {
		return err
	}
	if z.Explain != nil && strings.HasPrefix(j.results[j.next], textAnswerNone) {
		if why := z.Explain(j.answers); why != "" {
			j.results[j.next] += " (" + why + ")"
		}
	}
	first := j.results[j.next]
	if len(z.Second) > 0 && (r.sys.Dry || !j.second && strings.HasPrefix(first, textAnswerNone)) {
		if !r.sys.Dry {
			r.say("")
			r.both(fmt.Sprintf(textOtherWay, z.Name))
		}
		r.note("The same colors again, with the second form of the last packet.")
		z.Name, z.Shows = fmt.Sprintf(textSecondTry, z.Name), z.Second
		if err := r.showZone(j, z); err != nil {
			return err
		}
		j.works = !r.sys.Dry && !strings.HasPrefix(j.results[j.next], textAnswerNone)
		r.sayDark(j)
		j.results[j.next] = fmt.Sprintf(textBothForms, first, j.results[j.next])
	} else {
		r.sayDark(j)
	}
	j.second = true
	return nil
}

func (r *runner) sayDark(j *job) {
	if strings.HasPrefix(j.results[j.next], textNoneTyped) {
		r.say(textDarkPart)
	}
}

func (r *runner) step(show int) int {
	r.used = max(r.used, show+1)
	return r.done + show + 1
}

func (r *runner) count() { r.done, r.used = r.done+r.used, 0 }

func (r *runner) advance(j *job) {
	r.count()
	j.next++
}

func (r *runner) total() int {
	n := r.done
	for _, j := range r.jobs {
		if !j.over && !r.lost[j.dev.Watch] {
			n += stepsOf(j.dev.Zones[j.next:])
		}
	}
	return n
}

func (r *runner) guided(j *job, z Zone) error {
	line := fmt.Sprintf(textStepOf, r.step(0), r.total(), z.Name)
	r.say("")
	r.note("")
	r.note("%s %s", r.clock(), line)
	if err := r.wait(line + " " + textGoOn); err != nil {
		return err
	}
	if z.Guide.Note != "" {
		r.note("%s", z.Guide.Note)
	}
	if err := r.show(j, z.Shows[0]); err != nil {
		return err
	}
	var results []string
	if z.Guide.Listen != nil {
		result, err := r.listen(j, *z.Guide.Listen)
		if err != nil {
			return err
		}
		results = append(results, result)
	}
	for _, q := range z.Guide.Asks {
		a, err := r.question(q)
		if err != nil {
			return err
		}
		results = append(results, q.Name+a.Result)
		if a.Last {
			break
		}
	}
	j.results[j.next] = strings.Join(results, "; ")
	return nil
}

func (r *runner) listen(j *job, l Listen) (string, error) {
	r.say(l.Prompt)
	b, err := j.gate.hear(l)
	if err != nil {
		return "", err
	}
	if b == nil {
		r.say(l.Nothing)
		r.note("%s %s", r.clock(), l.Nothing)
		return textNothingHeard, nil
	}
	told := l.Result(b)
	r.say(told.Screen)
	r.note("%s", told.Report)
	return told.Result, nil
}

func (r *runner) question(q Question) (Answer, error) {
	r.note("%s Question: %s", r.clock(), q.Text)
	shown := r.sys.Now()
	for {
		r.say(q.Prompt)
		l, err := r.line(shown, q.Dry)
		if err != nil {
			return Answer{}, err
		}
		a := q.Read(l)
		if a.Result == "" {
			continue
		}
		if a.Words {
			words, err := r.words(textDescribe)
			if err != nil {
				return Answer{}, err
			}
			a.Result += ": " + words
		}
		r.note("%s Answer: %s", r.clock(), a.Result)
		return a, nil
	}
}

func (r *runner) showZone(j *job, z Zone) error {
	for {
		again, err := r.shows(j, z)
		if err != nil || !again {
			return err
		}
		r.note("The tester asked to see %s again.", z.Name)
	}
}

func (r *runner) shows(j *job, z Zone) (again bool, err error) {
	for k, s := range z.Shows {
		line := fmt.Sprintf(textStep, r.step(k), r.total(), z.Name, s.Color)
		r.say("")
		r.say(line)
		r.note("")
		r.note("%s %s", r.clock(), line)
		if err := r.show(j, s); err != nil {
			return false, err
		}
		first := ""
		if k == 0 && s.Color != Off {
			first = s.Color
		}
		dark, err := r.look(first)
		if err != nil {
			return false, err
		}
		if dark {
			j.results[j.next] = textNoneTyped
			r.note("%s Answer: %s", r.clock(), textNoneTyped)
			return false, r.dark(j, z)
		}
	}
	if z.NoQuestion {
		j.results[j.next] = textNotAsked
		return false, nil
	}
	result, again, err := r.ask(z)
	if err != nil || again {
		return again, err
	}
	j.results[j.next] = result
	return false, nil
}

func (r *runner) dark(j *job, z Zone) error {
	for _, s := range z.Shows {
		if s.Color == Off {
			r.note("%s turns off before the next part.", z.Name)
			return r.show(j, s)
		}
	}
	return nil
}

func (r *runner) show(j *job, s Show) error {
	if !j.started {
		if err := r.send(j, j.dev.Start); err != nil {
			return err
		}
		j.started = true
	}
	j.touched[j.next] = true
	if err := r.send(j, s.Packets); err != nil {
		return err
	}
	j.refused, j.shown[j.next] = 0, true
	return nil
}

func (r *runner) send(j *job, packets []Packet) error {
	for _, p := range packets {
		if r.rep.err != nil {
			return r.rep.err
		}
		err := j.gate.send(p)
		var refused *DeviceError
		if err == nil || errors.As(err, &refused) {
			j.changed = true
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) look(first string) (dark bool, err error) {
	up := r.sys.Now()
	text := textNext
	if first != "" {
		text = fmt.Sprintf(textFirst, first)
	}
	r.say(text)
	for {
		if r.sys.Dry {
			return false, nil
		}
		l, err := r.next()
		if err != nil {
			return false, err
		}
		switch {
		case l.At.Before(up.Add(lookFor)):
			r.say(textTooSoon)
		case l.Text == "":
			return false, nil
		case first != "" && strings.EqualFold(l.Text, "n"):
			return true, nil
		default:
			r.say(text)
		}
	}
}

func (r *runner) ask(z Zone) (result string, again bool, err error) {
	var colors []string
	for _, s := range z.Shows {
		colors = append(colors, s.Color)
	}
	question := fmt.Sprintf(textQuestion, z.Name)
	answers := []string{
		fmt.Sprintf(textAnswerRight, strings.Join(colors, ", ")),
		textAnswerOther, textAnswerSome, textAnswerNone, textAnswerElse,
	}
	shown := r.sys.Now()
	r.say("")
	r.say(question)
	for i, a := range answers {
		r.say(fmt.Sprintf(textAnswerRow, i+1, a))
	}
	r.note("")
	r.note("%s Question: %s", r.clock(), question)
	photo := false
	for {
		r.say(textHowToAnswer)
		l, err := r.line(shown, "1")
		if err != nil {
			return "", false, err
		}
		l = strings.Join(strings.Fields(strings.ToLower(l)), "")
		rest := strings.ReplaceAll(l, "p", "")
		photo = photo || rest != l
		if rest == "r" {
			return "", true, nil
		}
		if len(rest) != 1 || rest[0] < '1' || int(rest[0]-'1') >= len(answers) {
			continue
		}
		result = answers[rest[0]-'1']
		where := z.Where && result != textAnswerSome && result != textAnswerNone
		more := map[string]string{textAnswerOther: textWhichColors, textAnswerSome: textWhichLights, textAnswerElse: textDescribe}[result]
		if more != "" {
			words, err := r.words(more)
			if err != nil {
				return "", false, err
			}
			result += ": " + words
		}
		if where {
			place, err := r.words(textWhere)
			if err != nil {
				return "", false, err
			}
			result += fmt.Sprintf(textPlace, place)
		}
		if photo {
			result += " (photo taken)"
		}
		r.note("%s Answer: %s", r.clock(), result)
		return result, false, nil
	}
}

func (r *runner) words(question string) (string, error) {
	shown := r.sys.Now()
	for {
		r.say(question)
		l, err := r.line(shown, "-")
		if err != nil {
			return "", err
		}
		if w := clean(l); w != "" {
			return r.outside(w), nil
		}
	}
}

func (r *runner) wayBack(j *job) {
	defer r.close(j)
	if !j.changed || j.back {
		return
	}
	j.back = true
	r.note("")
	packets := slices.Clone(j.dev.Restore)
	if j.dev.Back != nil {
		packets = append(packets, j.dev.Back(j.shown)...)
	}
	var missing []string
	for i, z := range j.dev.Zones {
		if z.Before == "" || !j.touched[i] {
			continue
		}
		if p, ok := j.before.packets[z.Before]; ok {
			packets = append(packets, p)
		} else {
			missing = append(missing, z.Name)
		}
	}
	if err := r.sendBack(j, packets); err != nil {
		r.both(textBackNotSent)
		r.note("Cause: %s", r.outside(err.Error()))
	} else if len(packets) > 0 {
		r.both(cmp.Or(j.dev.PutBack, textPutBack))
	}
	if len(missing) > 0 {
		r.both(fmt.Sprintf(textNotPutBack, strings.Join(missing, ", ")))
	}
	r.both(j.dev.WayBack)
}

func (r *runner) sendBack(j *job, packets []Packet) error {
	if len(packets) == 0 {
		return nil
	}
	r.note("%s Old lighting back", r.clock())
	if j.gate == nil {
		if err := r.open(j); err != nil {
			return err
		}
	}
	var failed error
	for _, p := range packets {
		err := j.gate.send(p)
		var refused *DeviceError
		if err != nil && !errors.As(err, &refused) {
			return err
		}
		failed = cmp.Or(failed, err)
	}
	return failed
}

func (r *runner) close(j *job) {
	if j.gate == nil {
		return
	}
	if err := j.gate.close(); err != nil {
		r.note("The device couldn't be closed: %s", r.outside(err.Error()))
	}
	j.gate = nil
}

func (r *runner) finish(err error) int {
	changed := false
	r.say("")
	for _, j := range r.jobs {
		r.wayBack(j)
		changed = changed || j.changed
	}
	if r.owed != nil {
		r.still = append(r.still, r.owed)
	}
	for _, w := range r.still {
		r.startAgain(w, false)
	}
	if !changed {
		r.both(textNothingShown)
	}
	r.note("")
	switch {
	case err == nil:
		r.both(textDone)
	case errors.Is(err, errStopped):
		r.both(textStopped)
	case errors.Is(err, errNotSaved):
		r.say(textCantSave)
	case errors.Is(err, errNotFound):
	default:
		r.both(textFailed)
		r.note("Cause: %s", r.outside(err.Error()))
	}
	r.summary()
	if r.sys.Dry {
		if err != nil {
			return 1
		}
		return 0
	}
	if r.rep.err == nil {
		r.note("")
		r.note("%s", textEnd)
	}
	r.rep.close()
	r.say("")
	if r.rep.err != nil {
		r.say(fmt.Sprintf(textCutReport, r.name, r.outside(r.rep.cause.Error())))
	} else {
		r.say(fmt.Sprintf(textReport, r.name))
	}
	if len(r.jobs) > 0 && !r.ended {
		r.offerPage()
	}
	r.waitToClose()
	if err != nil {
		return 1
	}
	return 0
}

func (r *runner) summary() {
	if len(r.jobs) == 0 {
		return
	}
	r.note("")
	r.note("Summary")
	for _, j := range r.jobs {
		if !j.color {
			result := textNotRead
			if j.read {
				result = textReadOnly
			}
			r.note("%s: %s", j.label(), result)
			continue
		}
		r.note("%s:", j.label())
		for i, z := range j.dev.Zones {
			result := j.results[i]
			if result == textNotTested && j.shown[i] {
				result = textNotFinished
			}
			r.note("  %s: %s", z.Name, result)
		}
	}
}

func (r *runner) offerPage() {
	r.say("")
	shown := r.sys.Now()
	for {
		r.say(textAsk)
		l, err := r.prompt(shown)
		if err != nil || strings.EqualFold(l, "n") {
			return
		}
		if strings.EqualFold(l, "y") {
			break
		}
	}
	address := r.address()
	if r.sys.OpenURL(address) != nil {
		r.say(textAddress)
		r.say(address)
	}
	if r.sys.ShowReport(r.name) == nil {
		r.say(textShown)
	} else {
		r.say(textDrag)
	}
}

func (r *runner) address() string {
	labels := make([]string, len(r.jobs))
	names := make([]string, len(r.jobs))
	for i, j := range r.jobs {
		labels[i], names[i] = j.label(), j.name
	}
	cut := func(s []string, n int, sep string) string {
		if n < len(s) {
			return strings.Join(append(append([]string{}, s[:n]...), "..."), sep)
		}
		return strings.Join(s, sep)
	}
	var a string
	for n := len(labels); n >= 0; n-- {
		title := labels[0]
		if len(labels) > 1 {
			title = fmt.Sprintf(textIssueCount, len(labels), cut(names, max(n, 1), ", "))
		}
		a = testtool.IssueAddress(fmt.Sprintf(textIssueTitle, title),
			fmt.Sprintf(textIssueBody, r.name)+"\n"+cut(labels, n, "\n"))
		if len(a) < addressMax {
			break
		}
	}
	return a
}

func (r *runner) waitToClose() {
	if r.ended || r.ctx.Err() != nil {
		r.say(textHold)
		r.sys.Hold(holdFor)
		return
	}
	r.say(textClose)
	r.prompt(r.sys.Now())
}

func (r *runner) wait(text string) error {
	shown := r.sys.Now()
	for {
		r.say(text)
		l, err := r.line(shown, "")
		if errors.Is(err, errTrouble) || err == nil && l == "" {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (r *runner) stopTyped() error {
	for !r.sys.Dry {
		l, err := r.sys.In.Next(r.ctx, time.Millisecond)
		if errors.Is(err, errQuiet) {
			return nil
		}
		if err != nil {
			r.ended = true
			return errStopped
		}
		if strings.EqualFold(strings.TrimSpace(l.Text), "stop") {
			return errStopped
		}
	}
	return nil
}

func (r *runner) line(after time.Time, dry string) (string, error) {
	if r.sys.Dry {
		return dry, nil
	}
	if r.rep.err != nil {
		return "", r.rep.err
	}
	return r.prompt(after)
}

func (r *runner) prompt(after time.Time) (string, error) {
	for {
		l, err := r.key()
		if err != nil {
			return "", err
		}
		text := strings.TrimSpace(l.Text)
		if strings.EqualFold(text, "stop") {
			return "", errStopped
		}
		if !l.At.Before(after) {
			return text, nil
		}
	}
}

func (r *runner) key() (Line, error) {
	for {
		l, err := r.sys.In.Next(r.ctx, r.watchWait())
		if err == nil {
			return l, nil
		}
		if !errors.Is(err, errQuiet) {
			r.ended = true
			return Line{}, errStopped
		}
		var blocked *BlockedError
		if err := r.checkWatched(true); err != nil && !errors.As(err, &blocked) {
			return Line{}, err
		}
	}
}

func (r *runner) next() (Line, error) {
	if r.rep.err != nil {
		return Line{}, r.rep.err
	}
	l, err := r.key()
	if err != nil {
		return Line{}, err
	}
	if l.Text = strings.TrimSpace(l.Text); strings.EqualFold(l.Text, "stop") {
		return Line{}, errStopped
	}
	return l, nil
}

func (r *runner) exchange(e exchange) {
	what := "sent"
	if e.read {
		what = "read"
	}
	if r.sys.Dry {
		if e.err != nil {
			return
		}
		if e.read {
			what = "example answer"
		} else {
			what = "packet"
		}
		r.say(e.dry(what))
		return
	}
	line := fmt.Sprintf("%s %s %s report", r.clock(), what, e.kind)
	if len(e.data) > 0 {
		line += " " + e.hex()
	}
	if e.others > 0 {
		line += fmt.Sprintf(" (%d other reports came in, left out)", e.others)
	}
	if e.err != nil {
		line += " (failed: " + r.outside(e.err.Error()) + ")"
	}
	r.note("%s", line)
	for _, f := range e.facts {
		r.note("%s", f)
	}
}

func (r *runner) clock() string { return r.sys.Now().Format(clockForm) }

func (r *runner) outside(s string) string { return hidePersonal(s, r.sys.Personal) }

func (r *runner) say(s string) { fmt.Fprintln(r.sys.Out, s) }

func (r *runner) note(format string, a ...any) { r.rep.line(format, a...) }

func (r *runner) both(s string) {
	r.say(s)
	r.note("%s", s)
}
