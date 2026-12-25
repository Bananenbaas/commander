/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var C = window.CommanderCrop;
  var ARROWS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
  var FAST = 10;
  var STILL = 3;
  var HINT = "bpop-stage-hint";

  function mover(ctx, node) {
    var work = ctx.work;
    var box = C.pictureBox(ctx.device.frame);
    var drag = null;

    function frame() {
      var f = ctx.pictures.frame(work.picture.path);
      return C.validFrame(f) ? f : null;
    }

    function what() {
      if (ctx.step() !== 2) {
        return "";
      }
      if (work.show === "picture") {
        return frame() ? "picture" : "";
      }
      return (work.show === "plugin" ? work.value.id : work.text.trim()) ? "text" : "";
    }

    function stands(kind) {
      return kind === "picture" ? { x: work.picture.x, y: work.picture.y } : { x: work.titleX, y: work.titleY };
    }

    function from(kind) {
      return kind === "picture" ? C.cropCenter(frame(), work.picture.zoom, work.picture.x, work.picture.y) : C.titlePlace(work);
    }

    function put(kind, at) {
      ctx.edit(kind === "picture" ? "picture" : "title", function (w) {
        if (kind === "picture") {
          w.picture.x = at.x;
          w.picture.y = at.y;
        } else {
          w.titleX = at.x;
          w.titleY = at.y;
        }
      });
    }

    function move(kind, start, dx, dy) {
      put(kind, kind === "picture" ? C.cropMove(frame(), work.picture.zoom, start, dx, dy) : C.titleMove(start, dx, dy));
    }

    function follow(e) {
      var dx = e.clientX - drag.x;
      var dy = e.clientY - drag.y;
      if (!drag.moves && Math.max(Math.abs(dx), Math.abs(dy)) < STILL) {
        return;
      }
      drag.moves = true;
      var kx = box.w / node.clientWidth;
      var ky = box.h / node.clientHeight;
      if (drag.kind === "picture") {
        move(drag.kind, drag.from, dx * kx, dy * ky);
      } else {
        move(drag.kind, drag.from, dx * kx * C.WIDE / box.pw, dy * ky * C.HIGH / box.ph);
      }
    }

    function stop() {
      if (drag) {
        document.removeEventListener("pointermove", follow, true);
        drag = null;
        node.classList.remove("dragging");
        C.dragSignal(false);
      }
    }

    node.addEventListener("pointerdown", function (e) {
      var kind = node.classList.contains("movable") ? what() : "";
      if (e.button !== 0 || drag || !kind) {
        return;
      }
      e.preventDefault();
      node.focus({ preventScroll: true });
      node.setPointerCapture(e.pointerId);
      drag = { kind: kind, x: e.clientX, y: e.clientY, from: from(kind), was: stands(kind), moves: false };
      node.classList.add("dragging");
      C.dragSignal(true);
      document.addEventListener("pointermove", follow, true);
      C.untilLetGo(stop);
    });

    node.addEventListener("keydown", function (e) {
      var by = ARROWS[e.key];
      var kind = what();
      if (e.key === "Escape" && drag) {
        e.preventDefault();
        var was = drag;
        stop();
        put(was.kind, was.was);
      } else if (by && kind && !drag && !e.ctrlKey && !e.altKey && !e.metaKey) {
        e.preventDefault();
        var step = e.shiftKey ? FAST : 1;
        move(kind, from(kind), by[0] * step, by[1] * step);
      }
    });

    return { what: what };
  }

  function create(ctx) {
    var F = ctx.fields;
    var el = ctx.api.el;
    var rimmed = ctx.device.frame && ctx.device.frame.margin > 0;
    var node = el("div", "bpop-stage");
    var picture = el("img");
    var rim = el("span", "brim");
    var hint = el("span", "bhint");
    var error = el("p", "note error");
    var moves = mover(ctx, node);
    var asked = null;
    picture.alt = "";
    picture.draggable = false;
    error.hidden = true;
    hint.id = HINT;
    rim.setAttribute("aria-hidden", "true");
    node.setAttribute("data-key", "pop:stage");
    [picture, rim, hint, error].forEach(function (n) {
      node.appendChild(n);
    });
    if (rimmed) {
      rim.style.inset = ctx.device.frame.margin / ctx.device.frame.side * 100 + "%";
    }

    function newest() {
      var before = asked ? ctx.pictures.get(asked, true) : null;
      if (asked && !before) {
        return null;
      }
      asked = ctx.button();
      return ctx.pictures.get(asked, true) || before;
    }

    function drawMoves() {
      var kind = error.hidden ? moves.what() : "";
      rim.hidden = !rimmed || kind !== "picture";
      hint.hidden = !kind;
      F.setText(hint, kind === "picture" ? ctx.words.picture.drag : ctx.words.looks.drag);
      hint.classList.toggle("above", kind === "text" && C.titlePlace(ctx.work).y > 0.5);
      node.classList.toggle("movable", !!kind);
      if (kind) {
        node.tabIndex = 0;
        node.setAttribute("role", "img");
        node.setAttribute("aria-labelledby", HINT);
      } else if (document.activeElement !== node) {
        ["tabindex", "role", "aria-labelledby"].forEach(function (name) {
          node.removeAttribute(name);
        });
      }
    }

    return {
      node: node,
      refresh: function () {
        var drawn = newest();
        if (drawn) {
          F.setText(error, drawn.error || "");
          error.hidden = !drawn.error;
          picture.hidden = !drawn.src;
          if (drawn.src && picture.getAttribute("src") !== drawn.src) {
            picture.src = drawn.src;
          }
        }
        drawMoves();
      }
    };
  }

  window.CommanderButtonStage = { create: create };
})();
