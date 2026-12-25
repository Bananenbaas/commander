/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LOAD_KEPT = "Restore a deleted game profile";
  var NO_KEPT = "No deleted game profiles to restore.";

  function listOf(res) {
    return (res && Array.isArray(res.profiles) ? res.profiles : []).filter(function (k) {
      return k && typeof k.id === "string" && k.id && typeof k.name === "string" && k.name;
    });
  }

  function create(api, page) {
    var sec = page.section(LOAD_KEPT);
    var row = api.el("div", "row gkept");
    var none = api.el("p", "note");
    var problem = api.el("p", "note error");
    var list = null;
    var error = "";
    var loading = "";
    var shape = null;
    [row, none, problem].forEach(function (n) {
      sec.card.appendChild(n);
    });

    function draw() {
      sec.node.hidden = !page.isNew() || (list === null && !error);
      if (sec.node.hidden) {
        return;
      }
      var now = JSON.stringify(list || []);
      if (now !== shape) {
        shape = now;
        row.replaceChildren.apply(row, (list || []).map(function (k) {
          var b = page.button(k.name, function () {
            load(k.id);
          });
          b.setAttribute("data-kept", k.id);
          return b;
        }));
      }
      Array.prototype.forEach.call(row.children, function (b) {
        mark(b, "aria-disabled", !!loading);
        mark(b, "aria-busy", !!loading && b.getAttribute("data-kept") === loading);
      });
      row.hidden = !list || list.length === 0;
      page.setText(none, list !== null && list.length === 0 ? NO_KEPT : "");
      page.setText(problem, error);
    }

    function mark(b, name, on) {
      if (on) {
        b.setAttribute(name, "true");
      } else {
        b.removeAttribute(name);
      }
    }

    function read() {
      var stays = page.staying();
      function answered(found, why) {
        if (stays()) {
          list = found;
          error = why;
          draw();
        }
      }
      api.call("keptGameProfiles").then(function (res) {
        answered(listOf(res), "");
      }, function (err) {
        answered(null, api.plainError("Could not load the game profiles", err));
      });
    }

    function load(id) {
      if (!loading) {
        api.whenSaved(function () {
          if (!loading) {
            ask(id);
          }
        });
      }
    }

    function ask(id) {
      var stays = page.staying();
      loading = id;
      error = "";
      draw();
      api.call("loadGameProfile", { id: id }).then(function (res) {
        loading = "";
        if (!stays()) {
          draw();
          return;
        }
        var ok = !!res && !!res.ok && typeof res.id === "string" && !!res.id;
        if (ok && page.untouched()) {
          page.loaded(res.id);
          return;
        }
        error = ok ? "" : api.plainError("Could not save", res && res.error || "The reason is unknown");
        draw();
        read();
      }, function (err) {
        loading = "";
        if (stays()) {
          error = api.plainError("Could not save", err);
        }
        draw();
      });
    }

    return {
      node: sec.node, draw: draw, read: read,
      forget: function () {
        list = null;
        error = "";
      }
    };
  }

  window.CommanderKept = { create: create };
})();
