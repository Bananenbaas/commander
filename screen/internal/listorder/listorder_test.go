// SPDX-License-Identifier: GPL-2.0-or-later

package listorder

import (
	"reflect"
	"strings"
	"testing"
)

func words(s string) []string { return strings.Fields(s) }

func TestSorted(t *testing.T) {
	for name, c := range map[string]struct{ items, saved, want string }{
		"nothing saved":                    {"a b c", "", "a b c"},
		"every item has a place":           {"a b c", "c a b", "c a b"},
		"items without a place come after": {"a b c d", "d b", "d b a c"},
		"ids that are not there":           {"a b c", "gone c other a", "c a b"},
		"an id that is saved twice":        {"a b c", "c a c b a", "c a b"},
		"nothing to sort":                  {"", "a b", ""},
	} {
		items := words(c.items)
		got := Sorted(items, func(s string) string { return s }, words(c.saved))
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if strings.Join(items, " ") != c.items {
			t.Errorf("%s: the list that was given became %q", name, items)
		}
	}
}

func TestPlaced(t *testing.T) {
	for name, c := range map[string]struct{ saved, all, shown, want string }{
		"the first time":                 {"", "a b c", "b a c", "b a c"},
		"again":                          {"b a c", "a b c", "b c a", "b c a"},
		"one that is not shown stays":    {"", "a b c d", "a d b", "a d c b"},
		"one that is gone keeps a place": {"a gone b c", "a b c", "c a b", "c gone a b"},
		"new ones after the saved ones":  {"b a", "a b c d", "b a d c", "b a d c"},
		"ids nobody knows":               {"a b", "a b", "b evil a", "b a"},
		"ids that come twice":            {"a a b", "a b b", "b b a", "b a"},
		"only some of them":              {"", "a b c", "c", "a b c"},
	} {
		if got := Placed(words(c.saved), words(c.all), words(c.shown)); !reflect.DeepEqual(got, words(c.want)) {
			t.Errorf("%s: %q, want %q", name, got, words(c.want))
		}
	}
}
