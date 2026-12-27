/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var C = window.CommanderCrop;
  var ARROWS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
  var FAST = 10;
  var STILL = 3;
  var SAME_SIDE = 0.1;

  function targets(ctx, node) {
    var work = ctx.work;
    var box = C.pictureBox(ctx.device.frame);
    var W = window.CommanderButtonWork;

    function frame() {
      var f = ctx.pictures.frame(work.picture.path);
      return C.validFrame(f) ? f : null;
    }

    function both() {
      return work.show === "picture" && work.over && W.hasWords(work) && (ctx.step() === 1 || ctx.step() === 2);
    }

    function keys() {
      if (both()) {
        return ctx.step() === 1 && C.canCrop(frame(), work.picture.zoom) ? "picture" : "text";
      }
      if (ctx.step() === 1 && work.show === "picture" && work.over) {
        return frame() ? "picture" : "";
      }
      if (ctx.step() !== 2) {
        return "";
      }
      if (work.show === "picture" && !work.over) {
        return frame() ? "picture" : "";
      }
      return W.hasWords(work) ? "text" : "";
    }

    function textAt(drawn) {
      if (work.show !== "picture") {
        return ctx.device.frame && !work.titleOnKey ? drawn && drawn.text || null : C.titlePlace(work);
      }
      if (drawn && drawn.text && drawn.of.titleX === work.titleX && drawn.of.titleY === work.titleY) {
        return drawn.text;
      }
      return Object.assign({}, drawn && drawn.text, ctx.device.frame && typeof work.titleX !== "number" ? { x: 0.5, y: 0.8 } : C.titlePlace(work));
    }

    function textHeight(at) {
      return (at.h || (W.hasName(work) ? 0.4 : 0.2)) * box.ph / box.h;
    }

    function overText(point, at) {
      var r = node.getBoundingClientRect();
      var sx = node.clientWidth / box.w;
      var sy = node.clientHeight / box.h;
      var x = r.left + node.clientLeft + (box.x + at.x * box.pw) * sx;
      var y = r.top + node.clientTop + (box.y + at.y * box.ph) * sy;
      var width = (at.w || 0.3) * box.pw * sx;
      var height = textHeight(at) * node.clientHeight;
      return Math.abs(point.x - x) <= Math.max(14, width / 2 + 5) && Math.abs(point.y - y) <= Math.max(14, height / 2 + 5);
    }

    function under(point, at) {
      if (overText(point, at)) {
        return "text";
      }
      return C.canCrop(frame(), work.picture.zoom) ? "picture" : "";
    }

    return { keys: keys, both: both, textAt: textAt, textHeight: textHeight, under: under, frame: frame, box: box };
  }

  function mover(ctx, node, target, redraw) {
    var work = ctx.work;
    var box = target.box;
    var drag = null;
    var point = null;

    function stands(kind) {
      return kind === "picture" ? { x: work.picture.x, y: work.picture.y } : { x: work.titleX, y: work.titleY, onKey: work.titleOnKey };
    }

    function from(kind) {
      if (kind === "picture") {
        return C.cropCenter(target.frame(), work.picture.zoom, work.picture.x, work.picture.y);
      }
      if (work.show === "picture" && typeof work.titleX === "number") {
        return C.titlePlace(work);
      }
      return target.textAt(ctx.pictures.get(ctx.button(), true)) || target.textAt(ctx.preview());
    }

    function put(kind, at) {
      ctx.edit(kind === "picture" ? "picture" : "title", function (w) {
        if (kind === "picture") {
          w.picture.x = at.x;
          w.picture.y = at.y;
        } else {
          w.titleX = at.x;
          w.titleY = at.y;
          w.titleOnKey = at.onKey === undefined ? !!ctx.device.frame && C.isMoved(w, ctx.device) : at.onKey;
        }
      });
    }

    function move(kind, start, dx, dy) {
      put(kind, kind === "picture" ? C.cropMove(target.frame(), work.picture.zoom, start, dx, dy) : C.titleMove(start, dx, dy, box));
    }

    function follow(e) {
      var dx = e.clientX - drag.x;
      var dy = e.clientY - drag.y;
      if (!drag.moves && Math.max(Math.abs(dx), Math.abs(dy)) < STILL) {
        return;
      }
      drag.moves = true;
      point = { x: e.clientX, y: e.clientY };
      var kx = box.w / node.clientWidth;
      var ky = box.h / node.clientHeight;
      move(drag.kind, drag.from, dx * kx, dy * ky);
    }

    function stop() {
      if (drag) {
        document.removeEventListener("pointermove", follow, true);
        drag = null;
        node.classList.remove("dragging");
        redraw();
        C.dragSignal(false);
      }
    }

    function pointAt(e) {
      if (!drag && target.both()) {
        point = { x: e.clientX, y: e.clientY };
        redraw();
      }
    }

    node.addEventListener("pointerenter", pointAt);
    node.addEventListener("pointermove", pointAt);
    node.addEventListener("pointerleave", function () {
      point = null;
      redraw();
    });
    node.addEventListener("pointerdown", function (e) {
      if (e.button !== 0 || drag) {
        return;
      }
      point = { x: e.clientX, y: e.clientY };
      var kind = redraw();
      var start = kind ? from(kind) : null;
      if (!start) {
        return;
      }
      e.preventDefault();
      node.focus({ preventScroll: true });
      node.setPointerCapture(e.pointerId);
      drag = { kind: kind, x: e.clientX, y: e.clientY, from: start, was: stands(kind), moves: false };
      node.classList.add("dragging");
      redraw();
      C.dragSignal(true);
      document.addEventListener("pointermove", follow, true);
      C.untilLetGo(stop);
    });

    node.addEventListener("keydown", function (e) {
      var by = ARROWS[e.key];
      var kind = target.keys();
      if (e.key === "Escape" && drag) {
        e.preventDefault();
        var was = drag;
        stop();
        put(was.kind, was.was);
      } else if (by && kind && !drag && !e.ctrlKey && !e.altKey && !e.metaKey) {
        e.preventDefault();
        point = null;
        redraw();
        var step = e.shiftKey ? FAST : 1;
        var start = from(kind);
        if (start) {
          move(kind, start, by[0] * step, by[1] * step);
        }
      }
    });

    node.addEventListener("keyup", function (e) {
      if (e.key === "Tab" && !drag) {
        point = null;
        redraw();
      }
    });

    return function (keys, at) {
      var pointing = !!(keys && target.both() && (drag || point));
      node.classList.toggle("pointing", pointing);
      if (drag) {
        return drag.kind;
      }
      return pointing ? target.under(point, at) : keys;
    };
  }

  function create(ctx) {
    var F = ctx.fields;
    var el = ctx.api.el;
    var rimmed = ctx.device.frame && ctx.device.frame.margin > 0;
    var node = el("div", "bpop-stage");
    var picture = el("img");
    var rim = el("span", "brim");
    var hint = el("span", "bhint");
    var drag = el("span", "bhint-drag");
    var keys = el("span", "bhint-keys");
    var error = el("p", "note error");
    var target = targets(ctx, node);
    var underPointer = mover(ctx, node, target, drawMoves);
    var kind = "";
    var at = C.titlePlace(ctx.work);
    picture.alt = "";
    picture.draggable = false;
    error.hidden = true;
    hint.appendChild(drag);
    hint.appendChild(keys);
    rim.setAttribute("aria-hidden", "true");
    node.setAttribute("data-key", "pop:stage");
    [picture, rim, hint, error].forEach(function (n) {
      node.appendChild(n);
    });
    if (rimmed) {
      rim.style.inset = ctx.device.frame.margin / ctx.device.frame.side * 100 + "%";
    }

    function drawMoves() {
      var over = underPointer(kind, at);
      rim.hidden = !rimmed || over !== "picture";
      node.classList.toggle("movable", !!over);
      F.setText(drag, over === "picture" ? ctx.words.picture.drag : ctx.words.looks.drag);
      return over;
    }

    function drawKeys(drawn) {
      kind = error.hidden ? target.keys() : "";
      at = target.textAt(drawn) || C.titlePlace(ctx.work);
      var says = kind === "picture" ? ctx.words.picture : ctx.words.looks;
      hint.hidden = !kind;
      F.setText(keys, says.keys);
      if (!node.classList.contains("pointing") || Math.abs(at.y - 0.5) > SAME_SIDE) {
        hint.classList.toggle("above", !!kind && window.CommanderButtonWork.hasWords(ctx.work) && at.y > 0.5);
      }
      if (kind) {
        node.tabIndex = 0;
        node.setAttribute("role", "img");
        node.setAttribute("aria-label", ctx.words.looks.preview + " " + says.keys);
      } else if (document.activeElement !== node) {
        ["tabindex", "role", "aria-label"].forEach(function (name) {
          node.removeAttribute(name);
        });
      }
    }

    function fitHint() {
      hint.classList.remove("outside");
      if (kind && target.both()) {
        var box = target.box;
        var center = (box.y + at.y * box.ph) / box.h;
        var room = (hint.classList.contains("above") ? center : 1 - center) - target.textHeight(at) / 2;
        hint.classList.toggle("outside", room * node.clientHeight < hint.offsetHeight);
      }
    }

    return {
      node: node,
      refresh: function () {
        var drawn = ctx.preview();
        if (drawn) {
          F.setText(error, drawn.error || "");
          error.hidden = !drawn.error;
          picture.hidden = !drawn.src;
          if (drawn.src && picture.getAttribute("src") !== drawn.src) {
            picture.src = drawn.src;
          }
        }
        drawKeys(drawn);
        drawMoves();
        fitHint();
      }
    };
  }

  window.CommanderButtonStage = { create: create };
})();
