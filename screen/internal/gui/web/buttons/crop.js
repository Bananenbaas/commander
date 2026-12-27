/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var WIDE = 142;
  var HIGH = 148;
  var BAND = { x: 0.5, y: 130 / 148 };
  var UNDER_THE_ICON = { x: 0.5, y: 124 / 148 };
  var MIDDLE = { x: 0.5, y: 0.5 };
  var ZOOM_STEPS = 1000;

  function hasPlace(at) {
    return typeof at.titleX === "number" && typeof at.titleY === "number";
  }

  function titlePlace(at) {
    var own = at.show === "picture" ? UNDER_THE_ICON : at.frame !== false ? BAND : at.symbol ? UNDER_THE_ICON : MIDDLE;
    return hasPlace(at) ? { x: at.titleX, y: at.titleY } : { x: own.x, y: own.y };
  }

  function ownPlace(work, device) {
    return work.show === "picture" || work.symbol ? null : device.newTitle;
  }

  function isAt(work, at) {
    return !!at && work.titleX === at.x && work.titleY === at.y;
  }

  function isMoved(work, device) {
    return hasPlace(work) && !isAt(work, ownPlace(work, device));
  }

  function fillsKey(work, device) {
    return !!device.frame && (!isMoved(work, device) || work.titleOnKey || !work.asText && isAt(work, device.newTitle));
  }

  function fraction(v) {
    v = Math.min(1, Math.max(0, Number(v) || 0));
    return Math.round(v * 1000) / 1000;
  }

  function pictureBox(frame) {
    if (!frame) {
      return { w: WIDE, h: HIGH, x: 0, y: 0, pw: WIDE, ph: HIGH };
    }
    var inner = frame.side - 2 * frame.margin;
    return { w: frame.side, h: frame.side, x: frame.margin, y: frame.margin, pw: inner, ph: inner };
  }

  function validFrame(f) {
    return !!f && f.w > 0 && f.h > 0 && f.spaceW > 0 && f.spaceH > 0 && f.fill >= 1 && f.max >= 1;
  }

  function cropZoom(f, zoom) {
    var z = typeof zoom === "number" && zoom > 1 ? zoom : 1;
    return validFrame(f) ? Math.min(z, f.max) : z;
  }

  function cropSize(f, zoom) {
    var s = Math.min(f.spaceW / f.w, f.spaceH / f.h) * cropZoom(f, zoom);
    return { w: f.w * s, h: f.h * s };
  }

  function clampCenter(at, size, space) {
    if (size <= space || size <= 0) {
      return 0.5;
    }
    var half = space / 2 / size;
    return Math.max(half, Math.min(1 - half, at));
  }

  function cropCenter(f, zoom, x, y) {
    var size = cropSize(f, zoom);
    return {
      x: clampCenter(typeof x === "number" ? x : 0.5, size.w, f.spaceW),
      y: clampCenter(typeof y === "number" ? y : 0.5, size.h, f.spaceH)
    };
  }

  function cropMove(f, zoom, from, dx, dy) {
    var size = cropSize(f, zoom);
    return {
      x: fraction(clampCenter(from.x - dx / size.w, size.w, f.spaceW)),
      y: fraction(clampCenter(from.y - dy / size.h, size.h, f.spaceH))
    };
  }

  function canCrop(f, zoom) {
    if (!validFrame(f)) {
      return false;
    }
    var center = { x: 0.5, y: 0.5 };
    var edge = cropMove(f, zoom, center, f.spaceW, f.spaceH);
    return edge.x !== center.x || edge.y !== center.y;
  }

  function titleMove(from, dx, dy, box) {
    return { x: fraction(from.x + dx / box.pw), y: fraction(from.y + dy / box.ph) };
  }

  function zoomOfStep(f, step) {
    var z = Math.pow(f.max, Math.min(ZOOM_STEPS, Math.max(0, step)) / ZOOM_STEPS);
    return Math.max(1, Math.round(z * 1000) / 1000);
  }

  function stepOfZoom(f, zoom) {
    return f.max > 1 ? Math.round(Math.log(cropZoom(f, zoom)) / Math.log(f.max) * ZOOM_STEPS) : 0;
  }

  function fillZoom(f) {
    return Math.min(f.max, Math.ceil(f.fill * 1000) / 1000);
  }

  function zoomText(f, step) {
    return Math.round((f ? zoomOfStep(f, step) : 1) * 100) + "%";
  }

  function dragSignal(on) {
    document.dispatchEvent(new CustomEvent(on ? "previewdragstart" : "previewdragend"));
  }

  function untilLetGo(done) {
    function up() {
      ["pointerup", "pointercancel"].forEach(function (name) {
        document.removeEventListener(name, up, true);
      });
      done();
    }
    ["pointerup", "pointercancel"].forEach(function (name) {
      document.addEventListener(name, up, true);
    });
  }

  function holdRedraws(node) {
    node.addEventListener("pointerdown", function () {
      dragSignal(true);
      untilLetGo(function () {
        dragSignal(false);
      });
    });
  }

  window.CommanderCrop = {
    ZOOM_STEPS: ZOOM_STEPS,
    titlePlace: titlePlace, titleMove: titleMove, ownPlace: ownPlace, isMoved: isMoved, fillsKey: fillsKey, fraction: fraction, pictureBox: pictureBox,
    validFrame: validFrame, cropZoom: cropZoom, cropCenter: cropCenter, cropMove: cropMove, canCrop: canCrop,
    zoomOfStep: zoomOfStep, stepOfZoom: stepOfZoom, fillZoom: fillZoom, zoomText: zoomText,
    dragSignal: dragSignal, untilLetGo: untilLetGo, holdRedraws: holdRedraws
  };
})();
