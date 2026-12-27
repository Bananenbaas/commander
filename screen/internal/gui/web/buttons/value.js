/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var F = window.CommanderFields;
  var P = window.CommanderButtonParts;
  var Offers = window.CommanderOffers;
  var Fill = window.CommanderButtonFill;
  var Live = window.CommanderLiveValues;

  function el(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    (kids || []).forEach(function (k) {
      n.appendChild(k);
    });
    return n;
  }

  function problemOf(what, plugin, found) {
    if (!found.plugin) {
      return W.menu.noPlugin[what](plugin);
    }
    return found.running && !found.line ? W.menu.notOffered[what](found.name) : "";
  }

  function openList(ctx, o, backKey) {
    ctx.deeper(o.what, function (level) {
      return P.menu.create(level, {
        what: o.what, valuesOnly: o.valuesOnly, canShow: ctx.device.can.value, chosen: o.chosen(), own: [], onPick: o.onPick
      });
    }, backKey);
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
      openList(ctx, Object.assign({}, o, { onPick: function (line, choice) {
        o.onPick(line, choice);
        ctx.up();
      } }), button.getAttribute("data-key"));
    }

    return {
      node: row.node, button: button, say: row.say,
      draw: function (value) {
        var c = o.chosen();
        var found = o.find(ctx.plugins(), c);
        var key = c.plugin + "\n" + c.id + "\n" + c.action;
        var problem = problemOf(c.id ? "values" : "actions", c.plugin, found);
        known[key] = found.line ? found.line.name : known[key] || c.id || c.action;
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
    var timer = window.setInterval(tick, Live.LOOK_EVERY);
    var asked = "";
    var last = "";
    var said = "";

    function shown() {
      return window.CommanderButtonWork.usesValue(ctx.work) && ctx.work.value.id ? { plugin: ctx.work.value.plugin, id: ctx.work.value.id } : null;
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
      var now = c ? Live.stateOf(ctx.plugins(), data, c.plugin, c.id).key : last;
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
        Live.ask(data, c.plugin, found);
      }
    }

    function isOpen() {
      var body = node.closest(".bpop-body");
      return !!body && !body.hasAttribute("data-level");
    }

    function tick() {
      if (isOpen()) {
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

  function create(ctx, overlay) {
    var node = el("div", "bvalue");
    var runs = el("p", "note");
    var menu = null;
    var one = field(ctx, {
      what: "all", valuesOnly: overlay, key: "pop:value", label: W.looks.fromPlugin, find: Offers.findChosen,
      chosen: function () {
        if (overlay) {
          return { plugin: ctx.work.value.plugin, id: ctx.work.value.id, action: "" };
        }
        return Fill.chosenIn(ctx.work);
      },
      onPick: function (line, action) {
        Fill.choose(ctx, line, action, overlay);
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
          what: "all", canShow: ctx.device.can.value, chosen: null, own: [],
          onPick: function (line, action) {
            Fill.choose(ctx, line, action);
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
      one.draw(now.text());
      one.say(ctx.errors("plugin"));
      F.setText(runs, pressSays());
      runs.hidden = !runs.textContent;
    }

    function pressSays() {
      var step = Fill.onlyStep(ctx.work);
      if (!step) {
        return ctx.work.steps.length ? W.shows.keeps(ctx.work.steps.length) : W.shows.runsNothing;
      }
      var found = Offers.find(ctx.plugins(), "actions", step.plugin, step.action);
      var is = window.CommanderDanger.now(ctx.plugins(), ctx.work);
      if (!found.line) {
        return "";
      }
      var name = (found.choice || found.line).name;
      return is.when === "after" ? W.shows.holds(name, is.confirmMs) : W.shows.runs(name);
    }

    return {
      node: node,
      refresh: function () {
        showMenu(!ctx.work.value.id && !ctx.work.only);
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

  window.CommanderButtonValue = { field: field, openList: openList, live: live };
  P.value = { create: create };
})();