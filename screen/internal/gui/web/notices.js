/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var last = {};

    function notice(id, kind, sign, lines) {
      var key = kind + "\n" + lines.join("\n");
      if (last[id] && last[id].key === key) {
        return last[id].node;
      }
      var box = el("div", "card mpservice mpproblem" + (kind === "alert" ? " mpservicewarn" : ""));
      var mark = el("span", "nav-mark " + kind);
      var line = el("p", "pline");
      mark.setAttribute("aria-hidden", "true");
      mark.appendChild(sign);
      lines.forEach(function (text) {
        text.split(/(?<=\.) /).forEach(function (s) {
          if (line.firstChild) {
            line.appendChild(document.createTextNode(" "));
          }
          line.appendChild(el("span", "mpservicesent", s));
        });
      });
      box.appendChild(mark);
      box.appendChild(line);
      last[id] = { key: key, node: box };
      return box;
    }

    return {
      problem: function (id, lines) {
        return lines.length ? notice(id, "alert", o.triangle("problem-" + id), lines) : null;
      },
      away: function (id, lines) {
        return notice(id, "off", el("span", "pip ring"), lines);
      }
    };
  }

  window.CommanderNotices = { create: create };
})();
