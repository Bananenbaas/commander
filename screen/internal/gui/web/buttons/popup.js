/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var F = window.CommanderFields;
  var P = window.CommanderButtonParts;
  var Work = window.CommanderButtonWork;
  var STEPS = {
    1: { name: W.shows.heading, parts: ["shows"] },
    2: { name: W.looks.heading, parts: ["words", "look", "crop"] },
    3: { name: W.steps.heading, parts: ["does"] }
  };
  var RUNS = ["action", "state", "mode", "confirm"];
  var STEP_OF = { title: 1, plugin: 1, picture: 1, symbol: 2, color: 2, font: 2, action: 3, mode: 3, confirm: 3, state: 3 };
  var WIDEST = 880;
  var HIGHEST = 600;
  var BESIDE = 48;
  var ABOVE = 32;
  var TWO_COLUMNS = 702;
  var PREVIEW = 300;
  var PREVIEW_SHARE = 0.34;
  var PREVIEW_LOW = 96;
  var UNDER_PREVIEW = 128;

  function build(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    (kids || []).forEach(function (k) {
      n.appendChild(k);
    });
    return n;
  }

  function footButton(key, text, onClick) {
    var b = build("button", "btn");
    b.type = "button";
    b.textContent = text;
    b.setAttribute("data-key", "pop:" + key);
    b.addEventListener("click", function (e) {
      if (e.detail < 2) {
        onClick();
      }
    });
    return b;
  }

  function stepButton(step, numbered, onClick) {
    var b = build("button", "tab bpop-step");
    b.type = "button";
    b.setAttribute("data-key", "pop:step:" + step);
    if (numbered) {
      b.appendChild(build("span", "bpop-number")).textContent = String(step);
      b.setAttribute("aria-label", step + " " + STEPS[step].name);
    }
    b.appendChild(build("span", "")).textContent = STEPS[step].name;
    b.addEventListener("click", function () {
      onClick(step);
    });
    return { step: step, node: b };
  }

  function frame(steps, isNew, on) {
    var ui = {
      steps: steps.map(function (step) {
        return stepButton(step, isNew, on.step);
      }),
      side: build("div", "bpop-side"), body: build("div", "bpop-body"),
      cancel: footButton("cancel", W.popup.cancel, on.cancel), line: build("p", "note bpop-line"),
      back: footButton("back", W.popup.back, on.back), next: footButton("next", W.popup.next, on.next), save: footButton("save", W.popup.save, on.save)
    };
    ui.top = build("div", "bpop-top", ui.steps.map(function (s) {
      return s.node;
    }));
    ui.mid = build("div", "bpop-mid", [ui.side, ui.body]);
    ui.next.classList.add("primary");
    ui.save.classList.add("primary");
    ui.line.setAttribute("role", "status");
    ui.dialog = build("dialog", "bpop", [ui.top, ui.mid, build("div", "bpop-foot", [ui.cancel, ui.line, ui.back, ui.next, ui.save])]);
    return ui;
  }

  function stand(ui, ratio) {
    var main = document.getElementById("main").getBoundingClientRect();
    var left = Math.max(0, main.left);
    var top = Math.max(0, main.top);
    var room = Math.min(window.innerWidth, main.right) - left;
    var high = Math.min(window.innerHeight, main.bottom) - top;
    var width = Math.min(WIDEST, room - BESIDE);
    var height = Math.min(HIGHEST, high - ABOVE);
    var wide = width >= TWO_COLUMNS;
    [["left", left + (room - width) / 2], ["top", top + (high - height) / 2], ["width", width], ["height", height]].forEach(function (v) {
      ui.dialog.style.setProperty(v[0], v[1] + "px");
    });
    ui.dialog.classList.toggle("narrow", !wide);
    var fits = (ui.mid.getBoundingClientRect().height - UNDER_PREVIEW) / ratio;
    var across = wide ? Math.floor(Math.max(PREVIEW_LOW, Math.min(PREVIEW, width * PREVIEW_SHARE, fits))) : Math.round(PREVIEW_LOW / ratio);
    ui.dialog.style.setProperty("--ps", across + "px");
    ui.dialog.style.setProperty("--pv", (wide ? Math.round(across * ratio) : PREVIEW_LOW) + "px");
  }

  function follow(fn) {
    var main = document.getElementById("main");
    var last = "";
    function look() {
      var r = main.getBoundingClientRect();
      var now = [r.left, r.top, r.width, r.height, window.innerWidth, window.innerHeight].join(" ");
      if (last && last !== now) {
        fn();
      }
      last = now;
    }
    var watch = new ResizeObserver(look);
    look();
    watch.observe(main);
    window.addEventListener("resize", look);
    return function () {
      watch.disconnect();
      window.removeEventListener("resize", look);
    };
  }

  function keepTab(dialog, e) {
    var all = Array.prototype.filter.call(dialog.querySelectorAll("button, input, select, textarea, [tabindex='0']"), function (n) {
      return n.tabIndex >= 0 && !n.disabled && n.getClientRects().length > 0 && !n.closest("[inert]");
    });
    var at = all.indexOf(document.activeElement);
    if (at < 0 || at === (e.shiftKey ? 0 : all.length - 1)) {
      e.preventDefault();
      all[e.shiftKey ? all.length - 1 : 0].focus();
    }
  }

  function oneThing(dialog) {
    var pressed = null;
    function thing(e) {
      return e.target.closest("button, input, select, textarea, [role='option']") || e.target;
    }
    ["mousedown", "click"].forEach(function (type) {
      dialog.addEventListener(type, function (e) {
        if (e.detail < 2) {
          pressed = thing(e);
        } else if (thing(e) !== pressed) {
          e.preventDefault();
          e.stopPropagation();
        }
      }, true);
    });
  }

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

  function answers(api, failed) {
    var open = [];
    return {
      wait: function (field, promise, stepOf) {
        var mine = promise.then(function (text) {
          return typeof text === "string" ? text : "";
        }, function (err) {
          return api.plainError(W.shows.noFile, err);
        }).then(function (text) {
          open.splice(open.indexOf(mine), 1);
          if (text) {
            failed(field, text, stepOf ? stepOf() : -1);
          }
          return !text;
        });
        open.push(mine);
      },
      all: function all(before) {
        return !open.length ? Promise.resolve(before) : Promise.all(open).then(function (fine) {
          return all(before && fine.every(Boolean));
        });
      }
    };
  }

  function makeContext(p, api, store, pictures, act) {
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
      edit: act.edit, wait: p.answers.wait, turns: turns(), errors: p.problems.ask, deeper: act.deeper, up: act.up, say: act.say, button: button,
      preview: function () {
        return latest(button());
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

  function run(o, api, store, pictures, closed) {
    var button = store.at(o.place.page, o.place.position);
    var p = {
      place: { page: o.place.page, position: o.place.position }, isNew: !button, work: Work.begin(button, o.place, api.device),
      opened: store.opened(o.place.page, o.place.position), problems: problems(), answers: answers(api, failed),
      step: 0, far: 0, parts: [], level: null, busy: false, sealed: false, over: false, other: null, said: "", text: ""
    };
    var first = Work.finish(p.work);
    var ui = frame(o.steps, p.isNew, { step: go, cancel: close, back: back, next: next, save: save });
    var ctx = makeContext(p, api, store, pictures, { edit: edit, deeper: deeper, up: up, say: say });
    var stage = window.CommanderButtonStage.create(ctx);
    var loupe = window.CommanderButtonLoupe.create ? window.CommanderButtonLoupe.create(ctx) : null;
    ui.side.appendChild(stage.node);
    if (loupe) {
      ui.side.appendChild(loupe.node);
    }
    oneThing(ui.dialog);
    ui.dialog.addEventListener("keydown", onKey);
    ui.dialog.addEventListener("cancel", function (e) {
      e.preventDefault();
    });
    document.body.appendChild(ui.dialog);
    ui.dialog.showModal();
    var unfollow = follow(function () {
      stand(ui, api.device.ratio);
      refresh();
    });
    stand(ui, api.device.ratio);
    go(p.isNew ? o.steps[0] : o.step);

    function drawn() {
      stage.refresh();
      if (loupe) {
        loupe.refresh();
      }
    }

    function refresh() {
      p.problems.asking();
      (p.level ? [p.level.part] : p.parts).forEach(function (part) {
        part.refresh();
      });
      drawn();
      draw();
    }

    function draw() {
      var last = !p.isNew || p.step === o.steps[o.steps.length - 1];
      var text = [p.text].concat(p.problems.notAsked()).filter(Boolean).join(" ");
      ui.dialog.setAttribute("aria-label", STEPS[p.step].name);
      ui.steps.forEach(function (s) {
        s.node.disabled = p.isNew && s.step > p.far;
        s.node.setAttribute("aria-current", s.step === p.step ? "step" : "false");
      });
      F.setText(ui.line, p.said || text);
      ui.line.classList.toggle("error", !p.said && !!text);
      ui.back.hidden = !p.level && (!p.isNew || p.step === o.steps[0]);
      ui.next.hidden = last;
      ui.save.hidden = !last;
      ui.next.disabled = !!p.level;
      ui.save.disabled = p.isNew && !Work.showsSomething(p.work);
      ui.cancel.disabled = p.busy && p.sealed;
      ui.back.disabled = p.busy;
      ui.top.inert = ui.mid.inert = p.busy;
      F.setText(ui.save, p.busy ? W.popup.saving : W.popup.save);
      if (p.busy) {
        ui.save.setAttribute("aria-busy", "true");
      } else {
        ui.save.removeAttribute("aria-busy");
      }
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
      if (!p.sealed) {
        p.problems.drop(field);
        p.problems.add(field, text, step);
        refresh();
      }
    }

    function edit(field, fn) {
      if (p.sealed) {
        return;
      }
      var fields = [].concat(field);
      fn(p.work);
      Work.tidy(p.work);
      if (fields.some(function (one) { return RUNS.indexOf(one) >= 0; })) {
        window.CommanderDanger.settle(p.work, ctx.plugins());
      }
      p.said = p.text = "";
      fields.forEach(p.problems.drop);
      refresh();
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

    function goBack() {
      return (p.level ? [p.level.part] : p.parts).some(function (part) {
        return !!part.back && part.back();
      });
    }

    function onKey(e) {
      if (e.defaultPrevented) {
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        if (p.busy && !p.sealed) {
          close();
        } else if (!p.busy && !F.closeTip() && !(loupe && loupe.closeFirst()) && !goBack()) {
          (p.level ? up : close)();
        }
      } else if (e.ctrlKey && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "s") {
        e.preventDefault();
        if (!ui.save.hidden) {
          save();
        }
      } else if (e.key === "Enter" && (e.repeat || e.target.matches("input:not([type='range']), textarea"))) {
        e.preventDefault();
        if (!e.repeat) {
          (p.level ? up : ui.next.hidden ? save : next)();
        }
      } else if (e.key === "Tab") {
        keepTab(ui.dialog, e);
      }
    }

    function save() {
      if (p.busy || ui.save.disabled) {
        return;
      }
      F.closeTip();
      p.busy = true;
      p.said = p.text = "";
      p.other = null;
      p.problems.set([]);
      draw();
      ui.save.focus();
      p.answers.all(true).then(function (fine) {
        if (!p.over) {
          send(fine);
        }
      });
    }

    function send(fine) {
      p.sealed = fine;
      draw();
      Promise.resolve().then(function () {
        return fine ? store.saveButton(p.place.page, p.place.position, Work.finish(p.work), p.opened) : null;
      }).then(answer, function (err) {
        answer({ ok: false, kind: "error", errors: [], text: api.plainError(W.page.notSaved, err) });
      });
    }

    function answer(res) {
      p.busy = p.sealed = false;
      if (res && (res.ok || res.kind === "gone")) {
        close();
        if (res.ok && api.savedNow) {
          api.savedNow();
        }
        return;
      }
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
        wrong.focus();
      }
    }

    function close() {
      p.sealed = p.over = true;
      unfollow();
      F.closeTip();
      endParts();
      if (loupe && loupe.end) {
        loupe.end();
      }
      ui.dialog.close();
      ui.dialog.remove();
      closed();
      var to = o.back ? document.querySelector("[data-key=" + JSON.stringify(o.back) + "]") : null;
      if (to) {
        to.focus({ preventScroll: true });
      }
      o.onClose(p.other);
    }

    return {
      drawn: drawn,
      changed: function () {
        return !D.alike(Work.finish(p.work), first);
      }
    };
  }

  function create(api, store, pictures) {
    var now = null;
    pictures.onDrawn(function () {
      if (now) {
        now.drawn();
      }
    });
    return {
      open: function (o) {
        if (!now) {
          now = run(o, api, store, pictures, function () {
            now = null;
          });
        }
      },
      isOpen: function () {
        return !!now;
      },
      changed: function () {
        return !!now && now.changed();
      }
    };
  }

  window.CommanderButtonPopup = { create: create, follow: follow, keepTab: keepTab };
})();