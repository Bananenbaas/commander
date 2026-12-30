/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var leads = o.leads;
    var busy = {};
    var notes = {};
    var noteEls = {};

    function isBusy(key) {
      return !!busy[key];
    }

    function setBusy(key, on) {
      busy[key] = on;
    }

    function setLead(key, lead) {
      leads[key] = lead;
    }

    function setNote(key, text, error) {
      notes[key] = { text: text, error: !!error };
    }

    function clearNote(key) {
      delete notes[key];
    }

    function noteLine(key) {
      if (!noteEls[key]) {
        var p = el("p", "note");
        p.setAttribute("aria-live", "polite");
        noteEls[key] = p;
      }
      return noteEls[key];
    }

    function syncNotes() {
      Object.keys(noteEls).forEach(function (key) {
        var p = noteEls[key];
        var n = notes[key];
        var text = n ? n.text : "";
        p.classList.toggle("error", !!(n && n.error));
        if (p.textContent !== text) {
          p.textContent = text;
        }
      });
    }

    function problemIn(cards) {
      var found = "";
      Object.keys(notes).forEach(function (key) {
        var n = notes[key];
        if (found || !n || !n.error || !n.text) {
          return;
        }
        var line = noteEls[key];
        var held = cards.some(function (c) {
          if (line && c.contains(line)) {
            return true;
          }
          return Array.prototype.some.call(c.querySelectorAll("[data-key]"), function (e) {
            return e.getAttribute("data-key") === key;
          });
        });
        if (held) {
          found = n.text;
        }
      });
      return found;
    }

    function forget(isGone) {
      Object.keys(leads).forEach(function (key) {
        if (isGone(key)) {
          delete notes[key];
          delete busy[key];
          delete leads[key];
        }
      });
    }

    function run(key, name, args, done) {
      if (busy[key]) {
        return busy[key];
      }
      busy[key] = true;
      delete notes[key];
      o.render();
      function took(result) {
        if (name === "setPlugin" && busy[key] !== ended) {
          return false;
        }
        busy[key] = false;
        delete notes[key];
        done(result);
        o.render();
        return true;
      }
      function failed(err) {
        if (name === "setPlugin" && busy[key] !== ended) {
          return false;
        }
        busy[key] = false;
        setNote(key, o.errorText(key, leads[key] || "Something went wrong", err), true);
        o.render();
        return false;
      }
      function again() {
        busy[key] = false;
        return run(key, name, args, done);
      }
      var ended = leads[key] !== "Could not save" ? o.call(name, args).then(took, failed) :
        o.save(key, name, args, { waits: function () { return true; }, again: again, took: took, failed: failed });
      busy[key] = ended;
      return ended;
    }

    function button(key, cls, label, busyLabel, onClick) {
      var b = el("button", cls, busy[key] ? busyLabel : label);
      b.type = "button";
      b.setAttribute("data-key", key);
      if (busy[key]) {
        b.setAttribute("aria-busy", "true");
        b.setAttribute("aria-disabled", "true");
      }
      b.addEventListener("click", function () {
        if (!busy[key]) {
          onClick();
        }
      });
      return b;
    }

    return {
      run: run, button: button, isBusy: isBusy, setBusy: setBusy, setLead: setLead, forget: forget,
      noteLine: noteLine, setNote: setNote, clearNote: clearNote, syncNotes: syncNotes, notes: notes, problemIn: problemIn
    };
  }

  window.CommanderRequests = { create: create };
})();
