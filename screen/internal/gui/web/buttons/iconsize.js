/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LEAST = 30;
  var ROOM = {
    "frame and text": { own: 60, most: 70 },
    "frame": { own: 70, most: 80 },
    "text": { own: 70, most: 75 },
    "nothing else": { own: 90, most: 100 }
  };

  function roomOf(work) {
    var beside = [work.frame ? "frame" : "", window.CommanderButtonWork.hasWords(work) ? "text" : ""].filter(Boolean).join(" and ");
    return ROOM[beside || "nothing else"];
  }

  function isAsBefore(work) {
    return work.frame && work.asText && work.titleColor === window.CommanderButtonDraft.white();
  }

  function create(ctx) {
    var F = ctx.fields;
    var words = ctx.words.looks;
    var work = ctx.work;
    var slide = F.slider({ key: "pop:icon-size", min: LEAST, max: 100, step: 1, onInput: put, say: function (size) {
      return size + "%";
    } });
    var input = slide.node.querySelector("input");
    var reset = F.small({ key: "pop:icon-size:reset", text: words.ownSize, onClick: function () {
      put(null);
      input.focus();
    } });
    var row = F.row(words.iconSize, slide.node);
    slide.node.appendChild(reset);
    window.CommanderCrop.holdRedraws(input);

    function put(size) {
      ctx.edit("symbolSize", function (w) {
        w.symbolSize = size;
      });
    }

    return {
      node: row.node,
      refresh: function () {
        var room = roomOf(work);
        var isOwn = work.symbolSize === null;
        var size = !isOwn ? Math.min(work.symbolSize, room.most) : isAsBefore(work) ? ROOM["frame and text"].own : room.own;
        input.max = String(room.most);
        slide.set(size, Math.min(LEAST, size));
        reset.hidden = isOwn;
        row.say(ctx.errors("symbolSize"));
      }
    };
  }

  window.CommanderIconSize = { create: create };
})();
