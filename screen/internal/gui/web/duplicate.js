/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var COPIES_ALL = "Duplicate copies everything in this game profile except the program that starts it.";
  var COPIES_DEFAULT = "Duplicate copies everything in this game profile.";

  function noPlaceText(names, id, max) {
    return names.atStart(id) + " already has " + max + " profiles, so the copy won't be on it. Take one off, then put the copy on.";
  }

  function hint(names, places, id) {
    var full = places.filter(function (p) {
      return p.used >= p.max;
    })[0];
    if (full) {
      return noPlaceText(names, full.id, full.max);
    }
    return id === "desktop" ? COPIES_DEFAULT : COPIES_ALL;
  }

  function create(api, page) {
    var el = api.el;
    var running = null;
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
      button.textContent = running === id ? "Duplicating" : "Duplicate";
      set("aria-busy", running === id);
      set("aria-disabled", running !== null || page.waits());
      say(note, id ? hint(api.names, page.places(), id) : "");
      say(problem, failed.id === id ? failed.text : "");
    }

    function fail(id, name, why) {
      failed = { id: id, text: api.plainError("Could not duplicate", why) };
      page.draw();
      if (api.onCopyFailed) {
        api.onCopyFailed(id, api.plainError("Could not duplicate " + name, why));
      }
    }

    function run() {
      if (running !== null || page.waits()) {
        return;
      }
      var id = page.id();
      var name = page.name();
      var stays = page.staying();
      running = id;
      failed = { id: null, text: "" };
      page.draw();
      api.call("duplicateGameProfile", { id: id }).then(function (res) {
        running = null;
        if (!res || !res.ok || typeof res.id !== "string") {
          fail(id, name, res && res.error || "The reason is unknown");
        } else if (stays()) {
          page.copied(res);
        } else {
          page.draw();
        }
      }, function (err) {
        running = null;
        fail(id, name, err);
      });
    }

    button.addEventListener("click", function (e) {
      if (e.detail < 2 && button.getAttribute("aria-disabled") !== "true") {
        var stays = page.staying();
        api.whenSaved(function () {
          if (stays()) {
            run();
          }
        });
      }
    });

    return {
      button: button, note: note, problem: problem, draw: draw,
      runs: function () {
        return running !== null;
      },
      forget: function () {
        failed = { id: null, text: "" };
      }
    };
  }

  window.CommanderDuplicate = { create: create };
})();
