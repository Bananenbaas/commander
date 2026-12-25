/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var S = window.CommanderButtonSteps;
  var SHORTEST = 0.2;
  var LONGEST = 5;
  var NOTCH = 0.1;
  var FIRST_HOLD = 1000;
  var Danger = window.CommanderDanger;
  var LOOK_EVERY = 1000;

  function menuOf(ctx, begin, add) {
    return P.menu.create(ctx, {
      what: "actions", chosen: null, own: S.own(ctx),
      onPick: function (line, choice) {
        if (line.plugin) {
          add({ plugin: line.plugin, action: (choice || line).id });
        } else {
          begin(line.id);
        }
      }
    });
  }

  function runsPart(ctx) {
    var F = ctx.fields;
    var W = ctx.words.runs;
    var work = ctx.work;
    var ways = F.choice({
      key: "pop:when", options: [{ id: "press", name: W.press }, { id: "after", name: W.after }, { id: "while", name: W.during }],
      onPick: function (way) {
        if (way === "press" && is.list.length) {
          if (!is.isOff) {
            ctx.deeper("danger", P.danger.create, "pop:when:press");
          }
          return;
        }
        ctx.edit("mode", function (w) {
          w.when = way;
          w.confirmMs = way === "after" ? w.confirmMs || w.held || (is.list.length ? Danger.START_MS : FIRST_HOLD) : 0;
          w.forced = null;
        });
      }
    });
    var during = ways.node.lastElementChild;
    var when = F.row(W.when, ways.node);
    var slide = F.slider({ key: "pop:hold", min: SHORTEST, max: LONGEST, step: NOTCH, say: say, onInput: function (seconds) {
      ctx.edit("confirm", function (w) {
        w.when = "after";
        w.confirmMs = Math.round(seconds * 10) * 100;
        w.forced = null;
      });
    } });
    var hold = F.row(W.howLong, slide.node);
    var help = ctx.api.el("p", "note", W.duringHelp);
    var node = ctx.api.el("div", "bruns");
    var is = Danger.now(ctx.plugins(), work);
    var seen = is.when;
    [when.node, hold.node, help].forEach(function (n) {
      node.appendChild(n);
    });

    function onSlider() {
      return Math.min(LONGEST, Math.max(SHORTEST, is.confirmMs / 1000));
    }

    function say(seconds) {
      var set = is.confirmMs / 1000;
      var on = onSlider();
      var shown = Math.abs(on - seconds) < NOTCH * 0.6 ? set : seconds;
      return (Math.round(shown * 10) / 10 === shown ? shown.toFixed(1) : String(shown)) + " s";
    }

    return {
      node: node,
      show: function () {
        var added = { after: hold.node, while: help }[is.when];
        if (is.when !== seen && added) {
          added.scrollIntoView({ block: "nearest" });
        }
        seen = is.when;
      },
      refresh: function (now) {
        var does = S.acting(work.steps);
        is = now;
        node.hidden = !does.length;
        if (node.hidden) {
          return;
        }
        if (does.length === 1 && S.kindOf(does[0]) === "keys") {
          if (!during.parentNode) {
            ways.node.appendChild(during);
          }
        } else {
          during.remove();
        }
        ways.set(is.when);
        when.say(ctx.errors("mode"));
        hold.node.hidden = is.when !== "after";
        help.hidden = is.when !== "while";
        if (!hold.node.hidden) {
          slide.set(onSlider(), is.leastMs / 1000);
          hold.say(ctx.errors("confirm"));
        }
      }
    };
  }

  function create(ctx) {
    var F = ctx.fields;
    var work = ctx.work;
    var node = ctx.api.el("div", "bdoes");
    var list = ctx.api.el("ol", "bsteplist");
    var runs = runsPart(ctx);
    var add = F.small({ key: "pop:add", text: ctx.words.steps.add, sign: "plus", onClick: function () {
      ctx.deeper("steps", function () {
        return menuOf(ctx, function (kind) {
          ctx.up();
          start(kind);
        }, function (step) {
          ctx.up();
          put(step);
        });
      }, "pop:add");
    } });
    var box = ctx.api.el("div", "brecording");
    var note = ctx.api.el("p", "note");
    var came = ctx.api.el("p", "note");
    var warned = Danger.note();
    var timer = window.setInterval(look, LOOK_EVERY);
    var plugins = null;
    var rows = [];
    var recording = null;
    var menu = null;
    var on = { picking: null, record: changeKeys, move: move, remove: remove, choose: choose, draw: draw };
    on.chosen = work.steps[0] || null;
    warned.node.setAttribute("role", "status");
    [list, box, note, warned.node, add, came, runs.node].forEach(function (n) {
      node.appendChild(n);
    });

    function rowOf(step) {
      return rows.filter(function (r) {
        return r.step === step;
      })[0];
    }

    function choose(step) {
      if (on.chosen !== step && work.steps.indexOf(step) >= 0) {
        on.chosen = step;
        drawRows();
      }
    }

    function start(kind) {
      ctx.fields.setText(note, "");
      if (kind === "keys" || kind === "record") {
        record(kind === "keys" ? "chord" : "steps", null);
        return;
      }
      put(S.fresh(ctx, kind));
    }

    function put(step) {
      ctx.fields.setText(note, "");
      on.chosen = step;
      S.put(ctx, [step]);
      rowOf(step).focus();
    }

    function changeKeys(step) {
      ctx.fields.setText(note, "");
      record("chord", step);
    }

    function record(mode, step) {
      endRecording();
      var target = step;
      recording = P.record.create(ctx, {
        mode: mode,
        onSteps: function (steps) {
          if (target) {
            S.change(ctx, target, function () {
              target.keys = steps[0].keys;
            });
            return;
          }
          S.put(ctx, steps);
          on.chosen = mode === "chord" ? steps[0] : on.chosen;
          target = mode === "chord" ? steps[0] : null;
        },
        onStop: function (said, isLeft) {
          recording = null;
          box.replaceChildren();
          ctx.fields.setText(note, said);
          draw();
          if (!isLeft) {
            (target ? rowOf(target) : rows.length ? add : menu).focus();
          }
        }
      });
      box.replaceChildren(recording.node);
      refresh();
      recording.focus();
    }

    function endRecording() {
      if (recording) {
        recording.end();
      }
    }

    function move(step, by) {
      ctx.edit("action", function (w) {
        var at = w.steps.indexOf(step);
        w.steps.splice(at, 1);
        w.steps.splice(at + by, 0, step);
        w.by.steps = "user";
        S.follow(ctx, w);
      });
      var row = rowOf(step);
      var same = by < 0 ? row.up : row.down;
      (same.disabled ? by < 0 ? row.down : row.up : same).focus();
    }

    function remove(step) {
      var at = work.steps.indexOf(step);
      ctx.edit(S.kindOf(step) === "state" ? "state" : "action", function (w) {
        w.steps.splice(at, 1);
        w.by.steps = "user";
        on.chosen = w.steps[Math.min(at, w.steps.length - 1)] || null;
        S.follow(ctx, w);
      });
      if (on.chosen) {
        rowOf(on.chosen).remove.focus();
      } else {
        menu.focus();
      }
    }

    function drawRows() {
      var steps = work.steps;
      if (steps.length && steps.indexOf(on.chosen) < 0) {
        on.chosen = steps[0];
      }
      rows = steps.map(function (step) {
        return rowOf(step) || S.row(ctx, step, on);
      });
      if (rows.length !== list.children.length || rows.some(function (r, i) { return list.children[i] !== r.node; })) {
        list.replaceChildren.apply(list, rows.map(function (r) {
          return r.node;
        }));
      }
      var view = { many: rows.length > 1, movable: S.acting(steps).length, chosen: on.chosen };
      rows.forEach(function (r, i) {
        r.draw(i, view);
      });
    }

    function draw() {
      if (node.isConnected && !node.hidden) {
        refresh();
      }
    }

    function look() {
      if (plugins !== ctx.plugins()) {
        draw();
      }
    }

    function showMenu(isNeeded) {
      if (menu && !isNeeded) {
        menu.end();
        menu.node.remove();
        menu = null;
      } else if (!menu && isNeeded) {
        menu = menuOf(ctx, start, put);
        node.appendChild(menu.node);
      }
      if (menu) {
        menu.refresh();
      }
    }

    function refresh() {
      plugins = ctx.plugins();
      drawRows();
      list.hidden = !rows.length;
      add.hidden = !rows.length || !!recording;
      box.hidden = !recording;
      note.hidden = !note.textContent;
      came.hidden = work.by.steps !== "value" || !rows.length || !!recording;
      ctx.fields.setText(came, came.hidden ? "" : ctx.words.steps.addedWith(work.came.name));
      var is = Danger.now(ctx.plugins(), work);
      warned.draw(is);
      runs.refresh(is);
      runs.node.hidden = runs.node.hidden || !!recording;
      showMenu(!rows.length && !recording);
      runs.show();
    }

    return {
      node: node, refresh: refresh,
      focus: function () {
        (rows[0] || menu).focus();
      },
      back: function () {
        return !!menu && menu.back();
      },
      end: function () {
        window.clearInterval(timer);
        endRecording();
        showMenu(false);
      }
    };
  }

  P.does = { create: create };
})();
