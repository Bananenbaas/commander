/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var last = {};

    function say(line, lines) {
      line.replaceChildren();
      lines.forEach(function (text) {
        text.split(/(?<=\.) /).forEach(function (s) {
          if (line.firstChild) {
            line.appendChild(document.createTextNode(" "));
          }
          line.appendChild(el("span", "mpservicesent", s));
        });
      });
    }

    function boxOf(kind, sign, beside, role) {
      var box = el("div", "card mpservice" + (sign ? " mpproblem" : "") + (kind === "alert" ? " mpservicewarn" : ""));
      if (role) {
        box.setAttribute("role", role);
      }
      if (sign) {
        var mark = el("span", "nav-mark " + kind);
        mark.setAttribute("aria-hidden", "true");
        mark.appendChild(sign);
        box.appendChild(mark);
      }
      box.appendChild(el("p", "pline"));
      if (beside) {
        var row = el("div", "row");
        row.append.apply(row, beside.nodes());
        box.appendChild(row);
      }
      return box;
    }

    function notice(id, kind, sign, lines, beside, role) {
      var frame = [kind, role || "", beside ? beside.key : ""].join("\n");
      var says = lines.join("\n");
      if (!last[id] || last[id].frame !== frame) {
        last[id] = { frame: frame, says: "", node: boxOf(kind, sign, beside, role) };
      }
      if (last[id].says !== says) {
        last[id].says = says;
        say(last[id].node.querySelector(".pline"), lines);
      }
      return last[id].node;
    }

    return {
      problem: function (id, lines, beside, role) {
        return lines.length ? notice(id, "alert", o.triangle("problem-" + id), lines, beside, role) : null;
      },
      away: function (id, lines) {
        return notice(id, "off", el("span", "pip ring"), lines);
      },
      plain: function (id, lines, beside) {
        return notice(id, "", null, lines, beside);
      }
    };
  }

  window.CommanderNotices = { create: create };
})();
