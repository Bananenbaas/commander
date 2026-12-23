// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"reflect"
	"regexp"
	"slices"
	"strconv"

	"github.com/BurntSushi/toml"
)

var pathKeys = []string{"symbol", "picture", "font", "lock_picture", "default"}

var pathValue = regexp.MustCompile(`((?:^|[\s,{\x{FEFF}])(symbol|picture|font|lock_picture|default)[ \t]*=[ \t]*)("(?:[^"\\\r\n]|\\.)*"|'[^'\r\n]*')`)

func retarget(data []byte, to func(key, value string) string) []byte {
	var before map[string]any
	if toml.Unmarshal(data, &before) != nil {
		return data
	}
	out := pathValue.ReplaceAllFunc(data, func(m []byte) []byte {
		p := pathValue.FindSubmatch(m)
		var v struct{ V string }
		if toml.Unmarshal(append([]byte("V = "), p[3]...), &v) != nil {
			return m
		}
		now := to(string(p[2]), v.V)
		if now == v.V {
			return m
		}
		return append(slices.Clone(p[1]), strconv.Quote(now)...)
	})
	var after map[string]any
	if toml.Unmarshal(out, &after) != nil || !reflect.DeepEqual(mapPaths(before, to), any(after)) {
		return data
	}
	return out
}

func mapPaths(v any, to func(key, value string) string) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			if s, ok := e.(string); ok && slices.Contains(pathKeys, k) {
				out[k] = to(k, s)
			} else {
				out[k] = mapPaths(e, to)
			}
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(v))
		for i, e := range v {
			out[i] = mapPaths(e, to).(map[string]any)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = mapPaths(e, to)
		}
		return out
	}
	return v
}

func namedIn(data []byte) []string {
	var v map[string]any
	if toml.Unmarshal(data, &v) == nil {
		return slices.Compact(pathsIn(data))
	}
	var out []string
	for _, m := range pathValue.FindAllSubmatch(data, -1) {
		var v struct{ V string }
		if string(m[2]) != "default" && toml.Unmarshal(append([]byte("V = "), m[3]...), &v) == nil {
			out = append(out, v.V)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
