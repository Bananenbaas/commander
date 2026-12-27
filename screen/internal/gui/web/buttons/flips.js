/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var F = window.CommanderFields;
  var C = window.CommanderCrop;
  var Work = window.CommanderButtonWork;

  function create(ctx) {
    var words = ctx.words.looks;
    var work = ctx.work;
    var node = ctx.api.el("div", "bflips");
    var texts = F.flip({ key: "pop:as-text", text: words.asText, onFlip: turn("asText", ["title", "plugin"]) });
    var frame = F.flip({ key: "pop:frame", text: words.frame, onFlip: turn("frame", "symbolSize") });
    var back = F.small({ key: "pop:moveback", text: words.moveBack, onClick: moveBack });
    var now = window.CommanderButtonValue.live(ctx, node, function () {});
    [texts.node, frame.node, back].forEach(function (n) {
      node.appendChild(n);
    });

    function turn(what, fields) {
      return function () {
        ctx.edit(fields, function (w) {
          w[what] = !w[what];
        });
      };
    }

    function moveBack() {
      var at = C.ownPlace(work, ctx.device);
      ctx.edit("title", function (w) {
        w.titleX = at ? at.x : null;
        w.titleY = at ? at.y : null;
        w.titleOnKey = false;
        w.lowered = !at && !!ctx.device.newTitle;
      });
      node.closest("dialog").querySelector("[data-key='pop:stage']").focus();
    }

    return {
      node: node,
      refresh: function () {
        var picture = work.show === "picture";
        texts.node.hidden = frame.node.hidden = picture;
        texts.set(work.asText);
        frame.set(work.frame);
        back.hidden = !Work.hasWords(work) || !C.isMoved(work, ctx.device);
        node.hidden = picture && back.hidden;
        now.ask();
      },
      focus: function () {},
      end: now.end
    };
  }

  window.CommanderButtonParts.flips = { create: create };
})();
