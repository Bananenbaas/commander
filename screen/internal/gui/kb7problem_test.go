// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/sentence"
)

// reloadAdvice is what to do when Commander can't use the KB7 because of an
// error, as the notification says it (failedAdvice in cmd/commander).
const reloadAdvice = "Fix the error, then right-click Commander's icon in the system tray and select Reload configuration."

// TestKB7ProblemNotice keeps the notice on the KB7's page while the KB7's
// row in the sidebar has the warning triangle: in the form of the notice
// about a device's service, under the page's tabs and so on every tab, made
// by one function that takes the device, and with no live region of its
// own, as the sidebar's status line announces the state.
func TestKB7ProblemNotice(t *testing.T) {
	if got := literals(t, "app.js", reloadAdvice); got != 1 {
		t.Errorf("app.js has the text %q %d times, want 1", reloadAdvice, got)
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	inOrder(t, "kb7Page", sidebarFunc(t, js, "kb7Page"), []string{
		"out.push(bar);",
		`var problem = problemNotice("kb7", kb7Problem());`,
		"out.push(problem);",
		"var panel;",
	})
	notice := sidebarFunc(t, js, "problemNotice")
	inOrder(t, "problemNotice", notice, []string{
		"if (!lines.length) {\n      return null;\n    }",
		`var box = el("div", "card mpservice mpservicewarn mpproblem");`,
		`var mark = el("span", "nav-mark alert");`,
		`mark.setAttribute("aria-hidden", "true");`,
		`mark.appendChild(triangleMark("problem-" + id));`,
		`var line = el("p", "pline");`,
		`text.split(/(?<=\.) /).forEach(function (s) {`,
		`line.appendChild(el("span", "mpservicesent", s));`,
		"box.appendChild(mark);",
		"box.appendChild(line);",
	})
	for _, bad := range []string{"aria-live", "role", "pulse", `el("button"`} {
		if strings.Contains(notice, bad) {
			t.Errorf("problemNotice has %s", bad)
		}
	}
	// The sentences are the window's own, from the same facts as the
	// sidebar's mark; the notice has no text of its own.
	problem := sidebarFunc(t, js, "kb7Problem")
	for _, want := range []string{
		"var mark = kb7Mark();",
		`if (mark.kind !== "alert") {`,
		"if (st.failed || unplug) {",
		`var reason = oneSentence(str(st.error)) || capitalFirst(deviceName("kb7")) + ERROR;`,
		"return [reason, unplug || RELOAD_ADVICE];",
		`if (kb.waiting === "replug") {`,
		`return [noAnswerText("kb7")].concat(replugHelp("kb7"));`,
		"return mark.lines;",
	} {
		if !strings.Contains(problem, want) {
			t.Errorf("kb7Problem lacks %s", want)
		}
	}
	for _, lit := range jsStrings(t, "app.js", problem+notice) {
		// The space between two sentences is no text.
		if isText(lit) && lit != " " {
			t.Errorf("the problem notice says %q, which is not a text of the window", lit)
		}
	}
	// The same card as the notice about a device's service.
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	if !strings.Contains(css, ".mpwork > .mpservice,\n.dpage > .tabpanel > .mpservice,\n.section > .mpservice,\n.mpproblem {\n  display: flex;") {
		t.Error("app.css does not give the problem notice the service notice's card")
	}
	if regexp.MustCompile(`\.mpproblem[^{]*\{[^}]*(animation|#[0-9a-fA-F]{3})`).MatchString(css) {
		t.Error("app.css gives the problem notice motion or a color of its own")
	}
}

// kb7ProblemCase is a state of the KB7 and the sentences its page shows
// for it.
type kb7ProblemCase struct {
	Name  string          `json:"name"`
	State json.RawMessage `json:"state"`
	Want  []string        `json:"want"`
}

// TestKB7ProblemSentences runs kb7Problem with node, with the functions of
// app.js it builds on, for each state the KB7's row can be in: the
// sentences for each state with the warning triangle, and none for a KB7
// that is fine, not connected, stopped, at rest or being written to.
func TestKB7ProblemSentences(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	var src strings.Builder
	src.WriteString("var app = { state: null };\n")
	for _, name := range []string{"WORD", "ERROR", "NOT_RESPONDING", "NOT_IN_USE", "RELOAD_ADVICE"} {
		v := regexp.MustCompile(`(?s)\n  var ` + name + ` = (\{.*?\n  \}|[^\n]*);\n`).FindString(js)
		if v == "" {
			t.Fatalf("app.js has no var %s", name)
		}
		src.WriteString(v)
	}
	for _, name := range []string{
		"str", "capital", "startsWithGivenName", "capitalFirst", "oneSentence", "keyboard", "device", "moduleOf",
		"naming", "deviceName", "deviceInSentence", "deviceAtStart", "devicePossessive",
		"noAnswerText", "replugHelp", "refusedLines", "unanswered", "refusedMark", "kb7Mark", "kb7Problem",
	} {
		src.WriteString(sidebarFunc(t, js, name))
	}
	kb7 := func(name string, renamed bool) string {
		r := "false"
		if renamed {
			r = "true"
		}
		return `"devices": [{"id": "kb7", "name": "` + name + `", "known": true, "renamed": ` + r + `}], "modules": [{"id": "kb7", "name": "` + name + `", "renamed": ` + r + `}]`
	}
	product, given := kb7("KB7", false), kb7("my board", true)
	refused := func(entry string, refusal string) string {
		return strings.Replace(entry, `"known": true`, `"known": true, `+refusal, 1)
	}
	cases := []kb7ProblemCase{
		{"fine", json.RawMessage(`{"phase": "running", "status": "Desktop", "keyboard": {"connected": true}, ` + product + `}`), []string{}},
		{"not connected", json.RawMessage(`{"phase": "running", "status": "KB7 not connected", "keyboard": {"waiting": "keyboard"}, ` + product + `}`), []string{}},
		{"stopped", json.RawMessage(`{"phase": "stopped", "status": "Stopped", "keyboard": {}, ` + product + `}`), []string{}},
		{"at rest", json.RawMessage(`{"phase": "resting", "status": "KB7 on default settings", "keyboard": {"rest": true}, ` + product + `}`), []string{}},
		{"writing", json.RawMessage(`{"phase": "applying", "status": "Saving to the KB7", "keyboard": {}, ` + product + `}`), []string{}},
		{"not responding", json.RawMessage(`{"phase": "running", "status": "KB7 not responding", "keyboard": {"waiting": "replug"}, ` + product + `}`), []string{
			"The KB7 isn't responding.",
			"Close the menu on the KB7's screen.",
			"If that doesn't help, unplug the KB7 and plug it back in.",
		}},
		{"not responding, renamed", json.RawMessage(`{"phase": "running", "status": "my board not responding", "keyboard": {"waiting": "replug"}, ` + given + `}`), []string{
			"My board isn't responding.",
			"Close the menu on my board's screen.",
			"If that doesn't help, unplug my board and plug it back in.",
		}},
		{"error", json.RawMessage(`{"phase": "failed", "failed": true, "status": "KB7 error", "error": "bad layout.", "keyboard": {}, ` + product + `}`), []string{
			"Bad layout.", reloadAdvice,
		}},
		{"error without a reason", json.RawMessage(`{"phase": "failed", "failed": true, "status": "KB7 error", "error": "", "keyboard": {}, ` + product + `}`), []string{
			"KB7 error", reloadAdvice,
		}},
		{"error without a reason, renamed", json.RawMessage(`{"phase": "failed", "failed": true, "status": "my board error", "error": "", "keyboard": {}, ` + given + `}`), []string{
			"My board error", reloadAdvice,
		}},
		{"error not yet a sentence", json.RawMessage(`{"phase": "failed", "failed": true, "status": "KB7 error", "error": "could not open the KB7: access is denied", "keyboard": {}, ` + product + `}`), []string{
			"Could not open the KB7: access is denied.", reloadAdvice,
		}},
		{"error the folder banner says", json.RawMessage(`{"phase": "failed", "failed": true, "status": "KB7 error", "error": "desktop.toml: line 3: bad key", "loadError": "desktop.toml: line 3: bad key", "keyboard": {}, ` + product + `}`), []string{}},
		{"error that unplugging solves", json.RawMessage(`{"phase": "failed", "failed": true, "status": "KB7 error", "error": "Upload stopped.", "keyboard": {"unplug": "Unplug the KB7 and plug it back in."}, ` + product + `}`), []string{
			"Upload stopped.", "Unplug the KB7 and plug it back in.",
		}},
		{"error that unplugging solves, loop running", json.RawMessage(`{"phase": "running", "status": "Desktop", "error": "Upload stopped.", "loadError": "x", "keyboard": {"connected": true, "unplug": "Unplug the KB7 and plug it back in."}, ` + product + `}`), []string{
			"Upload stopped.", "Unplug the KB7 and plug it back in.",
		}},
		{"firmware", json.RawMessage(`{"phase": "running", "status": "KB7 not in use by Commander", "keyboard": {"waiting": "firmware"}, ` + refused(product, `"refused": ["One.", "Two."]`) + `}`), []string{
			"One.", "Two.",
		}},
		{"a part is missing", json.RawMessage(`{"phase": "running", "status": "KB7 not responding", "keyboard": {"waiting": "incomplete"}, ` + refused(product, `"unanswered": true, "refused": ["One.", "Two."]`) + `}`), []string{
			"One.", "Two.",
		}},
		{"Swarm II", json.RawMessage(`{"phase": "running", "status": "Waiting for Swarm II to close", "keyboard": {"waiting": "Swarm II"}, ` + product + `}`), []string{
			"Waiting for Swarm II to close",
		}},
		{"another program", json.RawMessage(`{"phase": "running", "status": "Waiting for iCUE", "keyboard": {"waiting": "iCUE"}, ` + product + `}`), []string{
			"Waiting for iCUE",
		}},
	}
	in, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	src.WriteString("var cases = " + string(in) + ";\n")
	src.WriteString("console.log(JSON.stringify(cases.map(function (c) { app.state = c.state; return kb7Problem(); })));\n")
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(src.String())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kb7Problem: %v\n%s", err, out)
	}
	var got [][]string
	if err := json.Unmarshal(out, &got); err != nil || len(got) != len(cases) {
		t.Fatalf("kb7Problem gave %s (%v)", out, err)
	}
	for i, c := range cases {
		if !slices.Equal(got[i], c.Want) {
			t.Errorf("%s: the page says %q, want %q", c.Name, got[i], c.Want)
		}
	}
}

func TestTextsForARefusedDevice(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	src := "var app = { state: null };\n"
	for _, name := range []string{
		"str", "capitalFirst", "keyboard", "device", "moduleOf", "naming", "deviceName", "deviceInSentence", "deviceAtStart", "devicePossessive",
		"refusedLines", "unanswered", "refusedAdvice", "replugHelp", "saveFailAdvice", "againAdvice", "owedLine", "savedLaterText",
	} {
		src += sidebarFunc(t, js, name)
	}
	src += `
console.log(JSON.stringify([{}, { refused: ["One.", "Two."] }, { refused: ["One.", "Two."], unanswered: true }, { refused: ["One."], held: true }].map(function (d) {
  d.id = "kb7";
  d.name = "KB7";
  app.state = { devices: [d], modules: [{ id: "kb7", name: "KB7" }], keyboard: {} };
  return [owedLine("kb7"), savedLaterText("kb7"), saveFailAdvice(), againAdvice({})];
})));
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var got [][]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%s (%v)", out, err)
	}
	const (
		owed  = "The KB7 doesn't have your changes yet. It will get them when it responds again."
		later = "Saved. The KB7 will get your changes when you connect it."
		help  = "Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in."
	)
	for i, want := range [][]string{
		{owed, later, help, help},
		{"The KB7 doesn't have your changes yet.", "Saved.", "", ""},
		{owed, "Saved.", "Two.", "Two."},
		{owed, later, help, help},
	} {
		if !slices.Equal(got[i], want) {
			t.Errorf("case %d: %q, want %q", i, got[i], want)
		}
	}
}

// TestOneSentenceMatchesTheNotification runs the window's oneSentence with
// node on the reasons below and checks that it gives, byte for byte, what
// sentence.One in Go gives the notification for them.
func TestOneSentenceMatchesTheNotification(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	in := []string{
		"", "   ", "bad layout", "bad layout.", "bad layout!", "bad layout?", "bad layout:", "bad layout;", "bad layout,",
		" bad layout :; ", "bad , :", `C:\x\layout.toml: line 3`, "kb7screen run is running", "saveSettings failed",
		`"Elite" is taken`, "3 buttons are bad", "could not open the KB7: access is denied", "error: bad",
		"error:: bad", "\u00e9clair broke", "\u00df is odd", "Upload stopped.", "The KB7 isn't responding.",
		"profile 2: write stream: gone", "x", "\U0001F3AE pad broke",
	}
	want := make([]string, len(in))
	for i, s := range in {
		want[i] = sentence.One(s)
	}
	args, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	src := sidebarFunc(t, js, "capitalFirst") + sidebarFunc(t, js, "oneSentence") +
		"console.log(JSON.stringify(" + string(args) + ".map(oneSentence)));\n"
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oneSentence: %v\n%s", err, out)
	}
	var got []string
	if err := json.Unmarshal(out, &got); err != nil || len(got) != len(in) {
		t.Fatalf("oneSentence gave %s (%v)", out, err)
	}
	for i := range in {
		if got[i] != want[i] {
			t.Errorf("oneSentence(%q) = %q, sentence.One gives %q", in[i], got[i], want[i])
		}
	}
}
