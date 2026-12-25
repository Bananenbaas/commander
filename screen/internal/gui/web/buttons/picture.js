/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var C = window.CommanderCrop;

  function chooser(ctx) {
    var F = ctx.fields;
    var words = ctx.words.shows;
    var content = ctx.api.el("div", "bpick");
    var name = ctx.api.el("p", "note");
    var button = F.small({ key: "pop:picture", text: words.choosePicture, onClick: choose });
    var row = F.row(words.picture, content);
    var choosing = null;
    content.appendChild(button);
    content.appendChild(name);

    function take(path) {
      ctx.edit("picture", function (w) {
        if (path !== w.picture.path) {
          w.picture = { path: path, zoom: null, x: null, y: null };
        }
        if (w.wants === "picture") {
          w.show = "picture";
        }
      });
    }

    function pick() {
      var isFree = ctx.turns.now("picture");
      return ctx.api.call("__pickPicture").then(function (res) {
        if (!res || !res.path || !isFree()) {
          return "";
        }
        var isLast = ctx.turns.next("picture");
        return ctx.api.call("importPicture", { path: res.path, kind: "picture" }).then(function (made) {
          if (isLast()) {
            take(made.path);
          }
          return "";
        }, function (err) {
          return isLast() ? ctx.api.plainError(words.noFile, err) : "";
        });
      }, function (err) {
        return ctx.api.plainError(words.noDialog, err);
      });
    }

    function choose() {
      if (choosing) {
        return choosing;
      }
      choosing = pick().then(function (text) {
        choosing = null;
        refresh();
        return text;
      });
      ctx.edit("picture", function (w) {
        w.wants = "picture";
      });
      ctx.wait("picture", choosing);
      return choosing;
    }

    function refresh() {
      var path = ctx.work.picture.path;
      var file = path.split(/[\\/]/).pop();
      F.setText(button.lastElementChild, choosing ? words.choosing : words.choosePicture);
      button.setAttribute("aria-disabled", choosing ? "true" : "false");
      button.setAttribute("aria-busy", choosing ? "true" : "false");
      F.setText(name, file);
      row.say(ctx.errors("picture"));
    }

    return {
      node: row.node, refresh: refresh,
      focus: function () {
        button.focus();
      },
      begin: function () {
        button.focus();
        return choose();
      },
      end: function () {}
    };
  }

  function cropper(ctx) {
    var F = ctx.fields;
    var words = ctx.words.picture;
    var work = ctx.work;
    var node = ctx.api.el("div", "bcropped");
    var content = ctx.api.el("div", "bzoom");
    var acts = ctx.api.el("div", "bzoom-acts");
    var slider = F.slider({ key: "pop:zoom", min: 0, max: C.ZOOM_STEPS, step: 1, say: percent, onInput: slide });
    var input = slider.node.querySelector("input");
    var fit = F.small({ key: "pop:fit", text: words.fit, onClick: function () {
      zoom(1);
    } });
    var fill = F.small({ key: "pop:fill", text: words.fill, onClick: function () {
      zoom(C.fillZoom(frame()));
    } });
    var reset = F.small({ key: "pop:reset", text: words.reset, onClick: toStart });
    var back = F.small({ key: "pop:moveback", text: ctx.words.looks.moveBack, onClick: moveBack });
    var off = ctx.pictures.onDrawn(refresh);
    [fit, fill, reset].forEach(function (b) {
      acts.appendChild(b);
    });
    content.appendChild(slider.node);
    content.appendChild(acts);
    var row = F.row(words.zoom, content);
    node.appendChild(row.node);
    node.appendChild(back);
    C.holdRedraws(input);

    function frame() {
      var f = ctx.pictures.frame(work.picture.path);
      return C.validFrame(f) ? f : null;
    }

    function percent(step) {
      var f = frame();
      return Math.round((f ? C.zoomOfStep(f, step) : 1) * 100) + "%";
    }

    function zoom(z) {
      ctx.edit("picture", function (w) {
        w.picture.zoom = z > 1 ? z : null;
      });
    }

    function slide(step) {
      zoom(C.zoomOfStep(frame(), step));
    }

    function toStart() {
      ctx.edit("picture", function (w) {
        w.picture.zoom = w.picture.x = w.picture.y = null;
      });
      input.focus();
    }

    function moveBack() {
      var at = C.ownPlace(work, ctx.device);
      ctx.edit("title", function (w) {
        w.titleX = at ? at.x : null;
        w.titleY = at ? at.y : null;
        w.lowered = !at && !!ctx.device.newTitle;
      });
      node.closest("dialog").querySelector("[data-key='pop:stage']").focus();
    }

    function refresh() {
      var isPicture = work.show === "picture";
      var f = frame();
      var hid = back.hidden;
      row.node.hidden = !isPicture;
      back.hidden = isPicture || !C.isMoved(work, ctx.device);
      [input, fit, fill].forEach(function (n) {
        n.disabled = !f;
      });
      reset.hidden = work.picture.zoom === null && work.picture.x === null && work.picture.y === null;
      slider.set(f ? C.stepOfZoom(f, work.picture.zoom) : 0);
      if (hid && !back.hidden) {
        back.scrollIntoView({ block: "nearest" });
      }
    }
    back.hidden = false;

    return {
      node: node, refresh: refresh, end: off,
      focus: function () {
        if (work.show === "picture") {
          input.focus();
        }
      }
    };
  }

  P.picture = { create: chooser };
  P.crop = { create: cropper };
})();
