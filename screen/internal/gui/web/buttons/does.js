/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var S = window.CommanderButtonSteps;
  var SHORTEST = 0.2;
  var LONGEST = 5;
  var NOTCH = 0.1;
  var FIRST_HOLD = 1000;

  function ownList(ctx, onPick) {
    var node = ctx.api.el("div", "bown");
    var shown = "";
    var settle = ctx.fields.rove(node, null);
    node.addEventListener("focusin", function (e) {
      Array.from(node.children).forEach(function (b) {
        b.tabIndex = b === e.target ? 0 : -1;
      });
    });
    return {
      node: node,
      clear: function () {
        shown = "";
        node.replaceChildren();
      },
      refresh: function () {
        var lines = S.own(ctx);
        if (shown === JSON.stringify(lines)) {
          return;
        }
        shown = JSON.stringify(lines);
        node.replaceChildren.apply(node, lines.map(function (line) {
          var b = ctx.api.el("button", "bown-line", line.name);
          b.type = "button";
          b.setAttribute("data-key", "pop:own:" + line.id);
          b.addEventListener("click", function () {
            onPick(line.id);
          });
          return b;
        }));
        settle();
      },
      focus: function () {
        node.firstElementChild.focus();
      },
      end: function () {}
    };
  }

  function runsPart(ctx) {
    var F = ctx.fields;
    var W = ctx.words.runs;
    var work = ctx.work;
    var ways = F.choice({
      key: "pop:when", options: [{ id: "press", name: W.press }, { id: "after", name: W.after }, { id: "while", name: W.during }],
      onPick: function (way) {
        ctx.edit("mode", function (w) {
          w.when = way;
          w.confirmMs = way === "after" ? w.confirmMs || FIRST_HOLD : 0;
        });
      }
    });
    var during = ways.node.lastElementChild;
    var when = F.row(W.when, ways.node);
    var slide = F.slider({ key: "pop:hold", min: SHORTEST, max: LONGEST, step: NOTCH, say: say, onInput: function (seconds) {
      ctx.edit("confirm", function (w) {
        w.confirmMs = Math.round(seconds * 10) * 100;
      });
    } });
    var hold = F.row(W.howLong, slide.node);
    var help = ctx.api.el("p", "note", W.duringHelp);
    var node = ctx.api.el("div", "bruns");
    [when.node, hold.node, help].forEach(function (n) {
      node.appendChild(n);
    });

    function say(seconds) {
      var set = work.confirmMs / 1000;
      var on = Math.min(LONGEST, Math.max(SHORTEST, set));
      var shown = Math.abs(on - seconds) < NOTCH * 0.6 ? set : seconds;
      return (Math.round(shown * 10) / 10 === shown ? shown.toFixed(1) : String(shown)) + " s";
    }

    return {
      node: node,
      refresh: function () {
        var does = S.acting(work.steps);
        node.hidden = !does.length;
        if (node.hidden) {
          return;
        }
        if (does.length === 1 && S.kindOf(does[0]) === "keys") {
          ways.node.appendChild(during);
        } else {
          during.remove();
        }
        ways.set(work.when);
        when.say(ctx.errors("mode"));
        hold.node.hidden = work.when !== "after";
        help.hidden = work.when !== "while";
        if (!hold.node.hidden) {
          slide.set(Math.min(LONGEST, Math.max(SHORTEST, work.confirmMs / 1000)));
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
    var first = ownList(ctx, start);
    var runs = runsPart(ctx);
    var add = F.small({ key: "pop:add", text: ctx.words.steps.add, sign: "plus", onClick: function () {
      ctx.deeper("steps", function () {
        return ownList(ctx, function (kind) {
          ctx.up();
          start(kind);
        });
      }, "pop:add");
    } });
    var box = ctx.api.el("div", "brecording");
    var note = ctx.api.el("p", "note");
    var rows = [];
    var recording = null;
    var on = { picking: null, record: changeKeys, move: move, remove: remove, choose: choose, draw: draw };
    on.chosen = work.steps[0] || null;
    [list, first.node, box, note, add, runs.node].forEach(function (n) {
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
      var step = S.fresh(ctx, kind);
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
            (target ? rowOf(target) : rows.length ? { focus: function () { add.focus(); } } : first).focus();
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
        first.focus();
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

    function refresh() {
      drawRows();
      list.hidden = !rows.length;
      first.node.hidden = rows.length > 0 || !!recording;
      add.hidden = !rows.length || !!recording;
      box.hidden = !recording;
      note.hidden = !note.textContent;
      if (first.node.hidden) {
        first.clear();
      } else {
        first.refresh();
      }
      runs.refresh();
      runs.node.hidden = runs.node.hidden || !!recording;
    }

    return {
      node: node, refresh: refresh,
      focus: function () {
        (rows[0] || first).focus();
      },
      end: endRecording
    };
  }

  P.does = { create: create };
})();
