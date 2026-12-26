/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var F = window.CommanderFields;
  var P = window.CommanderButtonParts;
  var Offers = window.CommanderOffers;
  var Work = window.CommanderButtonWork;
  var D = window.CommanderButtonDraft;
  var LOOK_EVERY = 1000;

  function el(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    (kids || []).forEach(function (k) {
      n.appendChild(k);
    });
    return n;
  }

  function chosenIn(work) {
    return { plugin: work.value.plugin, id: work.value.id };
  }

  function nameOf(found) {
    return !found.line ? "" : found.choice ? found.choice.name : found.line.name;
  }

  function problemOf(what, plugin, found) {
    if (!found.plugin) {
      return W.menu.noPlugin[what](plugin);
    }
    return found.running && !found.line ? W.menu.notOffered[what](found.name) : "";
  }

  function field(ctx, o) {
    var name = el("span", "boffer-name");
    var now = el("span", "boffer-now");
    var button = el("button", "binput", [name, now, window.CommanderSigns.sign("open")]);
    var row = F.row(o.label, el("div", "boffer", [button]));
    var note = el("p", "note");
    var known = {};
    button.type = "button";
    button.setAttribute("data-key", o.key);
    button.setAttribute("aria-haspopup", "listbox");
    button.id = row.node.firstElementChild.id + "-open";
    button.setAttribute("aria-labelledby", row.node.firstElementChild.id + " " + button.id);
    row.node.insertBefore(note, row.node.lastElementChild);
    button.addEventListener("click", open);
    button.addEventListener("keydown", function (e) {
      if (e.key === "ArrowDown" && !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey) {
        e.preventDefault();
        open();
      }
    });

    function open() {
      ctx.deeper(o.what, function (level) {
        return P.menu.create(level, {
          what: o.what, chosen: o.chosen(), own: [],
          onPick: function (line, choice) {
            o.onPick(line, choice);
            ctx.up();
          }
        });
      }, button.getAttribute("data-key"));
    }

    return {
      node: row.node, button: button, say: row.say,
      draw: function (value) {
        var c = o.chosen();
        var found = Offers.find(ctx.plugins(), o.what, c.plugin, c.id);
        var key = c.plugin + "\n" + c.id;
        var problem = problemOf(o.what, c.plugin, found);
        known[key] = (o.nameOf || nameOf)(found) || known[key] || c.id;
        F.setText(name, known[key]);
        F.setText(now, value || "");
        now.hidden = !value;
        F.setText(note, problem || (found.running ? "" : W.menu.off(found.name, found.why)));
        note.hidden = !note.textContent;
        note.classList.toggle("error", !!problem);
        return found;
      }
    };
  }

  function live(ctx, node, draw) {
    var data = Offers.answers(ctx, look, tell);
    var timer = window.setInterval(tick, LOOK_EVERY);
    var asked = "";
    var last = "";
    var said = "";

    function shown() {
      return ctx.work.show === "plugin" && ctx.work.value.id ? chosenIn(ctx.work) : null;
    }

    function valueOf(c) {
      return data.value({ plugin: c.plugin, id: c.id });
    }

    function tell(kind, failure) {
      if (failure || said) {
        said = failure;
        ctx.say(said);
      }
    }

    function look() {
      var c = shown();
      if (!c) {
        return;
      }
      var found = Offers.find(ctx.plugins(), "values", c.plugin, c.id);
      var now = JSON.stringify([c, found.running, found.name, found.running && valueOf(c)]);
      if (now !== last) {
        last = now;
        ctx.pictures.fresh(ctx.button());
      }
      draw();
    }

    function ask() {
      var c = shown();
      var found = c && Offers.find(ctx.plugins(), "values", c.plugin, c.id);
      if (found && found.running) {
        asked = c.plugin;
        data.askValues([{ plugin: c.plugin, name: found.name, running: true, groups: [found.line] }]);
      }
    }

    function tick() {
      if (node.getClientRects().length) {
        look();
        ask();
      }
    }

    return {
      ask: function () {
        if (shown() && asked !== ctx.work.value.plugin) {
          ask();
        }
      },
      text: function () {
        var c = shown();
        var found = c && Offers.find(ctx.plugins(), "values", c.plugin, c.id);
        var value = found && found.running && found.line ? valueOf(c) : null;
        return !value ? "" : value.picture ? W.shows.picture : value.text || "";
      },
      end: function () {
        window.clearInterval(timer);
        data.end();
        if (said) {
          ctx.say("");
        }
      }
    };
  }

  function takesItsOwn(w, plugins) {
    var was = Offers.find(plugins, "values", w.value.plugin, w.value.id);
    var name = nameOf(was);
    if (w.by.name === "kept" && w.value.whole === null && name && w.value.name === Work.shortName(w.value, name)) {
      w.by.name = "value";
    }
    if (w.by.symbol === "kept" && window.CommanderButtonIcons.isOf(w.symbol, w.value.plugin, w.value.id)) {
      w.by.symbol = "value";
      w.lowered = w.titleX === null && w.titleY === null;
    }
  }

  function partnerNow(w, plugins) {
    var line = Offers.find(plugins, "values", w.value.plugin, w.value.id).line;
    return line ? Offers.partner(plugins, line) : null;
  }

  function leftBehind(w, plugins) {
    var now = partnerNow(w, plugins);
    return w.steps.filter(function (step) {
      return w.partners.some(function (one) {
        return D.alike(one, step);
      }) && !D.alike(now, step);
    })[0];
  }

  function choose(ctx, line, choice) {
    ctx.edit(["plugin", "symbol"], function (w) {
      var plugins = ctx.plugins();
      if (w.value.id) {
        takesItsOwn(w, plugins);
        w.partners = w.partners.concat(partnerNow(w, plugins) || []);
      }
      w.value.plugin = line.plugin;
      w.value.id = (choice || line).id;
      if (w.by.name === "" || w.by.name === "value") {
        w.value.name = Work.shortName(w.value, choice ? choice.name : line.name);
        w.by.name = "value";
      }
      w.show = w.wants = "plugin";
      if (w.by.text === "value") {
        w.text = w.by.text = "";
      }
      if (!w.steps.length || w.by.steps === "value") {
        var step = Offers.partner(plugins, line);
        w.came = { steps: step ? [step] : [], name: line.name };
        w.by.steps = "value";
      }
      window.CommanderButtonIcons.bring(ctx, w, "value", Offers.iconOf(line, choice));
    });
  }

  function create(ctx) {
    var node = el("div", "bvalue");
    var runs = el("p", "note");
    var menu = null;
    var one = field(ctx, {
      what: "values", key: "pop:value", label: W.looks.fromPlugin,
      chosen: function () {
        return chosenIn(ctx.work);
      },
      onPick: function (line, choice) {
        choose(ctx, line, choice);
      }
    });
    var now = live(ctx, node, draw);

    function showMenu(isNeeded) {
      if (menu && !isNeeded) {
        menu.end();
        menu.node.remove();
        menu = null;
      } else if (!menu && isNeeded) {
        menu = P.menu.create(ctx, {
          what: "values", chosen: null, own: [],
          onPick: function (line, choice) {
            choose(ctx, line, choice);
            one.button.focus();
          }
        });
        node.replaceChildren(menu.node);
      }
      if (!isNeeded && !one.node.isConnected) {
        node.replaceChildren(one.node, runs);
      }
      node.classList.toggle("bfill", isNeeded);
    }

    function draw() {
      if (menu) {
        return;
      }
      var came = ctx.work.by.steps === "value";
      var step = came ? ctx.work.steps[0] : leftBehind(ctx.work, ctx.plugins());
      one.draw(now.text());
      one.say(ctx.errors("plugin"));
      F.setText(runs, step ? W.shows[came ? "alsoRuns" : "stillRuns"](Offers.nameOf(ctx.plugins(), "actions", step.plugin, step.action)) : "");
      runs.hidden = !step;
    }

    return {
      node: node,
      refresh: function () {
        showMenu(!ctx.work.value.id);
        if (menu) {
          menu.refresh();
        } else {
          now.ask();
          draw();
        }
      },
      focus: function () {
        if (menu) {
          menu.focus();
        } else {
          one.button.focus();
        }
      },
      back: function () {
        return !!menu && menu.back();
      },
      end: function () {
        now.end();
        showMenu(false);
      }
    };
  }

  function createWords(ctx) {
    var words = W.looks;
    var value = ctx.work.value;
    var name = F.text({ key: "pop:name", onInput: put("name") });
    var after = F.text({ key: "pop:after", onInput: put("after") });
    var whole = F.text({ key: "pop:whole", onInput: put("whole"), lines: /\n/.test(value.whole || "") });
    var hint = el("p", "note");
    var pair = el("div", "bwords-pair", [F.row(words.name, name).node, F.row(words.after, after).node]);
    var one = F.row(words.whole, whole).node;
    var full = el("p", "note error");
    var flip = F.flip({ key: "pop:as-text", text: words.asText, onFlip: function () {
      ctx.edit("plugin", function (w) {
        w.asText = !w.asText;
      });
    } });
    var node = el("div", "bwords", [flip.node, pair, one, full]);
    var tried = "";
    var now = live(ctx, node, function () {});
    hint.textContent = words.wholeHelp;
    hint.id = whole.id + "-hint";
    whole.setAttribute("aria-describedby", hint.id);
    one.insertBefore(hint, one.lastElementChild);
    full.setAttribute("role", "status");
    [["name", name], ["after", after], ["whole", whole]].forEach(function (one) {
      var input = one[1];
      input.addEventListener("beforeinput", function (e) {
        var more = (e.data || "").length - (input.selectionEnd - input.selectionStart);
        if (more > 0 && input.value.length + more > input.maxLength) {
          tried = one[0];
          sayFull();
        }
      });
    });

    function sayFull() {
      F.setText(full, !ctx.work.asText || !tried && !(ctx.work.show === "plugin" && ctx.isCut()) ? "" : value.whole !== null ? W.shows.tooLong : words.tooLong);
    }

    function put(part) {
      return function (text) {
        ctx.edit("plugin", function (w) {
          w.value[part] = text;
          w.by.name = "user";
        });
      };
    }

    function write(input, part) {
      F.setValue(input, value[part]);
      input.maxLength = Math.max(value[part].length, Work.roomFor(value, part));
    }

    return {
      node: node, drawn: sayFull,
      refresh: function () {
        var isWhole = value.whole !== null;
        node.hidden = ctx.work.show !== "plugin" || !value.id;
        flip.set(ctx.work.asText);
        pair.hidden = isWhole || !ctx.work.asText;
        one.hidden = !isWhole || !ctx.work.asText;
        if (isWhole) {
          write(whole, "whole");
        } else {
          write(name, "name");
          write(after, "after");
        }
        if (tried && value[tried].length < Work.roomFor(value, tried)) {
          tried = "";
        }
        sayFull();
        now.ask();
      },
      focus: function () {
        (!ctx.work.asText ? flip.node : value.whole !== null ? whole : name).focus();
      },
      end: now.end
    };
  }

  window.CommanderButtonValue = { field: field, nameOf: nameOf };
  P.value = { create: create };
  P.words = { create: createWords };
})();