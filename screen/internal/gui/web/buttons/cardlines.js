/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var KINDS = [W.shows.text, W.shows.plugin, W.shows.picture];
  var MOST_IN_FRONT = 4;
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

  function create(api, icons, plugins) {
    var el = api.el;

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

    function colorFact(button) {
      var value = (button.color || D.paints()[0].value).toUpperCase();
      var paint = D.paints().filter(function (p) {
        return p.value === value;
      })[0];
      return { key: "color", label: W.looks.color, id: value, says: paint ? paint.name : value, front: function () {
        var dot = el("span", "bpaint");
        dot.setAttribute("aria-hidden", "true");
        window.CommanderColors.paint(dot, value);
        return [dot];
      } };
    }

    function iconFact(button) {
      if (button.symbol) {
        icons.load(button.symbol);
      }
      return { key: "icon", label: W.looks.icon, id: button.symbol, says: button.symbol ? icons.entryOf(button.symbol).name : "", front: function () {
        var png = button.symbol && icons.picture(button.symbol);
        var tile = el("span", "bglyph-tile");
        tile.setAttribute("aria-hidden", "true");
        tile.appendChild(window.CommanderButtonIcons.picture(png));
        return png ? [tile] : [];
      } };
    }

    function none() {
      return [];
    }

    function fact(key, label, id, says) {
      return { key: key, label: label, id: id, says: says, front: none };
    }

    function whatFact(button, isIconOnly) {
      if (button.picture) {
        return fact("what", W.shows.picture, button.picture, plainName(button.picture));
      }
      if (button.plugin) {
        return fact("what", W.shows.plugin, button.plugin + "/" + button.pluginValue, nameIn(plugin(button.plugin).values, button.pluginValue));
      }
      return fact("what", W.shows.text, isIconOnly ? "" : button.title, isIconOnly ? "" : button.title);
    }

    function factsOf(button) {
      var isIconOnly = button.hideTitle || button.plugin && !button.pluginText;
      var what = [whatFact(button, isIconOnly)];
      if (button.picture) {
        if (button.pictureText) {
          var name = button.plugin ? nameIn(plugin(button.plugin).values, button.pluginValue) : button.title;
          what.push(fact("text", W.picture.on, button.plugin ? button.plugin + "/" + button.pluginValue : button.title, name));
          what.push(fact("font", W.looks.font, button.font, button.font ? plainName(button.font) : W.looks.fonts[0]));
        }
        return what;
      }
      return what.concat(
        isIconOnly && button.plugin ? fact("text", W.shows.text, "", "") : [],
        iconFact(button),
        button.symbol || button.frame !== false ? colorFact(button) : [],
        isIconOnly ? [] : fact("font", W.looks.font, button.font, button.font ? plainName(button.font) : W.looks.fonts[0])
      );
    }

    function lineOfFact(one) {
      return line(one.label, one.front().concat(words(one.says)));
    }

    function mixed(label, front) {
      return line(label, front.concat(el("span", "bvalue-none", W.several.mixed)));
    }

    function lineOfFacts(some) {
      var labels = KINDS.filter(function (kind) {
        return some.some(function (one) {
          return one.key === "what" && one.label === kind;
        });
      });
      var others = some.filter(function (one, i) {
        return !some.slice(0, i).some(function (before) {
          return before.label === one.label && before.id === one.id;
        });
      });
      return others.length < 2 ? lineOfFact(some[0]) :
        mixed(labels.length > 1 ? W.shows.either(labels) : some[0].label, [].concat.apply([], others.map(function (one) {
          return one.front();
        })).slice(0, MOST_IN_FRONT));
    }

    function linesOfShows(buttons) {
      var all = buttons.map(factsOf);
      return ["what", "text", "icon", "color", "font"].map(function (key) {
        return [].concat.apply([], all).filter(function (one) {
          return one.key === key;
        });
      }).filter(function (some) {
        return some.length > 0 && (some[0].key !== "text" || some.length === all.length);
      }).map(lineOfFacts);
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

    function whenOf(is) {
      return is.when === "while" ? W.runs.during : is.when === "after" ? W.runs.afterFor(is.confirmMs) : W.runs.press;
    }

    function doesOne(one) {
      var steps = one.steps.map(function (s) {
        return { step: s };
      }).concat(one.state ? [{ state: one.state }] : []);
      if (!steps.length) {
        return [];
      }
      return steps.map(function (s, i) {
        var number = steps.length > 1 ? String(i + 1) : "";
        return s.step ? lineOfStep(s.step, number) : line(W.steps.kinds.state.name, [words(s.state)], number);
      }).concat([line(W.runs.when, [words(whenOf(one.is))])]);
    }

    function linesOfDoes(all) {
      if (D.areAlike(all)) {
        return all.length ? doesOne(all[0]) : [];
      }
      var whens = all.filter(function (one) {
        return one.steps.length > 0 || !!one.state;
      }).map(function (one) {
        return whenOf(one.is);
      });
      return [mixed(W.several.steps, []), D.areAlike(whens) ? line(W.runs.when, [words(whens[0])]) : mixed(W.runs.when, [])];
    }

    return { shows: linesOfShows, does: linesOfDoes };
  }

  window.CommanderButtonLines = { create: create, plainName: plainName, targetName: targetName };
})();
