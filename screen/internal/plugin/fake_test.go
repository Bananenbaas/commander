// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The tests start the test binary itself as the plugin: with fakeEnv set it
// runs fakePlugin instead of the tests. Its first argument says how it
// behaves:
//
//   - "normal": waits for Commander's hello, answers with its own, a value
//     with a color, a value with a picture, a signal on and a log line,
//     then logs every message it gets ("got pressed shields kb7/x/1.0",
//     "got action gear"). The actions "set" (shields to 50), "off" (the
//     signal off), "outside" (a picture outside its folder), "bad" (a line
//     that is not JSON), "long" (a line over MaxLine), "unknown" (an
//     unknown message, twice) and "exit" (it exits with 3) test the rest.
//     It ends when its input is closed.
//   - "crash": its hello, then it exits with 1.
//   - "nohello": exits with 1 at once.
//   - "quit": exits with 0 at once.
//   - "oldproto": a hello of protocol 99, "garbage": a line that is not
//     JSON, "longline": a line over MaxLine; each then reads one line and
//     exits with 0.
//   - "noisy": its hello, 10000 lines on standard error, then it exits with 0.
//   - "deaf": its hello, then it never ends by itself.
const fakeEnv = "COMMANDER_FAKE_PLUGIN"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		os.Exit(fakePlugin(os.Args[1:]))
	}
	os.Setenv(fakeEnv, "1") // inherited by the plugins the tests start
	os.Exit(m.Run())
}

func say(w io.Writer, v any) {
	b, _ := json.Marshal(v)
	fmt.Fprintf(w, "%s\n", b)
}

func fakePlugin(args []string) int {
	mode := "normal"
	if len(args) > 0 {
		mode = args[0]
	}
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	hello := map[string]any{"hello": map[string]any{
		"protocol": 1,
		"values":   []map[string]string{{"id": "shields", "name": "Shields"}, {"id": "pic", "name": "Picture"}},
		"actions":  []map[string]string{{"id": "gear", "name": "Landing gear"}, {"id": "set"}},
		"signals":  []map[string]string{{"id": "shields_low", "name": "Shields low"}},
	}}
	switch mode {
	case "nohello":
		return 1
	case "quit":
		return 0
	case "oldproto":
		say(out, map[string]any{"hello": map[string]any{"protocol": 99}})
		out.Flush()
		bufio.NewScanner(os.Stdin).Scan()
		return 0
	case "garbage":
		fmt.Fprintln(out, "this is not JSON")
		out.Flush()
		bufio.NewScanner(os.Stdin).Scan()
		return 0
	case "longline":
		fmt.Fprintf(out, "{\"log\": \"%s\"}\n", strings.Repeat("x", MaxLine))
		out.Flush()
		bufio.NewScanner(os.Stdin).Scan()
		return 0
	case "crash":
		say(out, hello)
		out.Flush()
		return 1
	case "noisy":
		say(out, hello)
		out.Flush()
		for i := 0; i < 10000; i++ {
			fmt.Fprintf(os.Stderr, "noise %d\n", i)
		}
		return 0
	case "longerr":
		say(out, hello)
		out.Flush()
		fmt.Fprintf(os.Stderr, "%s\n", strings.Repeat("x", MaxLine+10))
		for i := 0; i < 50; i++ {
			fmt.Fprintf(os.Stderr, "after %d\n", i)
		}
		return 0
	case "deaf":
		say(out, hello)
		out.Flush()
		for {
			time.Sleep(time.Hour)
		}
	}
	in := bufio.NewScanner(os.Stdin)
	if !in.Scan() || !strings.Contains(in.Text(), `"hello"`) {
		return 2
	}
	say(out, hello)
	say(out, map[string]any{"value": map[string]any{"id": "shields", "text": "74", "color": "#ff3030"}})
	say(out, map[string]any{"value": map[string]any{"id": "pic", "picture": "pic.png"}})
	say(out, map[string]any{"signal": map[string]any{"id": "shields_low", "on": true}})
	say(out, map[string]any{"log": "ready"})
	out.Flush()
	for in.Scan() {
		var msg map[string]map[string]string
		if err := json.Unmarshal(in.Bytes(), &msg); err != nil {
			say(out, map[string]any{"log": "got something odd"})
			out.Flush()
			continue
		}
		for kind, body := range msg {
			switch kind {
			case "pressed", "released":
				say(out, map[string]any{"log": "got " + kind + " " + body["value"] + " " + body["button"]})
			case "action":
				switch body["id"] {
				case "set":
					say(out, map[string]any{"value": map[string]any{"id": "shields", "text": "50"}})
				case "off":
					say(out, map[string]any{"signal": map[string]any{"id": "shields_low", "on": false}})
				case "outside":
					say(out, map[string]any{"value": map[string]any{"id": "pic", "picture": "../outside.png"}})
				case "bad":
					fmt.Fprintln(out, "this is not JSON")
				case "long":
					fmt.Fprintf(out, "{\"log\": \"%s\"}\n", strings.Repeat("x", MaxLine))
				case "unknown":
					say(out, map[string]any{"wave": "hi"})
					say(out, map[string]any{"wave": "hi"})
				case "exit":
					out.Flush()
					return 3
				}
				say(out, map[string]any{"log": "got action " + body["id"]})
			}
		}
		out.Flush()
	}
	return 0
}

var errAsked = errors.New("the question came")

func setOn(m *Manager, on, answer bool) error {
	q, err := m.SetOn("fake", on, "")
	if q != nil && answer {
		q, err = m.SetOn("fake", on, q.Files)
	}
	if q != nil {
		return errAsked
	}
	return err
}

// fakeDir makes a configuration folder with the plugin "fake" in mode,
// its program a copy of the test binary, and a picture next to it and one
// outside it. on switches it on in the settings, as answered.
func fakeDir(t *testing.T, mode string, on bool) string {
	t.Helper()
	dir := t.TempDir()
	pdir := filepath.Join(dir, Folder, "fake")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	prog := "fake.exe"
	if err := os.Link(self, filepath.Join(pdir, prog)); err != nil {
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pdir, prog), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := fmt.Sprintf("name = \"Fake game\"\nprogram = %q\nargs = [%q]\n", prog, mode)
	if err := os.WriteFile(filepath.Join(pdir, ManifestFile), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join(pdir, "pic.png"), filepath.Join(dir, Folder, "outside.png")} {
		if err := os.WriteFile(p, []byte("png"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if on {
		if err := SaveSettings(dir, map[string]Entry{"fake": {On: true, Asked: true}}); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
