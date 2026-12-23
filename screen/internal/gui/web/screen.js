/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The KB7 page's Screen tab: after how many minutes without a touch the KB7
// turns its screen off. The setting belongs to the KB7, not to a profile.
// Save stores it in the configuration folder (devices/kb7/settings.toml);
// Commander then writes it to the KB7 the next time it starts using it, and
// says so in the state (keyboard.screenOff, keyboard.screenFailed). Built with
// createElement and textContent only.

(function () {
  var MIN = 1;
  var MAX = 30;
  // A reload after a save leaves the KB7 unconnected for a moment: only
  // when it stays so this long does the tab say that it is not connected.
  var GONE_MS = 3000;

  // The texts name the KB7 by the name it has now: the is its name inside a
  // sentence, from the window's naming functions (api.names).
  var names = null;

  function the() {
    return names.inSentence("kb7");
  }

  function savingText() {
    return "Saving to " + the();
  }

  function readFailed() {
    return "Could not read the screen settings of " + the() + ".";
  }

  function writeFailed() {
    return "Saved. It goes to " + the() + " when you unplug " + the() + " and plug it back in.";
  }

  function notConnected() {
    return "Saved. It goes to " + the() + " when it is connected.";
  }

  function hintText() {
    return names.atStart("kb7") + " turns its screen off when it has not been touched for this long. This applies to all profiles.";
  }

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // minutes is v as a whole number of minutes from 1 to 30, or 0.
  function minutes(v) {
    var n = Number(v);
    return isFinite(n) && Math.floor(n) === n && n >= MIN && n <= MAX ? n : 0;
  }

  function minutesLabel(n) {
    return n === 1 ? "1 minute" : n + " minutes";
  }

  // The Screen tab. api: call, el, plainError, onDirtyChange, names, state()
  // for the state Commander sent last.
  function create(api) {
    var el = api.el;
    names = api.names;

    var ed = {
      draft: 0, // the minutes picked, 0: none
      touched: false, // the user picked them
      saved: 0, // what the last save stored, until the state shows it
      saving: null, // the Promise of a save that runs
      wait: 0, // the minutes saved that the KB7 does not report yet
      goneSince: 0, // since when the KB7 is not connected while waiting
      timer: null,
      stale: "", // the failure the state showed at the save, from before it
      error: "",
      wasDirty: false
    };

    function state() {
      var st = typeof api.state === "function" ? api.state() : null;
      return st && typeof st === "object" ? st : {};
    }

    function keyboard() {
      var kb = state().keyboard;
      return kb && typeof kb === "object" ? kb : {};
    }

    // savedMinutes is what the configuration folder holds, 0: nothing.
    function savedMinutes() {
      var kb7 = state().kb7;
      var inFolder = minutes(kb7 && typeof kb7 === "object" ? kb7.screenOffAfter : 0);
      if (ed.saved && inFolder === ed.saved) {
        ed.saved = 0;
      }
      return ed.saved || inFolder;
    }

    // reported is what the KB7 has, as Commander last read or wrote it; 0
    // while it is not known.
    function reported() {
      var kb = keyboard();
      return kb.connected ? minutes(kb.screenOff) : 0;
    }

    function isDirty() {
      return ed.touched && ed.draft > 0 && ed.draft !== savedMinutes();
    }

    // Nodes, made once and kept.

    var node = el("div", "pedit");
    var sec = el("section", "section");
    var heading = el("h2", "", "Screen timeout");
    heading.id = "sc-off-label";
    var card = el("div", "card");
    var pick = el("select", "binput");
    pick.id = "sc-off";
    pick.setAttribute("data-key", "screen:off");
    pick.setAttribute("aria-labelledby", "sc-off-label");
    pick.setAttribute("aria-describedby", "sc-off-hint");
    for (var n = MIN; n <= MAX; n++) {
      var opt = el("option", "", minutesLabel(n));
      opt.value = String(n);
      pick.appendChild(opt);
    }
    pick.addEventListener("change", function () {
      ed.draft = minutes(pick.value);
      ed.touched = true;
      ed.error = "";
      draw();
    });
    var hint = el("p", "note", "");
    hint.id = "sc-off-hint";
    var line = el("p", "note");
    line.setAttribute("aria-live", "polite");
    line.hidden = true;
    // The line after a save stands in the card, under the explanation.
    card.appendChild(pick);
    card.appendChild(hint);
    card.appendChild(line);
    sec.appendChild(heading);
    sec.appendChild(card);
    node.appendChild(sec);

    // statusLine is the line under the card, and whether it is an error.
    function statusLine() {
      var kb = keyboard();
      if (ed.error) {
        return { text: ed.error, error: true };
      }
      var failed = kb.connected ? str(kb.screenFailed) : "";
      if (ed.stale && failed !== ed.stale) {
        ed.stale = "";
      }
      if (failed && !ed.stale) {
        ed.wait = 0;
        return { text: failed === "read" ? readFailed() : writeFailed(), error: true };
      }
      if (!ed.wait) {
        return { text: "", error: false };
      }
      if (kb.rest) {
        // Commander is not using the KB7: the window says where the save
        // goes.
        ed.wait = 0;
        return { text: "", error: false };
      }
      if (kb.connected) {
        ed.goneSince = 0;
        if (reported() === ed.wait) {
          ed.wait = 0;
          return { text: "", error: false };
        }
        return { text: savingText(), error: false };
      }
      var now = Date.now();
      if (!ed.goneSince) {
        ed.goneSince = now;
      }
      if (now - ed.goneSince >= GONE_MS) {
        return { text: notConnected(), error: false };
      }
      if (ed.timer === null) {
        ed.timer = setTimeout(function () {
          ed.timer = null;
          draw();
        }, GONE_MS - (now - ed.goneSince));
      }
      return { text: savingText(), error: false };
    }

    function draw() {
      var h = hintText();
      if (hint.textContent !== h) {
        hint.textContent = h;
      }
      if (!ed.touched) {
        ed.draft = savedMinutes() || reported();
      }
      if (ed.draft > 0) {
        if (pick.value !== String(ed.draft)) {
          pick.value = String(ed.draft);
        }
      } else if (pick.selectedIndex !== -1) {
        pick.selectedIndex = -1;
      }
      var s = statusLine();
      if (line.textContent !== s.text) {
        line.textContent = s.text;
      }
      line.className = s.error ? "note error" : "note";
      line.hidden = !s.text;
      var dirty = isDirty();
      if (dirty !== ed.wasDirty) {
        ed.wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
    }

    // save stores the minutes picked. Its Promise says whether it went
    // through.
    function save() {
      if (ed.saving) {
        return ed.saving;
      }
      if (!isDirty()) {
        return Promise.resolve(true);
      }
      var sent = ed.draft;
      ed.error = "";
      ed.saving = api.call("saveScreen", { minutes: sent }).then(function (res) {
        ed.saving = null;
        res = res && typeof res === "object" ? res : {};
        if (!res.ok) {
          ed.error = api.plainError("Could not save", str(res.error) || "Commander did not say why");
          draw();
          return false;
        }
        var kb = keyboard();
        ed.saved = sent;
        ed.touched = false;
        ed.wait = sent;
        // A failure the state shows now is that of the connect before the
        // save, which the reload ends.
        ed.stale = kb.connected ? str(kb.screenFailed) : "";
        ed.goneSince = kb.connected ? 0 : Date.now() - GONE_MS;
        draw();
        return true;
      }, function (err) {
        ed.saving = null;
        ed.error = api.plainError("Could not save", err);
        draw();
        return false;
      });
      draw();
      return ed.saving;
    }

    function discard() {
      ed.touched = false;
      ed.error = "";
      draw();
    }

    draw();

    return {
      node: node,
      refresh: draw,
      dirty: isDirty,
      save: save,
      discard: discard
    };
  }

  window.CommanderScreen = { create: create };
})();
