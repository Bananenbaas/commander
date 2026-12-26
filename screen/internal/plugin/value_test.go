// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/bridge"
)

func liveValue(t *testing.T, m *Manager, id string) string {
	t.Helper()
	v, ok := m.Values("lim")[id]
	if !ok {
		return "nothing"
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNumberWithAValue(t *testing.T) {
	for name, tt := range map[string]struct{ sent, want, log string }{
		"as today":              {`"text":"74","color":"#ff3030"`, `{"text":"74","color":"#ff3030"}`, ""},
		"everything":            {`"text":"163 m/s","number":163,"unit":"m/s","min":0,"max":1200`, `{"text":"163 m/s","number":163,"unit":"m/s","min":0,"max":1200}`, ""},
		"zero":                  {`"text":"0","number":0`, `{"text":"0","number":0}`, ""},
		"outside its limits":    {`"text":"9","number":9,"min":0,"max":5`, `{"text":"9","number":9,"min":0,"max":5}`, ""},
		"only a maximum":        {`"text":"9","number":9,"max":5`, `{"text":"9","number":9,"max":5}`, ""},
		"no number":             {`"text":"","number":null,"unit":"m","min":0,"max":5`, `{"text":""}`, ""},
		"a number in a text":    {`"text":"163","number":"163"`, `{"text":"163"}`, `"number" is not a number from -1e15 to 1e15`},
		"a number too large":    {`"text":"a","number":1e999`, `{"text":"a"}`, `"number" is not a number from -1e15 to 1e15`},
		"a number out of range": {`"text":"a","number":1.1e15`, `{"text":"a"}`, `"number" is not a number from -1e15 to 1e15`},
		"a unit too long":       {`"text":"a","number":1,"unit":"` + strings.Repeat("m", 17) + `"`, `{"text":"a","number":1}`, `"unit" is longer than 16 characters`},
		"a unit of 60,000":      {`"text":"a","number":1,"unit":"` + strings.Repeat("m", 60000) + `"`, `{"text":"a","number":1}`, `"unit" is longer than 16 characters`},
		"min above max":         {`"text":"a","number":1,"min":5,"max":1`, `{"text":"a","number":1}`, `"min" is not below "max"`},
		"min is max":            {`"text":"a","number":1,"min":5,"max":5`, `{"text":"a","number":1}`, `"min" is not below "max"`},
		"a min of a wrong type": {`"text":"a","number":1,"min":true,"max":5`, `{"text":"a","number":1,"max":5}`, `"min" is not a number from -1e15 to 1e15`},
		"a color of wrong type": {`"text":"a","color":5`, `{"text":"a"}`, `"color" is not a text`},
		"a field nobody knows":  {`"text":"a","size":5`, `{"text":"a"}`, `"size" is not a field of a value`},
	} {
		t.Run(name, func(t *testing.T) {
			m, p, lg := helloPlug(t)
			handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"v"}]}}`)
			handled(t, m, p, `{"value":{"id":"v",`+tt.sent+`}}`)
			if got := liveValue(t, m, "v"); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if tt.log == "" && len(problems(lg)) != 0 || tt.log != "" && (lg.count(tt.log) != 1 || len(problems(lg)) != 1) {
				t.Errorf("logged %.300q, want %q", problems(lg), tt.log)
			}
		})
	}
}

func TestAValueReplacesTheWholeOldOne(t *testing.T) {
	m, p, _ := helloPlug(t)
	handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"v"}]}}`)
	handled(t, m, p, `{"value":{"id":"v","text":"a","number":1,"unit":"m","min":0,"max":5}}`)
	handled(t, m, p, `{"value":{"id":"v","text":"a","number":1}}`)
	if got, want := liveValue(t, m, "v"), `{"text":"a","number":1}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	handled(t, m, p, `{"value":{"id":"v","number":2}}`)
	if got, want := liveValue(t, m, "v"), `{"text":"a","number":1}`; got != want {
		t.Errorf("after a number without a text %s, want %s", got, want)
	}
}

func TestTheLargestValuesOfAPluginFitInALineToTheWindow(t *testing.T) {
	m, p, _ := helloPlug(t)
	var ids []string
	for i := range maxOffers {
		ids = append(ids, fmt.Sprintf("%0*d", action.MaxIDLen, i))
	}
	symbol := strings.Repeat("s", action.MaxIDLen)
	putFile(t, filepath.Join(p.man.Dir, "symbols", symbol+".png"), iconPNG(t, 8, 8))
	handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"`+strings.Join(ids, `"},{"id":"`)+`"}]}}`)
	n := -1.2345678901234567e-7
	for _, id := range ids {
		handled(t, m, p, fmt.Sprintf(`{"value":{"id":%q,"text":%q,"symbol":%q,"color":"#ff3030","number":%v,"unit":%q,"min":%v,"max":1.2345678901234567e-7}}`,
			id, strings.Repeat("<", maxText), symbol, n, strings.Repeat("<", maxUnit), n))
	}
	b, err := json.Marshal(m.Values("lim"))
	if err != nil || len(m.Values("lim")) != maxOffers || len(b) > bridge.MaxLine*3/4 {
		t.Errorf("%d values in %d bytes, %v; a line takes %d", len(m.Values("lim")), len(b), err, bridge.MaxLine)
	}
	if got := m.Values("gone"); got == nil || len(got) != 0 {
		t.Errorf("a plugin that is not there: %v", got)
	}
}

func TestAFloodOfValuesReachesTheDevicesCalmly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, p, _ := helloPlug(t)
		handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"v"}]}}`)
		var lists, values atomic.Int32
		m.o.OnChange = func() { lists.Add(1) }
		last := ""
		m.o.OnValues = func() {
			values.Add(1)
			last = m.Values("lim")["v"].Text
		}
		for i := range 10000 {
			handled(t, m, p, fmt.Sprintf(`{"value":{"id":"v","text":"%d"}}`, i))
			time.Sleep(100 * time.Microsecond)
		}
		time.Sleep(time.Second)
		if n := values.Load(); n < 9 || n > 11 {
			t.Errorf("%d notices in one second, want about 10", n)
		}
		if last != "9999" {
			t.Errorf("the last notice came with %q", last)
		}
		if n := lists.Load(); n != 0 {
			t.Errorf("the list of plugins changed %d times", n)
		}
		handled(t, m, p, `{"value":{"id":"v","text":"calm"}}`)
		if n := values.Load(); last != "calm" {
			t.Errorf("a value after a pause waited: %q after %d notices", last, n)
		}
	})
}

func TestNoNoticeOfAValueAfterTheEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, p, _ := helloPlug(t)
		handled(t, m, p, `{"hello":{"protocol":1,"values":[{"id":"v"}]}}`)
		var values atomic.Int32
		m.o.OnValues = func() { values.Add(1) }
		handled(t, m, p, `{"value":{"id":"v","text":"1"}}`)
		handled(t, m, p, `{"value":{"id":"v","text":"2"}}`)
		m.Close()
		time.Sleep(time.Second)
		if n := values.Load(); n != 1 {
			t.Errorf("%d notices, want only the one before the end", n)
		}
	})
}
