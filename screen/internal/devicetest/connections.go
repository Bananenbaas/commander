// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"slices"
	"strings"
)

func (j *job) connectors() []int {
	var out []int
	for i, z := range j.dev.Zones {
		if z.Connector != "" && (z.Fit == nil || z.Fit(z.Shows, j.answers).Skip == "") {
			out = append(out, i)
		}
	}
	return out
}

func (r *runner) connections(j *job) error {
	offered := j.connectors()
	if len(offered) == 0 || j.dev.Known != nil && j.dev.Known(j.answers) {
		j.selected = true
		return nil
	}
	n := len(offered)
	title := fmt.Sprintf(textChannels, n)
	if j.dev.Headers {
		title = textHeaders
		for i, zone := range offered {
			name := j.dev.Zones[zone].Connector
			title += fmt.Sprintf("\n%d  %s%s", i+1, strings.ToUpper(name[:1]), name[1:])
		}
	}
	var chosen []int
	unsure := false
	q := Question{
		Text: title, Prompt: title + "\n" + textConnections, Dry: "all",
		Read: func(line string) Answer {
			switch strings.ToLower(line) {
			case "?", "i don't know", "i dont know", "unknown":
				chosen, unsure = pick("all", n), true
				return Answer{Result: "all (unknown)"}
			case "none":
				return Answer{Result: "none"}
			}
			chosen = pick(line, n)
			if len(chosen) == 0 {
				return Answer{}
			}
			var values []string
			for _, i := range chosen {
				values = append(values, fmt.Sprint(i+1))
			}
			return Answer{Result: strings.Join(values, " ")}
		},
	}
	if _, err := r.question(q); err != nil {
		return err
	}
	j.selected, j.unsure = true, unsure
	for i, zone := range offered {
		z := j.dev.Zones[zone]
		switch {
		case slices.Contains(chosen, i):
		case z.BuiltIn:
			r.note(textNotThere, z.Connector)
		default:
			j.results[zone] = textEmptyChannel
			r.note("%s: %s", z.Name, textEmptyChannel)
		}
	}
	return nil
}

func (r *runner) askConnected(j *job, z Zone) error {
	if !j.unsure || z.Connector == "" || !darkResult(j.results[j.next]) {
		return nil
	}
	text := fmt.Sprintf(textIsConnected, z.Connector)
	r.say("")
	a, err := r.question(Question{
		Text: text, Prompt: text + "\n" + textYesNoUnknown,
		Read: func(line string) Answer {
			switch strings.ToLower(line) {
			case "y", "yes":
				return Answer{Result: textYes}
			case "n", "no":
				return Answer{Result: textNo}
			case "?":
				return Answer{Result: textUnknownCount}
			}
			return Answer{}
		},
	})
	if err != nil {
		return err
	}
	j.results[j.next] += textConnectedIs + a.Result
	return nil
}

func darkResult(result string) bool {
	if _, second, ok := strings.Cut(result, "; "+fmt.Sprintf(textSecondForm, "")); ok {
		result = second
	}
	return strings.HasPrefix(strings.TrimPrefix(result, fmt.Sprintf(textSecondForm, "")), textAnswerNone)
}

func connectedShort(answer string) string {
	switch answer {
	case textYes:
		return " (something is connected to it)"
	case textNo:
		return " (" + textNothingThere + ")"
	}
	return " (the tester doesn't know if something is connected to it)"
}
