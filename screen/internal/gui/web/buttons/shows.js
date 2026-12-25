/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var KINDS = {
    text: { part: "", field: "title", sign: "text" },
    plugin: { part: "value", field: "plugin", sign: "plugin" },
    picture: { part: "picture", field: "picture", sign: "picture" }
  };

  function create(ctx) {
    var F = ctx.fields;
    var words = ctx.words.shows;
    var work = ctx.work;
    var node = ctx.api.el("div", "bshow");
    var kinds = F.tiles({ arrows: "move" });
    var input = F.text({ key: "pop:text", onInput: type });
    var typed = F.row(words.textOnButton, input);
    var picked = "";
    var hosted = null;
    kinds.node.classList.add("bkinds");
    kinds.node.setAttribute("role", "group");
    kinds.node.setAttribute("aria-label", words.heading);
    kinds.put(Object.keys(KINDS).filter(isOffered).map(function (kind) {
      return F.tile({ key: "pop:kind:" + kind, id: kind, name: words[kind], sign: KINDS[kind].sign, words: true, onPick: pick });
    }));
    node.appendChild(kinds.node);
    node.appendChild(typed.node);

    function isOffered(kind) {
      var now = work.kept.picture ? "picture" : work.kept.plugin ? "plugin" : "text";
      return kind === "text" || kind === now || !!P[KINDS[kind].part] && (kind !== "plugin" || ctx.device.can.value);
    }

    function shown() {
      return picked || work.show || "text";
    }

    function type(text) {
      ctx.edit("title", function (w) {
        w.show = "text";
        w.text = text;
        w.by.text = "user";
      });
    }

    function pick(kind) {
      var has = kind === "text" || (kind === "plugin" ? work.value.id : work.picture.path);
      picked = has ? "" : kind;
      if (has) {
        ctx.edit(KINDS[kind].field, function (w) {
          w.show = kind;
        });
      } else {
        refresh();
      }
      if (hosted && hosted.part.begin && !has) {
        hosted.part.begin();
      } else {
        focus();
      }
    }

    function host(kind) {
      if (hosted && hosted.kind !== kind) {
        hosted.part.end();
        hosted.part.node.remove();
        hosted = null;
      }
      var make = P[KINDS[kind].part];
      if (!hosted && make) {
        hosted = { kind: kind, part: make.create(ctx) };
        node.appendChild(hosted.part.node);
      }
      if (hosted) {
        hosted.part.refresh();
      }
    }

    function refresh() {
      if (picked && picked === work.show) {
        picked = "";
      }
      var kind = shown();
      kinds.set(kind);
      typed.node.hidden = kind !== "text";
      if (kind === "text") {
        F.setValue(input, work.text);
        typed.say(ctx.errors("title"));
      }
      host(kind);
    }

    function focus() {
      if (shown() === "text") {
        input.focus();
        input.select();
      } else if (hosted) {
        hosted.part.focus();
      }
      if (!node.contains(document.activeElement)) {
        kinds.node.querySelector("[tabindex='0']").focus();
      }
    }

    return {
      node: node, refresh: refresh, focus: focus,
      end: function () {
        if (hosted) {
          hosted.part.end();
        }
      }
    };
  }

  P.shows = { create: create };
})();