// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

type place struct {
	page string
	tabs []string
}

var window = []place{
	{page: "desktop"},
	{page: "game:profiles/space-trader.toml"},
	{page: "game:profiles/deep-dive.toml"},
	{page: "game:profiles/music.toml"},
	{page: "new"},
	{page: "kb7", tabs: []string{"buttons", "lighting", "mixer", "profile", "screen", "advanced"}},
	{page: "g703", tabs: []string{"g703:buttons", "g703:lighting", "g703:pointer", "g703:advanced"}},
	{page: "displaypad", tabs: []string{"displaypad:buttons", "displaypad:screen", "displaypad:advanced"}},
	{page: "motherboard", tabs: []string{"motherboard:lighting"}},
	{page: "settings", tabs: []string{"Settings:general", "Settings:devices", "Settings:games", "Settings:plugins", "Settings:files"}},
	{page: "updates"},
}

var sizes = []struct{ width, height int }{{900, 760}, {1440, 900}, {1920, 1080}}

var themes = []string{"dark", "light"}

func TestEveryPageAndTab(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s %d", theme, size.width), func(t *testing.T) {
				p := openPage(t, screen{width: size.width, height: size.height, theme: theme})
				p.noErrors(t)
				if got := p.shown(); got.Theme != theme || got.Width != size.width {
					t.Fatalf("the window has the theme %s and is %d px wide", got.Theme, got.Width)
				}
				var pages []string
				p.js(`Array.from(document.querySelectorAll("#nav [data-key]")).map(function (n) { return n.dataset.key; })`, &pages)
				want := []string{"nav:help"}
				for _, at := range window {
					want = append(want, "nav:"+at.page)
				}
				if slices.Sort(pages); !slices.Equal(pages, sorted(want)) {
					t.Errorf("the sidebar has %v, want %v", pages, sorted(want))
				}
				for _, at := range window {
					p.run(at.page, func(t *testing.T) { p.visit(t, at) })
				}
			})
		}
	}
}

func TestPageWithOnlyItsTitleShowsNothing(t *testing.T) {
	p := openPage(t, screen{width: 1440, height: 900, theme: "dark"})
	for _, at := range window {
		p.run(at.page, func(t *testing.T) {
			p.click(`#nav [data-key="nav:` + at.page + `"]`)
			p.forward(time.Second)
			if p.shown().Text == "" {
				t.Fatal("nothing shows below the title")
			}
			p.js(`Array.from(document.getElementById("main").children).forEach(function (n) {
				if (!n.matches("h1, .phead")) { n.style.display = "none"; }
			})`, nil)
			if got := p.shown().Text; got != "" {
				t.Errorf("with only its title the page counts as showing %q", got)
			}
			p.js(`Array.from(document.getElementById("main").children).forEach(function (n) { n.style.display = ""; })`, nil)
		})
	}
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func (p *page) run(name string, check func(*testing.T)) {
	outer := p.t.(*testing.T)
	outer.Run(name, func(t *testing.T) {
		p.t = t
		defer func() { p.t = outer }()
		check(t)
	})
}

func (p *page) visit(t *testing.T, at place) {
	p.click(`#nav [data-key="nav:` + at.page + `"]`)
	p.forward(time.Second)
	p.noErrors(t)
	got := p.shown()
	if got.Page != "nav:"+at.page {
		t.Errorf("the page %s shows", got.Page)
	}
	if !slices.Equal(got.Tabs, at.tabs) {
		t.Errorf("the tabs are %v, want %v", got.Tabs, at.tabs)
	}
	got.check(t)
	for _, tab := range at.tabs {
		p.run(tab, func(t *testing.T) {
			p.click(`#main [data-key="tab:` + tab + `"]`)
			p.forward(time.Second)
			p.noErrors(t)
			got := p.shown()
			if got.Tab != tab {
				t.Errorf("the tab %s shows", got.Tab)
			}
			got.check(t)
		})
	}
}

type shown struct {
	Theme  string   `json:"theme"`
	Width  int      `json:"width"`
	Page   string   `json:"page"`
	Tabs   []string `json:"tabs"`
	Tab    string   `json:"tab"`
	Text   string   `json:"text"`
	Errors []string `json:"errors"`
	Dialog string   `json:"dialog"`
}

func (s shown) check(t *testing.T) {
	t.Helper()
	if s.Text == "" {
		t.Error("nothing shows below the title")
	}
	if len(s.Errors) > 0 {
		t.Errorf("errors show while nothing is wrong: %q", s.Errors)
	}
	if s.Dialog != "" {
		t.Errorf("a dialog is open: %q", s.Dialog)
	}
}

func (p *page) shown() shown {
	p.t.Helper()
	var out shown
	p.js(`(function () {
		var main = document.getElementById("main");
		var tabs = Array.from(main.querySelectorAll('[role="tablist"] [data-key^="tab:"]'));
		var name = function (n) { return n.dataset.key.slice(4); };
		var seen = function (n) { return n.getClientRects().length > 0; };
		var current = document.querySelector('#nav [aria-current="page"]');
		var open = document.querySelector("dialog[open]");
		var panel = main.querySelector('[role="tabpanel"]');
		var content = panel ? [panel] : tabs.length ? [] : Array.from(main.children).filter(function (n) { return !n.matches("h1, .phead, .savebar"); });
		return {
			theme: document.documentElement.dataset.theme,
			width: window.innerWidth,
			page: current ? current.dataset.key : "",
			tabs: tabs.map(name),
			tab: tabs.filter(function (n) { return n.getAttribute("aria-selected") === "true"; }).map(name).join(" "),
			text: content.filter(seen).map(function (n) { return n.innerText; }).join("\n").trim(),
			errors: Array.from(main.querySelectorAll(".error")).filter(seen).map(function (n) { return n.innerText; }).filter(Boolean),
			dialog: open ? open.innerText : ""
		};
	}())`, &out)
	return out
}
