/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var made = 0;

  function fileName(path) {
    return String(path).split(/[\\/]/).pop();
  }

  function plainName(path) {
    return fileName(path).replace(/\.(png|ttf|otf)$/i, "");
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
    var icons = window.CommanderButtonIcons.create(api);
    var last = [null];
    var shows = card(W.shows.heading, "shows", 1);
    var does = card(W.steps.heading, "does", 3);
    node.appendChild(shows.node);
    node.appendChild(does.node);
    icons.onNews(function () {
      draw.apply(null, last);
    });

    function card(title, key, step) {
      made += 1;
      var box = el("section", "bcard");
      var heading = el("h2", "", title);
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

    function plugins() {
      return typeof api.plugins === "function" ? api.plugins() : [];
    }

    function plugin(id) {
      return plugins().filter(function (p) {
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
      window.CommanderColors.paint(dot, value);
      return line(W.looks.color, [dot, words(paint ? paint.name : value)]);
    }

    function iconLine(button) {
      if (!button.symbol) {
        return line(W.looks.icon, [words("")]);
      }
      icons.load(button.symbol);
      var png = icons.picture(button.symbol);
      var tile = el("span", "bglyph-tile");
      tile.setAttribute("aria-hidden", "true");
      tile.appendChild(window.CommanderButtonIcons.picture(png));
      return line(W.looks.icon, (png ? [tile] : []).concat(words(icons.entryOf(button.symbol).name)));
    }

    function linesOfShows(button) {
      if (button.picture) {
        return [line(W.shows.picture, [words(plainName(button.picture))])];
      }
      var isIconOnly = button.hideTitle || button.plugin && !button.pluginText;
      var first = button.plugin ?
        line(W.shows.plugin, [words(nameIn(plugin(button.plugin).values, button.pluginValue))]) :
        line(W.shows.text, [words(isIconOnly ? "" : button.title)]);
      return [first].concat(
        isIconOnly && button.plugin ? line(W.shows.text, [words("")]) : [],
        iconLine(button),
        button.symbol || button.frame !== false ? colorLine(button) : [],
        isIconOnly ? [] : line(W.looks.font, [words(button.font ? plainName(button.font) : W.looks.fonts[0])])
      );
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

    function linesOfDoes(button, is) {
      var steps = button.steps.map(function (s) {
        return { step: s };
      }).concat(button.state ? [{ state: button.state }] : []);
      if (!steps.length) {
        return [];
      }
      var when = is.when === "while" ? W.runs.during : is.when === "after" ? W.runs.afterFor(is.confirmMs) : W.runs.press;
      return steps.map(function (s, i) {
        var number = steps.length > 1 ? String(i + 1) : "";
        return s.step ? lineOfStep(s.step, number) : line(W.steps.kinds.state.name, [words(s.state)], number);
      }).concat([line(W.runs.when, [words(when)])]);
    }

    function warned(is) {
      var note = window.CommanderDanger.note();
      note.draw(is);
      return is.isOff ? [note.node] : [];
    }

    function fill(to, lines, notes, errors) {
      var list = lines.length ? el("dl", "blines") : el("p", "bnothing", W.shows.nothing);
      lines.forEach(function (n) {
        list.appendChild(n);
      });
      to.body.replaceChildren.apply(to.body, [list].concat(notes, errors.map(function (text) {
        return el("p", "note error", text);
      })));
    }

    function draw(button, errors) {
      errors = errors || {};
      last = [button, errors];
      var is = button ? window.CommanderDanger.ofButton(plugins(), button) : null;
      var notes = errors.shows || [];
      var reason = button && !button.picture && icons.errorOf(button.symbol);
      fill(shows, button ? linesOfShows(button) : [], [], reason && !notes.length ? [reason] : notes);
      fill(does, button ? linesOfDoes(button, is) : [], button ? warned(is) : [], errors.does || []);
    }

    return {
      node: node, draw: draw, again: icons.again,
      onChange: function (fn) {
        changes = fn;
      }
    };
  }

  window.CommanderButtonCards = { create: create, plainName: plainName, targetName: targetName };
})();