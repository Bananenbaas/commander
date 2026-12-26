/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var kindOf = window.CommanderButtonWork.kindOf;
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
    var input = F.text({ key: "pop:text", onInput: type, lines: /\n/.test(work.text) || work.by.text === "step" });
    var typed = F.row(words.textOnButton, input);
    var off = ctx.api.el("p", "note", words.textOff);
    var picked = "";
    var hosted = null;
    var ended = false;
    kinds.node.classList.add("bkinds");
    kinds.node.setAttribute("role", "group");
    kinds.node.setAttribute("aria-label", words.heading);
    kinds.put(Object.keys(KINDS).filter(isOffered).map(function (kind) {
      return F.tile({ key: "pop:kind:" + kind, id: kind, name: words[kind], sign: KINDS[kind].sign, words: true, onPick: pick });
    }));
    typed.node.insertBefore(off, typed.node.lastElementChild);
    node.appendChild(kinds.node);
    node.appendChild(typed.node);

    function isOffered(kind) {
      var now = work.kept.picture ? "picture" : work.kept.plugin || work.only ? "plugin" : "text";
      return kind === "text" || kind === now || !!P[KINDS[kind].part] && (kind !== "plugin" || ctx.device.can.value || window.CommanderOffers.sets(ctx.plugins(), "actions").length > 0);
    }

    function shown() {
      return picked || kindOf(work);
    }

    function type(text) {
      ctx.edit(["title", "picture"], function (w) {
        w.show = w.wants = "text";
        w.text = text;
        w.by.text = "user";
        w.isSmaller = false;
      });
    }

    function pick(kind) {
      var has = kind === "text" || (kind === "plugin" ? work.value.id || work.only : work.picture.path);
      picked = has ? "" : kind;
      ctx.edit([KINDS[kind].field, "picture"], function (w) {
        w.wants = kind;
        w.show = !has ? w.show : kind === "plugin" && w.only ? "text" : kind;
        if (has && w.only) {
          w.only.isOn = kind === "plugin";
        }
        if (kind === "text" && !w.only && w.value.name && (w.by.text === "value" || !w.text.trim())) {
          w.by.text = "value";
        }
      });
      if (!hosted || !hosted.part.begin || has) {
        focus();
        return;
      }
      var chosen = hosted.part.begin();
      if (chosen) {
        chosen.then(function () {
          goBack(kind);
        });
      }
    }

    function goBack(kind) {
      if (ended || picked !== kind) {
        return;
      }
      var held = node.contains(document.activeElement);
      picked = "";
      refresh();
      if (held) {
        kinds.node.querySelector("[data-choice=" + JSON.stringify(kind) + "]").focus();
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
      if (picked && picked === kindOf(work)) {
        picked = "";
      }
      var kind = shown();
      kinds.set(kind);
      typed.node.hidden = kind !== "text";
      if (kind === "text") {
        F.setValue(input, work.text);
        sayText();
      }
      host(kind);
    }

    function sayText() {
      off.hidden = work.asText;
      typed.say(ctx.errors("title") || (work.show !== "plugin" && work.show !== "picture" && ctx.isCut() ? words.tooLong : ""));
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
      drawn: function () {
        if (shown() === "text") {
          sayText();
        }
      },
      isOpen: function () {
        return picked === "plugin";
      },
      back: function () {
        return !!hosted && !!hosted.part.back && hosted.part.back();
      },
      end: function () {
        ended = true;
        if (hosted) {
          hosted.part.end();
        }
      }
    };
  }

  P.shows = { create: create };
})();