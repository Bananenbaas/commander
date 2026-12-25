/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The KB7 page's Mixer tab: the volumes the keyboard's mixer page follows,
// read every second while the tab shows. Built with createElement and
// textContent only.

(function () {
  var POLL_MS = 1000;

  // The texts name the KB7 by the name it has now, from the window's naming
  // functions (api.names), which create takes.
  var names = null;

  // Plain functions, no page involved.

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // level is a volume as a whole percentage from 0 to 100.
  function level(v) {
    var n = Math.round(Number(v));
    if (!isFinite(n) || n < 0) {
      return 0;
    }
    return n > 100 ? 100 : n;
  }

  // orderPrograms puts the programs that play sound first, each group in
  // the order Commander gave.
  function orderPrograms(list) {
    var progs = (Array.isArray(list) ? list : []).filter(function (p) {
      return p && typeof p === "object";
    });
    return progs.filter(function (p) {
      return !!p.active;
    }).concat(progs.filter(function (p) {
      return !p.active;
    }));
  }

  function add(parent) {
    for (var i = 1; i < arguments.length; i++) {
      parent.appendChild(arguments[i]);
    }
    return parent;
  }

  function setText(n, text) {
    if (n.textContent !== text) {
      n.textContent = text;
    }
    n.hidden = !text;
  }

  // The Mixer tab. api: call, el, plainError. start and stop say whether
  // the tab shows: while it does, it asks every second, one call at a time.

  function create(api) {
    var el = api.el;
    names = api.names;
    var m = {
      on: false,
      asking: false, // a mixer call runs
      timer: null,
      answer: null,
      error: ""
    };

    var node = el("div", "mixer");
    var lead = el("p", "mixer-lead", "");
    var problem = el("p", "note error");
    problem.hidden = true;
    var body = el("div", "mixer-body");
    add(node, lead, problem, body);

    function row(label, sub, v) {
      var r = el("div", "mrow");
      var name = el("span", "mname", label);
      name.title = label;
      r.appendChild(name);
      var n = level(v.level);
      var bar = el("div", "mbar" + (v.muted ? " muted" : ""));
      bar.setAttribute("role", "meter");
      bar.setAttribute("aria-label", label);
      bar.setAttribute("aria-valuemin", "0");
      bar.setAttribute("aria-valuemax", "100");
      bar.setAttribute("aria-valuenow", String(n));
      bar.setAttribute("aria-valuetext", n + " %" + (v.muted ? ", muted" : ""));
      var fill = el("span", "mfill");
      fill.style.width = n + "%";
      bar.appendChild(fill);
      r.appendChild(bar);
      r.appendChild(el("span", "mlevel", n + " %"));
      r.appendChild(el("span", "mstate", v.muted ? "muted" : sub));
      return r;
    }

    function draw() {
      setText(lead, names.possessiveAtStart("kb7") + " mixer page stays in sync with Windows while Commander is running. This applies to all game profiles.");
      setText(problem, m.error);
      var a = m.answer;
      var kids = [];
      if (!a) {
        if (!m.error) {
          kids.push(el("p", "note", "Reading the volumes"));
        }
      } else if (!a.available) {
        kids.push(el("p", "note", "The volume mixer isn't available right now."));
      } else {
        var sys = a.system && typeof a.system === "object" ? a.system : {};
        var sysSec = el("div", "msec");
        sysSec.appendChild(el("h3", "label-caps", "System volume"));
        sysSec.appendChild(row(str(sys.name) || "Speakers", "", sys));
        kids.push(sysSec);
        var progSec = el("div", "msec");
        progSec.appendChild(el("h3", "label-caps", "Programs"));
        var progs = orderPrograms(a.programs);
        if (progs.length === 0) {
          progSec.appendChild(el("p", "note", "No programs are using sound right now."));
        }
        progs.forEach(function (p) {
          progSec.appendChild(row(str(p.name) || "Program", p.active ? "playing" : "", p));
        });
        kids.push(progSec);
      }
      body.replaceChildren.apply(body, kids);
    }

    function ask() {
      m.timer = null;
      if (!m.on || m.asking) {
        return;
      }
      m.asking = true;
      api.call("mixer").then(function (res) {
        m.asking = false;
        m.answer = res && typeof res === "object" ? res : { available: false };
        m.error = "";
        next();
      }, function (err) {
        m.asking = false;
        m.error = api.plainError("Could not read the volume mixer", err);
        next();
      });
    }

    // next draws the answer and, while the tab shows, asks again in a
    // second.
    function next() {
      if (!m.on) {
        return;
      }
      draw();
      if (m.timer === null) {
        m.timer = setTimeout(ask, POLL_MS);
      }
    }

    function start() {
      if (m.on) {
        return;
      }
      m.on = true;
      // The lead names the KB7 by the name it has now.
      draw();
      // A call that still runs asks again when it answers.
      if (!m.asking) {
        ask();
      }
    }

    function stop() {
      m.on = false;
      if (m.timer !== null) {
        clearTimeout(m.timer);
        m.timer = null;
      }
    }

    draw();
    return { node: node, start: start, stop: stop };
  }

  window.CommanderMixer = { create: create };
})();
