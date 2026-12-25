/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords.danger;
  var D = window.CommanderButtonDraft;
  var F = window.CommanderFields;
  var START_MS = 1500;
  var LEAST_MS = 1000;
  var EVERY = "*";
  var LOOK_EVERY = 1000;
  var made = 0;

  function listOf(value) {
    return Array.isArray(value) ? value : [];
  }

  function el(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    n.append.apply(n, kids || []);
    return n;
  }

  function isIn(list, step) {
    return list.some(function (one) {
      return one.plugin === step.plugin && one.action === step.action;
    });
  }

  function byId(list, id) {
    return listOf(list).filter(function (one) {
      return one.id === id;
    })[0] || {};
  }

  function dangersIn(plugins, steps, off) {
    return steps.reduce(function (out, step) {
      if (D.stepKind(step) !== "plugin" || isIn(out, step)) {
        return out;
      }
      var plugin = byId(plugins, step.plugin);
      var entry = byId(plugin.actions, step.action);
      var held = listOf(plugin.held);
      return !entry.confirm && held.indexOf(step.action) < 0 && held.indexOf(EVERY) < 0 && !isIn(off, step) ? out :
        out.concat({ plugin: step.plugin, action: step.action, name: entry.name || step.action, warning: entry.warning || "" });
    }, []);
  }

  function now(plugins, b) {
    var list = dangersIn(plugins, b.steps, b.off);
    var isOff = list.length > 0 && !b.confirmMs && list.every(function (one) {
      return isIn(b.off, one);
    });
    var must = list.length > 0 && !isOff;
    return {
      list: list, isOff: isOff, leastMs: must ? LEAST_MS : 0,
      when: must ? "after" : b.when, confirmMs: must ? Math.max(LEAST_MS, b.confirmMs || START_MS) : b.confirmMs
    };
  }

  function ofButton(plugins, button) {
    return now(plugins, {
      steps: button.steps, off: D.holdingOff(button), confirmMs: button.confirmMs,
      when: button.hold ? "while" : button.confirmMs > 0 ? "after" : "press"
    });
  }

  function settle(work, plugins) {
    work.off = work.confirmMs ? [] : work.off.filter(function (one) {
      return isIn(work.steps, one);
    });
    var is = now(plugins, work);
    var before = { when: work.when, confirmMs: work.confirmMs, held: work.held, paused: "" };
    if (is.leastMs && (work.when !== is.when || work.confirmMs !== is.confirmMs)) {
      work.forced = work.forced || before;
      work.off = [];
      work.when = is.when;
      work.confirmMs = work.held = is.confirmMs;
    } else if (!is.list.length && work.forced) {
      Object.assign(work, work.forced, { forced: null });
      window.CommanderButtonWork.tidy(work);
    }
  }

  function namesOf(list) {
    return list.map(function (one) {
      return one.name;
    });
  }

  function note() {
    var words = el("span", "");
    var node = el("p", "bwarned", [window.CommanderSigns.sign("warning"), words]);
    return {
      node: node,
      draw: function (is) {
        node.hidden = !is.isOff;
        F.setText(words, is.isOff ? W.isOff(namesOf(is.list)) : "");
      }
    };
  }

  function create(ctx) {
    var head = el("h2", "bdanger-head", [window.CommanderSigns.sign("warning"), el("span", "", [W.ask])]);
    var says = el("div", "bdanger-says");
    var yes = F.small({ key: "pop:holdoff", text: W.off, onClick: switchOff });
    var node = el("div", "bdanger", [head, says, yes]);
    var timer = window.setInterval(look, LOOK_EVERY);
    var shown = "";
    made += 1;
    head.id = "bdanger-" + made;
    says.id = head.id + "-says";
    node.setAttribute("role", "group");
    node.setAttribute("aria-labelledby", head.id);

    function asked() {
      return now(ctx.plugins(), ctx.work).list;
    }

    function look() {
      var list = asked();
      var key = JSON.stringify(list);
      if (shown === key) {
        return false;
      }
      shown = key;
      says.replaceChildren.apply(says, list.map(function (one) {
        return el("p", "", [[W.then([one.name]), one.warning].filter(Boolean).join(" ")]);
      }));
      return true;
    }

    function switchOff() {
      if (look()) {
        return;
      }
      ctx.edit("mode", function (work) {
        work.when = "press";
        work.confirmMs = 0;
        work.forced = null;
        work.off = asked().map(function (one) {
          return { plugin: one.plugin, action: one.action };
        });
      });
      ctx.up();
    }

    return {
      node: node, asks: head.id + " " + says.id, refresh: look,
      focus: function () {
        yes.focus();
      },
      end: function () {
        window.clearInterval(timer);
      }
    };
  }

  window.CommanderDanger = { START_MS: START_MS, LEAST_MS: LEAST_MS, now: now, ofButton: ofButton, settle: settle, note: note };
  window.CommanderButtonParts.danger = { create: create };
})();
