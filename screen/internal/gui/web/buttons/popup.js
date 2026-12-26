/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var F = window.CommanderFields;
  var P = window.CommanderButtonParts;
  var Work = window.CommanderButtonWork;
  var Frame = window.CommanderButtonPopupFrame;
  var STEPS = {
    1: { name: W.shows.heading, parts: ["shows"] },
    2: { name: W.looks.heading, parts: ["flips", "words", "crop", "look"] },
    3: { name: W.steps.heading, parts: ["does"] }
  };
  var RUNS = ["action", "state", "mode", "confirm"];
  var STEP_OF = { title: 1, plugin: 1, picture: 1, symbol: 2, symbolSize: 2, color: 2, titleColor: 2, font: 2, action: 3, mode: 3, confirm: 3, state: 3 };

  function turns() {
    var last = {};
    function now(field) {
      var mine = last[field];
      return function () {
        return last[field] === mine;
      };
    }
    return {
      now: now,
      next: function (field) {
        last[field] = {};
        return now(field);
      }
    };
  }

  function names() {
    var out = {};
    Object.keys(STEPS).forEach(function (step) {
      out[step] = STEPS[step].name;
    });
    return out;
  }

  function problems() {
    var list = [];
    var asked = {};
    function stepOf(e) {
      return typeof e.step === "number" && e.step >= 0 ? e.step : -1;
    }
    return {
      set: function (errors) {
        list = errors;
      },
      asking: function () {
        asked = {};
      },
      ask: function (field, step) {
        var at = stepOf({ step: step });
        asked[field + " " + at] = true;
        var found = list.filter(function (e) {
          return e.field === field && stepOf(e) === at;
        })[0];
        return found ? found.message : "";
      },
      add: function (field, message, step) {
        list = list.concat({ field: field, step: step, message: message });
      },
      drop: function (field) {
        list = list.filter(function (e) {
          return e.field !== field && !((field === "state" || field === "plugin") && e.field === "action" && stepOf(e) < 0);
        });
      },
      notAsked: function () {
        return list.filter(function (e) {
          return !asked[e.field + " " + stepOf(e)];
        }).map(function (e) {
          return e.message;
        });
      },
      goTo: function (steps, now) {
        var at = list.map(function (e) {
          return STEP_OF[e.field];
        }).filter(function (step) {
          return steps.indexOf(step) >= 0;
        });
        return !at.length || at.indexOf(now) >= 0 ? now : at[0];
      }
    };
  }

  function makeContext(p, api, store, pictures, saving, act) {
    var device = api.device;
    function listed(name) {
      return function () {
        var list = typeof api[name] === "function" ? api[name]() : [];
        return Array.isArray(list) ? list : [];
      };
    }
    var latest = pictures.latest();
    function button() {
      return Work.finish(p.work);
    }
    return {
      api: api, device: device, words: W, fields: F, pictures: pictures, work: p.work, isNew: p.isNew, place: p.place,
      step: function () {
        return p.step;
      },
      edit: act.edit, wait: saving.wait, turns: turns(), errors: p.problems.ask, deeper: act.deeper, up: act.up, say: act.say, button: button,
      preview: function () {
        return latest(button());
      },
      isCut: function () {
        var drawn = latest(button());
        return !!drawn && !!drawn.cut;
      },
      list: function () {
        return D.sorted(store.list().filter(function (b) {
          return b.page !== p.place.page || b.position !== p.place.position;
        }).concat(button()));
      },
      states: function () {
        var saved = store.saved();
        return saved && Array.isArray(saved.states) ? saved.states : [];
      },
      plugins: listed("plugins"), games: listed("games")
    };
  }

  function fillSide(ctx, ui) {
    var stage = window.CommanderButtonStage.create(ctx);
    var loupe = window.CommanderButtonLoupe.create(ctx);
    ui.side.appendChild(stage.node);
    ui.side.appendChild(loupe.node);
    return {
      closeFirst: loupe.closeFirst,
      refresh: function () {
        stage.refresh();
        loupe.refresh();
      },
      end: function () {
        if (loupe.end) {
          loupe.end();
        }
      }
    };
  }

  function keysOf(p, ui, saving, side, act) {
    function goBack() {
      return (p.level ? [p.level.part] : p.parts).some(function (part) {
        return !!part.back && part.back();
      });
    }

    return function (e) {
      if (e.defaultPrevented) {
        return;
      }
      if (p.bar && e.key !== "Tab") {
        if (e.key === "Escape" && !saving.busy()) {
          e.preventDefault();
          act.keepEditing();
        }
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        if (saving.busy() && !saving.sealed()) {
          act.close();
        } else if (!saving.busy() && !F.closeTip() && !side.closeFirst() && !goBack()) {
          (p.level ? act.up : act.close)();
        }
      } else if (e.ctrlKey && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "s") {
        e.preventDefault();
        if (!ui.save.hidden) {
          act.save();
        }
      } else if (e.key === "Enter" && (e.repeat || e.target.matches("input:not([type='range']), textarea"))) {
        e.preventDefault();
        if (!e.repeat) {
          (p.level ? act.up : ui.next.hidden ? act.save : act.next)();
        }
      } else if (e.key === "Tab") {
        Frame.keepTab(ui.dialog, e);
      }
    };
  }

  function run(o, api, store, pictures, on) {
    var button = store.at(o.place.page, o.place.position);
    var p = {
      place: { page: o.place.page, position: o.place.position }, isNew: !button, work: Work.begin(button, o.place, api.device),
      opened: store.opened(o.place.page, o.place.position), problems: problems(),
      step: 0, far: 0, parts: [], level: null, bar: null, from: null, other: null, said: "", text: ""
    };
    var first = Work.finish(p.work);
    var saving = window.CommanderButtonPopupSave.create(api, {
      failed: failed, changed: on.changed, drawn: draw, answered: answer,
      send: function (begins) {
        return store.saveButton(p.place.page, p.place.position, Work.finish(p.work), p.opened, begins, { waits: isFree, took: answerLate });
      }
    });
    var ui = Frame.make(o.steps, names(), p.isNew, { step: go, cancel: close, back: back, next: next, save: save });
    var ctx = makeContext(p, api, store, pictures, saving, { edit: edit, deeper: deeper, up: up, say: say });
    var side = fillSide(ctx, ui);
    Frame.oneThing(ui.dialog);
    ui.dialog.addEventListener("keydown", keysOf(p, ui, saving, side, { close: close, up: up, next: next, save: save, keepEditing: api.keepEditing }));
    ui.dialog.addEventListener("focusin", function (e) {
      p.from = p.bar && p.bar.contains(e.target) ? p.from : e.target;
    });
    ui.dialog.addEventListener("cancel", function (e) {
      e.preventDefault();
    });
    document.body.appendChild(ui.dialog);
    ui.dialog.showModal();
    var unfollow = Frame.follow(function () {
      Frame.stand(ui, api.device.ratio);
      refresh();
    });
    Frame.stand(ui, api.device.ratio);
    go(p.isNew ? o.steps[0] : o.step);

    function refresh() {
      p.problems.asking();
      (p.level ? [p.level.part] : p.parts).forEach(function (part) {
        part.refresh();
      });
      side.refresh();
      draw();
    }

    function drawn() {
      side.refresh();
      (p.level ? [p.level.part] : p.parts).forEach(function (part) {
        if (part.drawn) {
          part.drawn();
        }
      });
    }

    function isEmptied() {
      return !p.work.asText && !Work.showsSomething(p.work);
    }

    function draw() {
      var last = !p.isNew || p.step === o.steps[o.steps.length - 1];
      var text = [p.text].concat(p.problems.notAsked(), isEmptied() ? W.looks.nothingLeft : []).filter(Boolean).join(" ");
      Frame.draw(ui, {
        name: STEPS[p.step].name, step: p.step, far: p.isNew ? p.far : 0, said: p.said || text, wrong: !p.said && !!text,
        first: !p.isNew || p.step === o.steps[0], last: last, deeper: !!p.level, question: !!p.level && !!p.level.part.asks,
        nothing: isEmptied() || p.isNew && !Work.showsSomething(p.work) || p.parts.some(function (part) { return !!part.isOpen && part.isOpen(); }),
        busy: saving.busy(), sealed: saving.sealed(), asks: !!p.bar
      });
    }

    function endParts() {
      if (p.level) {
        endLevel();
      }
      p.parts.forEach(function (part) {
        part.end();
      });
      p.parts = [];
    }

    function focusFirst(parts) {
      parts.some(function (part) {
        part.focus();
        return ui.body.contains(document.activeElement);
      });
      if (!ui.body.contains(document.activeElement)) {
        ui.steps[o.steps.indexOf(p.step)].node.focus();
      }
    }

    function go(step) {
      if (step === p.step) {
        up();
        return;
      }
      F.closeTip();
      endParts();
      p.step = step;
      p.far = Math.max(p.far, step);
      p.said = "";
      p.parts = STEPS[step].parts.filter(function (name) {
        return !!P[name];
      }).map(function (name) {
        return P[name].create(ctx);
      });
      ui.body.replaceChildren.apply(ui.body, p.parts.map(function (part) {
        return part.node;
      }));
      ui.body.scrollTop = 0;
      refresh();
      focusFirst(p.parts);
    }

    function next() {
      go(o.steps[o.steps.indexOf(p.step) + 1]);
    }

    function back() {
      if (p.level) {
        up();
      } else {
        go(o.steps[o.steps.indexOf(p.step) - 1]);
      }
    }

    function failed(field, text, step) {
      if (!saving.sealed()) {
        p.problems.drop(field);
        p.problems.add(field, text, step);
        refresh();
      }
    }

    function edit(field, fn) {
      if (saving.sealed()) {
        return;
      }
      var fields = [].concat(field);
      var steps = D.copy(p.work.steps);
      fn(p.work);
      Work.tidy(p.work);
      window.CommanderButtonSteps.followText(ctx, p.work);
      if (!D.alike(steps, p.work.steps) || fields.some(function (one) { return RUNS.indexOf(one) >= 0; })) {
        window.CommanderDanger.settle(p.work, ctx.plugins());
      }
      p.said = p.text = "";
      fields.forEach(p.problems.drop);
      refresh();
      on.changed();
    }

    function say(text) {
      p.said = text || "";
      draw();
    }

    function endLevel() {
      p.level.part.end();
      p.level.part.node.remove();
      p.level = null;
      ui.back.removeAttribute("aria-describedby");
      ui.body.removeAttribute("data-level");
    }

    function deeper(name, make, backKey) {
      F.closeTip();
      if (p.level) {
        endLevel();
      }
      p.level = { name: name, part: make(ctx), back: backKey };
      p.parts.forEach(function (part) {
        part.node.hidden = true;
      });
      ui.body.setAttribute("data-level", name);
      ui.body.appendChild(p.level.part.node);
      refresh();
      if (p.level.part.asks) {
        ui.back.setAttribute("aria-describedby", p.level.part.asks);
        ui.back.focus();
      } else {
        focusFirst([p.level.part]);
      }
    }

    function up() {
      if (!p.level) {
        return;
      }
      var key = p.level.back;
      F.closeTip();
      endLevel();
      p.parts.forEach(function (part) {
        part.node.hidden = false;
      });
      p.said = "";
      refresh();
      var to = key ? ui.dialog.querySelector("[data-key=" + JSON.stringify(key) + "]") : null;
      if (to) {
        to.focus();
      }
      if (!to || document.activeElement !== to) {
        focusFirst(p.parts);
      }
    }

    function save() {
      if (saving.busy() || ui.save.disabled) {
        return;
      }
      F.closeTip();
      p.said = p.text = "";
      p.other = null;
      p.problems.set([]);
      saving.start();
      ui.save.focus();
    }

    function isFree() {
      return !saving.busy() && !saving.sealed();
    }

    function answerLate(res, sent) {
      if (isFree() && res.ok && !D.alike(Work.finish(p.work), sent)) {
        p.text = "";
        draw();
      } else if (isFree()) {
        answer(res);
      }
    }

    function answer(res) {
      if (res && (res.ok || res.kind === "gone")) {
        close(res.ok);
        if (res.ok && api.savedNow) {
          api.savedNow();
        }
        return;
      }
      saving.finish(false);
      if (res) {
        p.text = res.text;
        p.other = res.other || null;
        p.problems.set(res.errors);
      }
      var step = p.problems.goTo(o.steps, p.step);
      if (step !== p.step) {
        go(step);
      } else {
        refresh();
      }
      var wrong = (p.level ? p.level.part.node : ui.body).querySelector("[aria-invalid='true']");
      if (wrong) {
        p.from = wrong;
        wrong.focus();
      }
      on.ended();
    }

    function saveNow() {
      if (ui.save.disabled) {
        go(isEmptied() ? 2 : o.steps[0]);
        return Promise.resolve(false);
      }
      return saving.result(save);
    }

    function ask(bar) {
      if (p.bar === bar) {
        return;
      }
      p.bar = bar;
      if (bar) {
        F.closeTip();
        ui.foot.appendChild(bar);
      }
      draw();
      focus();
    }

    function focus() {
      if (p.bar) {
        p.bar.querySelector("button").focus();
        return;
      }
      if (ui.dialog.contains(p.from)) {
        p.from.focus();
      }
      if (!ui.dialog.contains(document.activeElement)) {
        focusFirst(p.level ? [p.level.part] : p.parts);
      }
    }

    function away() {
      var button = Work.finish(p.work);
      o.back = "";
      close(false);
      if (!D.alike(button, first)) {
        store.keep(p.opened, button);
      }
    }

    function close(saved) {
      saving.end(!!saved);
      unfollow();
      F.closeTip();
      endParts();
      side.end();
      ui.dialog.close();
      ui.dialog.remove();
      on.closed();
      var to = o.back ? document.querySelector("[data-key=" + JSON.stringify(o.back) + "]") : null;
      if (to) {
        to.focus({ preventScroll: true });
      }
      o.onClose(p.other);
      on.ended();
    }

    return {
      drawn: drawn, ask: ask, focus: focus, save: saveNow, stopWaiting: saving.stopWaiting, away: away, leave: close, saving: saving.busy,
      changed: function () {
        return saving.waiting() || !D.alike(Work.finish(p.work), first);
      }
    };
  }

  function create(api, store, pictures) {
    var now = null;
    var told = false;

    function changed() {
      return !!now && now.changed();
    }

    function tell() {
      told = changed();
      if (api.onPopup) {
        api.onPopup();
      }
    }

    function when(what, otherwise) {
      return function (value) {
        return now ? now[what](value) : otherwise;
      };
    }

    var on = {
      closed: function () {
        now = null;
      },
      ended: tell,
      changed: function () {
        if (changed() !== told) {
          tell();
        }
      }
    };
    pictures.onDrawn(function () {
      if (now) {
        now.drawn();
      }
    });
    return {
      open: function (o) {
        if (!now) {
          now = run(o, api, store, pictures, on);
        }
      },
      isOpen: function () {
        return !!now;
      },
      changed: changed, saving: when("saving", false), stopWaiting: when("stopWaiting", false),
      save: when("save", Promise.resolve(true)), ask: when("ask"), focus: when("focus"), away: when("away"), leave: when("leave")
    };
  }

  window.CommanderButtonPopup = { create: create };
})();