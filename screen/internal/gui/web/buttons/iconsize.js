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
  var KEY_ROOM = {
    "frame and text": { own: 50, most: 54 },
    "frame and name and value": { own: 34, most: 36 },
    "frame": { own: 70, most: 73 },
    "text": { own: 48, most: 55 },
    "name and value": { own: 35, most: 38 },
    "nothing else": { own: 90, most: 100 }
  };

  function roomOf(work, onKey) {
    var Work = window.CommanderButtonWork;
    var words = !Work.hasWords(work) ? "" : onKey && Work.hasName(work) ? "name and value" : "text";
    return (onKey ? KEY_ROOM : ROOM)[[work.frame ? "frame" : "", words].filter(Boolean).join(" and ") || "nothing else"];
  }

  function isAsBefore(work, onKey) {
    return !onKey && work.frame && work.asText && work.titleColor === window.CommanderButtonDraft.white();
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
        var onKey = window.CommanderCrop.fillsKey(work, ctx.device);
        var room = roomOf(work, onKey);
        var isOwn = work.symbolSize === null;
        var size = !isOwn ? Math.min(work.symbolSize, room.most) : isAsBefore(work, onKey) ? ROOM["frame and text"].own : room.own;
        input.max = String(room.most);
        slide.set(size, Math.min(LEAST, size));
        reset.hidden = isOwn;
        row.say(ctx.errors("symbolSize"));
      }
    };
  }

  window.CommanderIconSize = { create: create };
})();
