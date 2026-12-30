/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var str = o.str;
    var render = o.render;
    var atRest = o.atRest;
    var deviceName = o.deviceName;
    var ADVANCED = o.ADVANCED;
    var call = o.call;
    var save = o.save;
    var plainError = o.plainError;
    var sentences = o.sentences;
    var NAMES = o.names;
    var capital = o.capital;
    var stateNow = o.state;
    var plugins = o.plugins;
    var mark = o.mark;
    var moved = o.moved;
    var SETTLE_MS = o.SETTLE_MS;
    var onDirtyChange = o.onDirtyChange;
    var dirtyEditors = o.dirtyEditors;
    var kb7Buttons = window.CommanderKB7Buttons;

    // The Buttons and Lighting tabs: one editor each for the window's life.
    // Its node is put back in the page on every redraw, never rebuilt, so a
    // field being typed in keeps its focus and text.
    var editor = null;
    var buttonsPanel = el("div", "tabpanel");
    var lighting = null;
    var lightingPanel = el("div", "tabpanel");
    var mixer = null;
    var mixerPanel = el("div", "tabpanel");
    // The Screen tab is the KB7's, not a profile's: no profile is shown in it.
    var screenEd = null;
    var screenPanel = el("div", "tabpanel");
    // The Advanced tab is no editor: it has nothing to save.
    var defaultsTab = null;
    var defaultsPanel = el("div", "tabpanel");

    // kb7Editors are the KB7 page's editors there are, with the tab each sits
    // in.
    function kb7Editors() {
      var out = [];
      if (editor) {
        out.push({ ed: editor, tab: "buttons", panel: buttonsPanel, label: "Buttons", resting: atRest, isSent: true });
      }
      if (lighting) {
        out.push({ ed: lighting, tab: "lighting", panel: lightingPanel, label: "Lighting", resting: atRest, isSent: true });
      }
      return out;
    }

    var tabs = [
      { id: "buttons", label: "Buttons" },
      { id: "lighting", label: "Lighting" },
      { id: "mixer", label: "Mixer" },
      { id: "screen", label: "Screen" },
      ADVANCED
    ];
    var tab = "buttons";

    // refreshDefaults has the Advanced tab read the defaults again while it
    // shows: when it is selected, and after every state event.
    function refreshDefaults() {
      if (defaultsTab && o.page() === "kb7" && tab === ADVANCED.id) {
        defaultsTab.refresh();
      }
    }

    function editors() {
      var out = kb7Editors();
      if (screenEd) {
        out.push({ ed: screenEd, tab: "screen", panel: screenPanel, label: "Screen", resting: atRest, isSent: true });
      }
      return out;
    }

    function draw(profile, problem, error) {
      var out = [];
      var bar = el("div", "tabs");
      bar.setAttribute("role", "tablist");
      bar.setAttribute("aria-label", deviceName("kb7"));
      // One tab stop for the row; the arrow keys move between the tabs.
      function selectTab(id, focus) {
        tab = id;
        render();
        refreshDefaults();
        if (focus) {
          var b = document.getElementById("tab-" + id);
          if (b) {
            b.focus();
          }
        }
      }
      // The Screen tab is there when its script loaded.
      var shownTabs = tabs.filter(function (t) {
        return t.id !== "screen" || !!screenEd;
      });
      if (tab === "screen" && !screenEd) {
        tab = "buttons";
      }
      shownTabs.forEach(function (t, i) {
        var b = el("button", "tab", t.label);
        var selected = tab === t.id;
        b.type = "button";
        b.id = "tab-" + t.id;
        b.setAttribute("role", "tab");
        b.setAttribute("data-key", "tab:" + t.id);
        b.setAttribute("aria-controls", "tabpanel");
        b.setAttribute("aria-selected", selected ? "true" : "false");
        b.tabIndex = selected ? 0 : -1;
        b.addEventListener("click", function () {
          selectTab(t.id, false);
        });
        b.addEventListener("keydown", function (e) {
          var to = -1;
          if (e.key === "ArrowRight") {
            to = (i + 1) % shownTabs.length;
          } else if (e.key === "ArrowLeft") {
            to = (i + shownTabs.length - 1) % shownTabs.length;
          } else if (e.key === "Home") {
            to = 0;
          } else if (e.key === "End") {
            to = shownTabs.length - 1;
          }
          if (to >= 0) {
            e.preventDefault();
            selectTab(shownTabs[to].id, true);
          }
        });
        bar.appendChild(b);
      });
      out.push(bar);
      // What the KB7's row in the sidebar warns about, on top of every tab.
      if (problem) {
        out.push(problem);
      }
      var panel;
      var shownEditor = null;
      kb7Editors().forEach(function (e) {
        if (e.tab === tab) {
          shownEditor = e;
        }
      });
      var what = { buttons: "buttons", lighting: "lighting" }[tab];
      if (tab === "mixer") {
        // The mixer follows Windows, not the configuration folder.
        if (mixer) {
          panel = mixerPanel;
          if (panel.firstChild !== mixer.node) {
            panel.replaceChildren(mixer.node);
          }
        } else {
          panel = el("div", "tabpanel");
          panel.appendChild(el("p", "note error", "Could not load the Mixer tab."));
        }
      } else if (tab === "screen" && screenEd) {
        // The screen timeout is the KB7's, not a profile's: the tab shows also
        // without profiles. While the folder does not load, a save says which
        // file to fix.
        panel = screenPanel;
        if (panel.firstChild !== screenEd.node) {
          panel.replaceChildren(screenEd.node);
        }
        // Drawn with the page, so its explanation names the KB7 by the name
        // it has now.
        screenEd.refresh();
      } else if (tab === ADVANCED.id) {
        // The defaults are the keyboard's, not the configuration's: the tab
        // shows also without profiles and while the folder does not load.
        if (defaultsTab) {
          panel = defaultsPanel;
          if (panel.firstChild !== defaultsTab.node) {
            panel.replaceChildren(defaultsTab.node);
          }
        } else {
          panel = el("div", "tabpanel");
          panel.appendChild(el("p", "note error", "Could not load the Advanced tab."));
        }
      } else if (error) {
        panel = el("div", "tabpanel");
        panel.appendChild(el("p", "note error", "Could not show the " + what + ". Commander can't read the configuration folder."));
        panel.appendChild(el("p", "note error", error));
      } else if (!shownEditor || profile < 0) {
        panel = el("div", "tabpanel", "There are no profiles to show.");
      } else {
        panel = shownEditor.panel;
        if (panel.firstChild !== shownEditor.ed.node) {
          panel.replaceChildren(shownEditor.ed.node);
        }
      }
      panel.id = "tabpanel";
      panel.setAttribute("role", "tabpanel");
      panel.setAttribute("aria-labelledby", "tab-" + tab);
      out.push(panel);
      return out;
    }

    // Keys are recorded only while their tab is shown.
    function stopRecording(out) {
      kb7Editors().forEach(function (e) {
        if (out.indexOf(e.panel) < 0) {
          e.ed.stopRecording();
        }
      });
    }

    function leave() {
      if (defaultsTab && !defaultsTab.node.isConnected) {
        defaultsTab.leave();
      }
    }

    // pollMixer lets the Mixer tab ask for the volumes while it shows and the
    // window can be seen.
    function pollMixer(shown) {
      if (!mixer) {
        return;
      }
      if (shown && document.visibilityState === "visible") {
        mixer.start();
      } else {
        mixer.stop();
      }
    }

    function start() {
      if (kb7Buttons) {
        editor = kb7Buttons.create({
          call: call, save: save, el: el, plainError: plainError, onDirtyChange: onDirtyChange,
          atRest: atRest, targets: o.targets, plugins: plugins, games: o.games, names: NAMES, onPopup: o.onPopup, keepEditing: o.keepEditing,
          savedNow: function () {
            o.setAtRest(atRest());
            render();
          },
          // A button moved or copied to another KB7 profile: the page goes to
          // that profile, unless another tab has unsaved changes, which a
          // switch would drop (its Buttons editor keeps its own). Says whether
          // it went.
          onPlaced: function (p) {
            if (dirtyEditors().some(function (e) { return e.ed !== editor; })) {
              return false;
            }
            o.showProfile(p);
            render();
            return true;
          }
        });
      }
      if (window.CommanderLighting) {
        lighting = window.CommanderLighting.create({
          call: call, save: save, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
          atRest: atRest, plugins: plugins, names: NAMES
        });
      }
      if (window.CommanderMixer) {
        mixer = window.CommanderMixer.create({ call: call, el: el, plainError: plainError, names: NAMES });
      }
      if (window.CommanderScreen) {
        screenEd = window.CommanderScreen.create({
          call: call, save: save, el: el, plainError: plainError, onDirtyChange: onDirtyChange, names: NAMES, savedLater: o.savedLater,
          state: stateNow
        });
      }
      if (window.CommanderDefaults) {
        defaultsTab = window.CommanderDefaults.create({
          call: call, el: el, plainError: plainError, sentences: sentences, names: NAMES, capital: capital,
          state: stateNow,
          mark: mark,
          moved: moved,
          settleMs: SETTLE_MS
        });
      }
    }

    return {
      start: start, draw: draw, profileEditors: kb7Editors, editors: editors, refreshDefaults: refreshDefaults,
      stopRecording: stopRecording, leave: leave,
      pollMixer: function (out) { pollMixer(out.indexOf(mixerPanel) >= 0); },
      seen: function () { pollMixer(o.page() === "kb7" && tab === "mixer" && mixerPanel.isConnected); },
      takeDrops: function (chip, n) {
        if (editor) {
          editor.dropOn(chip, n);
        }
      },
      buttons: function () { return editor; },
      tab: function () { return tab; },
      openTab: function (id) { tab = id; }
    };
  }

  window.CommanderKB7Tabs = { create: create };
})();
