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

	"github.com/Bananenbaas/commander/screen/internal/answer"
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
	BoardMaker string
	Personal   []string
	Devices    []Device
	Dry        bool
	In         Input
	Out        io.Writer
	List       func() ([]device.HIDCollection, error)
	Open       func(device.HIDCollection, Use) (Handle, error)
	Programs   func() ([]string, error)
	Report     func(name string) (ReportFile, error)
	OpenURL    func(address string) error
	ShowReport func(name string) error
	Now        func() time.Time
	Sleep      func(time.Duration)
	Hold       func(time.Duration)

	WindowsLighting func(path string) (WindowsLighting, error)
	Access          deviceread.Access
}

type runner struct {
	ctx    context.Context
	sys    System
	rep    *report
	name   string
	jobs   []*job
	done   int
	all    int
	ended  bool
	early  []Line
	inputs map[string]int
	times  map[int][]string

	watching *watching
	owed     *Watch
	lost     map[*Watch]bool
	needed   map[*Watch]bool
	seen     map[*Watch]map[string]string
	still    []*Watch
	listed   map[string]bool
}

func Run(ctx context.Context, sys System) int {
	r := &runner{ctx: ctx, sys: sys, rep: &report{}, lost: map[*Watch]bool{}, needed: map[*Watch]bool{}, seen: map[*Watch]map[string]string{}, listed: map[string]bool{}}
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
	r.note("%s", textBytes)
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
	r.passOver(j)
	j.reason = "the test stopped to protect the cooler"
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
	list, left := gamingDevices(readable(cs))
	all := r.sys.jobsFrom(list)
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
	if err := r.askNames(); err != nil {
		return err
	}
	r.running()
	colors := 0
	for _, j := range r.jobs {
		if j.dev.Watch != nil {
			r.see(j.dev.Watch, cs)
		}
		if j.color {
			colors++
			r.all += j.dev.steps()
		}
		r.note("Chosen: %s, %s", j.label(), j.kind())
	}
	r.note(textNotChosen, len(all)-len(r.jobs))
	if left > 0 {
		r.note(textOffList, left)
	}
	total := r.all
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
	if names := r.sys.windowsNames(j.group); names != "" {
		r.note(textWindowsName, names)
		if strings.Contains(names, "RzVirt_") {
			r.note("%s", textRazerName)
		}
	}
	r.note("What Windows lists for it (nothing is sent for this):")
	for _, c := range j.group {
		r.listed[c.Path] = true
		for _, l := range collectionLines(c) {
			r.note("%s", l)
		}
	}
	for _, l := range r.windowsLightingLines(j) {
		r.note("%s", l)
	}
	r.alsoRunning(j)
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
	if j.over = final || !errors.Is(err, errAside); j.over {
		r.passOver(j)
	}
	goesOn := err == nil || errors.Is(err, errGivenUp)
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
		j.reason = "the test stopped to protect the cooler"
		if err := r.startAgain(j.dev.Watch, true); err != nil {
			return false, err
		}
	case errors.Is(err, errGivenUp):
		j.reason = "the device refused two commands in a row"
		r.both(fmt.Sprintf(textGivenUp, j.name, j.whatOf(max(j.next-1, 0))))
	case errors.Is(err, errUnknown):
		j.reason = "the answer was unexpected"
		r.both(fmt.Sprintf(textUnknown, j.name))
		r.note("Cause: %s", r.outside(err.Error()))
	default:
		return false, err
	}
	return false, r.wayBack(j, goesOn)
}

func (r *runner) pass(j *job) error {
	if err := r.checkWatched(true); err != nil {
		return err
	}
	if err := r.connect(j); err != nil {
		return err
	}
	j.reason = ""
	if !j.selected && slices.ContainsFunc(j.dev.Zones, func(z Zone) bool { return z.Connector != "" }) {
		if err := r.connections(j); err != nil {
			return err
		}
	}
	for ; j.next < len(j.dev.Zones); r.advance(j) {
		if j.dev.AskStrips && j.dev.Zones[j.next].Strip && !j.selected {
			if err := r.strips(j); err != nil {
				return err
			}
		}
		if j.skipped(j.next) {
			continue
		}
		err := r.zone(j)
		var refused *DeviceError
		if errors.As(err, &refused) {
			if err := r.reopen(j); err != nil {
				return err
			}
			err = r.zone(j)
		}
		if err == nil {
			if err := r.askConnected(j, j.dev.Zones[j.next]); err != nil {
				return err
			}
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
	if !j.dev.ReadOnly || j.answers == nil {
		j.answers = Answers{}
	}
	for _, rd := range j.dev.Reads {
		if j.dev.ReadOnly {
			if _, read := j.answers[rd.Name]; read {
				continue
			}
		}
		if err := r.stopAsked(); err != nil {
			return err
		}
		r.note("Read: %s", rd.Name)
		if !j.gate.offers(rd) {
			r.note("%s", textNotOfferedRead)
			continue
		}
		if r.rep.err != nil {
			return r.rep.err
		}
		a, err := j.gate.read(rd)
		var unexpected *unexpectedAnswer
		if errors.As(err, &unexpected) {
			if rd.Needed {
				return fmt.Errorf("%w: %w", errUnknown, err)
			}
			continue
		}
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
		j.answers[rd.Name] = a.Bytes()
		for _, f := range rd.facts(a) {
			r.note("%s", r.outside(f))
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
	delete(j.brief, j.next)
	j.results[j.next] = textNotTested
	if z.EachColor {
		return r.zoneColors(j, z)
	}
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
		return r.secondForm(j, z, "")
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
		if err := r.secondForm(j, z, first); err != nil {
			return err
		}
	} else {
		r.sayDark(j)
	}
	j.second = true
	return nil
}

func (r *runner) secondForm(j *job, z Zone, first string) error {
	j.results[j.next] = textNotTested
	err := r.showZone(j, z)
	second := j.results[j.next]
	if err != nil && second == textNotTested {
		j.results[j.next] = cmp.Or(first, textNotTested)
		return err
	}
	if err == nil {
		r.sayDark(j)
	}
	if first == "" {
		j.results[j.next] = fmt.Sprintf(textSecondForm, second)
		return err
	}
	j.works = err == nil && !r.sys.Dry && !strings.HasPrefix(second, textAnswerNone)
	j.results[j.next] = fmt.Sprintf(textBothForms, first, second)
	return err
}

func (r *runner) sayDark(j *job) {
	if strings.HasPrefix(j.results[j.next], textNoneTyped) {
		r.say(textDarkPart)
	}
}

func (r *runner) step(show int) int { return r.done + show + 1 }

func (r *runner) advance(j *job) {
	r.done += len(j.dev.Zones[j.next].Shows)
	j.next++
}

func (r *runner) passOver(j *job) {
	if !j.passed {
		j.passed = true
		r.done += stepsOf(j.dev.Zones[j.next:])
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
		line := fmt.Sprintf(textStep, r.step(k), r.all, z.Name, s.Color)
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
	if z.AllZones {
		r.note("%s Question: %s", r.clock(), textAllLights)
		words, err := r.words(textAllLights)
		if err != nil {
			return false, err
		}
		j.results[j.next] = words
		r.note("%s Answer: %s", r.clock(), words)
		return false, nil
	}
	result, again, err := r.ask(z)
	if err != nil || again {
		return again, err
	}
	j.results[j.next] = result
	if strings.HasPrefix(result, textAnswerOther) {
		return false, r.oneByOne(j, z, strings.TrimPrefix(result, textAnswerOther))
	}
	return false, nil
}

func (r *runner) oneByOne(j *job, z Zone, photo string) error {
	var colors []string
	seen := func(end string) {
		s := textAnswerOther
		if len(colors) > 0 {
			s += ": " + strings.Join(colors, ", ")
		}
		j.results[j.next] = s + end + photo
	}
	seen("; " + textNotFinished)
	for k, s := range z.Shows {
		line := fmt.Sprintf(textStep, r.step(k), r.all, z.Name, s.Color)
		r.say("")
		r.say(line)
		r.note("")
		r.note("%s %s", r.clock(), line)
		if err := r.show(j, s); err != nil {
			return err
		}
		if s.Color == Off {
			continue
		}
		a, err := r.question(colorQuestion(z.Name, s.Color))
		if err != nil {
			return err
		}
		colors = append(colors, a.Result)
		seen("; " + textNotFinished)
	}
	seen("")
	return nil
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
		if _, err := r.send(j, j.dev.Start); err != nil {
			return err
		}
		j.started = true
	}
	reached, err := r.send(j, s.Packets)
	j.touched[j.next] = j.touched[j.next] || reached
	if err != nil {
		return err
	}
	j.refused, j.shown[j.next] = 0, true
	return nil
}

func (r *runner) send(j *job, packets []Packet) (reached bool, err error) {
	for _, p := range packets {
		if r.rep.err != nil {
			return reached, r.rep.err
		}
		if err := r.stopAsked(); err != nil {
			return reached, err
		}
		err := j.gate.send(p)
		var refused *DeviceError
		if err == nil || errors.As(err, &refused) {
			reached, j.changed = true, true
		}
		if err != nil {
			return reached, err
		}
	}
	return reached, nil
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
		textAnswerMore, textAnswerOther, textAnswerSome, textAnswerNone, textAnswerElse,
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
		more := map[string]string{textAnswerMore: textWhichLights, textAnswerSome: textWhichLights, textAnswerElse: textDescribe}[result]
		if more != "" {
			words, err := r.words(more)
			if err != nil {
				return "", false, err
			}
			result += ": " + words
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
		if w := r.sys.words(l); w != "" {
			return w, nil
		}
	}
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
		r.wayBack(j, false)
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
	r.detailsByStep()
	if r.sys.Dry {
		if err != nil {
			return 1
		}
		return 0
	}
	if r.rep.err == nil {
		r.note("")
		r.prependSummary()
		if r.rep.err == nil {
			r.note("%s", textEnd)
		}
	}
	r.rep.close()
	r.say("")
	if r.rep.err != nil {
		r.say(fmt.Sprintf(textCutReport, r.name, r.outside(testtool.Plain(r.rep.cause))))
	} else {
		r.say(fmt.Sprintf(textReport, r.name))
	}
	if len(r.jobs) > 0 && !r.ended {
		r.offerPage()
	}
	r.waitToClose()
	if err != nil || r.rep.err != nil {
		return 1
	}
	return 0
}

func (r *runner) detailsByStep() {
	if len(r.jobs) == 0 {
		return
	}
	r.note("")
	r.note("Results by step")
	for _, j := range r.jobs {
		if !j.color {
			_, step := j.outcome()
			r.note("%s: %s", j.label(), step)
			continue
		}
		r.note("%s:", j.label())
		for i, z := range j.dev.Zones {
			result := j.result(i)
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

func (r *runner) stopAsked() error {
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
		r.early = append(r.early, l)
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
	if len(r.early) > 0 {
		l := r.early[0]
		r.early = r.early[1:]
		return l, nil
	}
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
	if e.refused != nil {
		r.note(textLeftOut, r.clock(), e.kind, answer.Count(e.size), e.refused)
		return
	}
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
	at := r.clock()
	line := fmt.Sprintf("%s %s %s report", at, what, e.kind)
	if e.key != "" {
		id, seen := r.inputs[e.key]
		if !seen {
			id = len(r.inputs) + 1
			r.inputs[e.key] = id
		}
		r.times[id] = append(r.times[id], at)
		if seen {
			return
		}
		line = fmt.Sprintf("%s Input report %d, %s %s report", at, id, what, e.kind)
	}
	if e.size > 0 {
		line += " " + e.hex()
	}
	if e.others > 0 {
		line += fmt.Sprintf(" (%d other reports came in, left out)", e.others)
	}
	if e.err != nil {
		line += " (failed: " + r.outside(testtool.Plain(e.err)) + ")"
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
