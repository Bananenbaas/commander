/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var COPIES_ALL = "Duplicate copies everything in this game profile except the program that starts it.";

  function noPlaceText(names, id, max) {
    return names.atStart(id) + " already has " + max + " profiles, so the copy won't be on it. Take one off, then put the copy on.";
  }

  function hint(names, places) {
    var full = places.filter(function (p) {
      return p.used >= p.max;
    })[0];
    return full ? noPlaceText(names, full.id, full.max) : COPIES_ALL;
  }

  function create(api, page) {
    var el = api.el;
    var running = false;
    var failed = { id: null, text: "" };
    var button = el("button", "bsmall", "Duplicate");
    var note = el("p", "note");
    var problem = el("p", "note error");
    button.type = "button";
    note.id = "gp-copy-hint";
    button.setAttribute("aria-describedby", note.id);
    problem.setAttribute("role", "status");
    problem.hidden = true;

    function say(n, text) {
      if (n.textContent !== text) {
        n.textContent = text;
      }
      n.hidden = !text;
    }

    function set(name, on) {
      if (on) {
        button.setAttribute(name, "true");
      } else {
        button.removeAttribute(name);
      }
    }

    function draw() {
      var id = page.id();
      button.hidden = !id;
      button.textContent = running ? "Duplicating" : "Duplicate";
      set("aria-busy", running);
      set("aria-disabled", running || page.waits());
      say(note, id ? hint(api.names, page.places()) : "");
      say(problem, failed.id === id ? failed.text : "");
    }

    function fail(id, why) {
      failed = { id: id, text: api.plainError("Could not duplicate", why) };
      page.draw();
    }

    function run() {
      if (running || page.waits()) {
        return;
      }
      var id = page.id();
      var stays = page.staying();
      running = true;
      failed = { id: null, text: "" };
      page.draw();
      api.call("duplicateGameProfile", { id: id }).then(function (res) {
        running = false;
        if (!res || !res.ok || typeof res.id !== "string") {
          fail(id, res && res.error || "Commander did not say why");
        } else if (stays()) {
          page.copied(res);
        } else {
          page.draw();
        }
      }, function (err) {
        running = false;
        fail(id, err);
      });
    }

    button.addEventListener("click", function (e) {
      if (e.detail < 2 && button.getAttribute("aria-disabled") !== "true") {
        api.whenSaved(run);
      }
    });

    return {
      button: button, note: note, problem: problem, draw: draw,
      runs: function () {
        return running;
      },
      forget: function () {
        failed = { id: null, text: "" };
      }
    };
  }

  window.CommanderDuplicate = { create: create };
})();
