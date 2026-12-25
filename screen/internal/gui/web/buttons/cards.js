/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var EDGE_LEAST = 3;
  var made = 0;

  function fileName(path) {
    return String(path).split(/[\\/]/).pop();
  }

  function plainName(path) {
    return fileName(path).replace(/\.(png|ttf|otf)$/i, "");
  }

  function light(color) {
    var parts = /^#(..)(..)(..)/.exec(color).slice(1).map(function (two) {
      var v = parseInt(two, 16) / 255;
      return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
    });
    return parts[0] * 0.2126 + parts[1] * 0.7152 + parts[2] * 0.0722;
  }

  function isFaint(color) {
    var card = getComputedStyle(document.documentElement).getPropertyValue("--bg-raised").trim();
    var a = light(color);
    var b = light(card);
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05) < EDGE_LEAST;
  }

  function nameIn(list, id) {
    var found = (Array.isArray(list) ? list : []).filter(function (e) {
      return e && e.id === id;
    })[0];
    return found && found.name ? found.name : id;
  }

  function targetName(path) {
    if (!path.trim()) {
      return W.steps.kinds.open.name;
    }
    if (/^([a-z][a-z0-9+.-]+:|www\.)/i.test(path)) {
      return W.steps.openWebsite;
    }
    return /\.\w{1,5}$/.test(path) ? W.steps.openFile : W.steps.openFolder;
  }

  function create(api) {
    var el = api.el;
    var node = el("div", "bcards");
    var changes = function () {};
    var shows = card(W.shows.heading, "shows", 1);
    var does = card(W.steps.heading, "does", 3);
    node.appendChild(shows.node);
    node.appendChild(does.node);

    function card(title, key, step) {
      made += 1;
      var box = el("section", "bcard");
      var heading = el("h3", "", title);
      var body = el("div", "bcard-set");
      heading.id = "bcard-" + made;
      box.setAttribute("aria-labelledby", heading.id);
      var change = window.CommanderFields.small({ key: "change:" + key, text: W.page.change, onClick: function () {
        changes(step, "change:" + key);
      } });
      change.classList.add("bchange");
      change.setAttribute("aria-describedby", heading.id);
      change.setAttribute("aria-haspopup", "dialog");
      box.appendChild(heading);
      box.appendChild(body);
      box.appendChild(change);
      return { node: box, body: body };
    }

    function plugin(id) {
      return (typeof api.plugins === "function" ? api.plugins() : []).filter(function (p) {
        return p.id === id;
      })[0] || {};
    }

    function words(text) {
      return el("span", text ? "bvalue-text" : "bvalue-none", text || W.shows.none);
    }

    function line(name, value, number) {
      var row = el("div", "bline");
      var label = el("dt");
      if (number) {
        label.appendChild(el("span", "bline-number", number));
      }
      label.appendChild(el("span", "bline-name", name));
      row.appendChild(label);
      var set = el("dd");
      value.forEach(function (n) {
        set.appendChild(n);
      });
      row.appendChild(set);
      return row;
    }

    function colorLine(button) {
      var value = (button.color || D.paints()[0].value).toUpperCase();
      var paint = D.paints().filter(function (p) {
        return p.value === value;
      })[0];
      var dot = el("span", "bpaint");
      dot.setAttribute("aria-hidden", "true");
      if (/^#[0-9A-F]{6}/.test(value)) {
        dot.style.setProperty("--paint", value);
        dot.classList.toggle("faint", isFaint(value));
      }
      return line(W.looks.color, [dot, words(paint ? paint.name : value)]);
    }

    function linesOfShows(button) {
      if (button.picture) {
        return [line(W.shows.picture, [words(plainName(button.picture))])];
      }
      var first = button.plugin ?
        line(W.shows.plugin, [words(nameIn(plugin(button.plugin).values, button.pluginValue))]) :
        line(W.shows.text, [words(button.title)]);
      return [
        first,
        line(W.looks.icon, [words(button.symbol ? plainName(button.symbol) : "")]),
        colorLine(button),
        line(W.looks.font, [words(button.font ? plainName(button.font) : W.looks.fonts[0])])
      ];
    }

    function lineOfStep(step, number) {
      var kind = D.stepKind(step);
      if (!kind) {
        return line(W.steps.unknown, [], number);
      }
      var name = W.steps.kinds[kind].name;
      if (kind === "keys") {
        var caps = el("span", "bcaps");
        window.CommanderKeys.caps(step.keys, caps);
        return line(name, step.keys.length ? [caps] : [words("")], number);
      }
      if (kind === "wait") {
        return line(name, [words(W.steps.milliseconds(step.waitMs))], number);
      }
      if (kind === "run") {
        var args = D.joinArgs(step.args);
        return line(name, [words([fileName(step.run), args].filter(Boolean).join(" "))], number);
      }
      if (kind === "open") {
        return line(targetName(step.open), [words(step.open)], number);
      }
      return line(name, [words(kind === "plugin" ? nameIn(plugin(step.plugin).actions, step.action) : step.game)], number);
    }

    function linesOfDoes(button) {
      var steps = button.steps.map(function (s) {
        return { step: s };
      }).concat(button.state ? [{ state: button.state }] : []);
      if (!steps.length) {
        return [];
      }
      var when = button.hold ? W.runs.during : button.confirmMs > 0 ? W.runs.afterFor(button.confirmMs) : W.runs.press;
      return steps.map(function (s, i) {
        var number = steps.length > 1 ? String(i + 1) : "";
        return s.step ? lineOfStep(s.step, number) : line(W.steps.kinds.state.name, [words(s.state)], number);
      }).concat([line(W.runs.label, [words(when)])]);
    }

    function fill(to, lines, errors) {
      var list = lines.length ? el("dl", "blines") : el("p", "bnothing", W.shows.nothing);
      lines.forEach(function (n) {
        list.appendChild(n);
      });
      to.body.replaceChildren.apply(to.body, [list].concat(errors.map(function (text) {
        return el("p", "note error", text);
      })));
    }

    function draw(button, errors) {
      errors = errors || {};
      fill(shows, button ? linesOfShows(button) : [], errors.shows || []);
      fill(does, button ? linesOfDoes(button) : [], errors.does || []);
    }

    return {
      node: node, draw: draw,
      onChange: function (fn) {
        changes = fn;
      }
    };
  }

  window.CommanderButtonCards = { create: create, nameIn: nameIn, targetName: targetName };
})();