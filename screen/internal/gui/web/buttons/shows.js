/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var Work = window.CommanderButtonWork;
  var kindOf = Work.kindOf;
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
    var toldLine = "";
    var photo = null;
    var crop = null;
    var over = F.choice({
      key: "pop:over", arrows: "move", onPick: putOver,
      options: ["nothing", "text"].concat(ctx.device.can.value ? ["plugin"] : []).map(function (id) {
        return { id: id, name: words[id] };
      })
    });
    var row = F.row(ctx.words.picture.on, over.node);
    row.node.hidden = true;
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
    node.appendChild(row.node);
    node.appendChild(typed.node);

    function putOver(id) {
      if (id === "plugin" && !work.value.id) {
        chooseValue();
        return;
      }
      ctx.edit(["picture", "title", "plugin"], function (w) {
        Work.putOver(w, id === "nothing" ? "" : id);
      });
      if (id !== "nothing") {
        focus();
      }
    }

    function chooseValue() {
      window.CommanderButtonValue.openList(ctx, { what: "all", valuesOnly: true, chosen: function () {
        return null;
      }, onPick: function (line) {
        window.CommanderButtonFill.choose(ctx, line, null, true);
        ctx.up();
        focus();
      } }, "pop:over:plugin");
    }

    function onPicture() {
      return shown() === "picture" && !!work.picture.path;
    }

    function content() {
      return onPicture() ? work.over : shown();
    }

    function isOffered(kind) {
      var now = work.kept.picture ? "picture" : work.kept.plugin || work.only ? "plugin" : "text";
      return kind === "text" || kind === now || !!P[KINDS[kind].part] && (kind !== "plugin" || ctx.device.can.value || window.CommanderOffers.sets(ctx.plugins(), "actions").length > 0);
    }

    function shown() {
      return picked || kindOf(work);
    }

    function type(text) {
      ctx.edit(["title", "picture"], function (w) {
        if (w.show !== "picture" || picked === "text") {
          w.show = w.wants = "text";
        }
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
        if (kind === "picture" && w.over) {
          w.asText = true;
        }
        if (has && w.only) {
          w.only.isOn = kind === "plugin";
        }
        if (kind === "text" && !w.only && w.value.name && (w.by.text === "value" || !w.text.trim())) {
          w.by.text = "value";
        }
      });
      var part = kind === "picture" ? photo : hosted && hosted.part;
      if (!part || !part.begin || has) {
        focus();
        return;
      }
      var chosen = part.begin();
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
      var overlay = kind === "picture";
      var make = overlay ? work.over === "plugin" && P.value : P[KINDS[kind].part];
      if (hosted && (hosted.kind !== kind || !make)) {
        hosted.part.end();
        hosted.part.node.remove();
        hosted = null;
      }
      if (!hosted && make) {
        hosted = { kind: kind, part: make.create(ctx, overlay) };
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
      if (photo && kind !== "picture") {
        crop.end();
        crop.node.remove();
        photo.end();
        photo.node.remove();
        photo = null;
      }
      if (!photo && kind === "picture") {
        photo = P.picture.create(ctx);
        node.insertBefore(photo.node, row.node);
        crop = P.crop.create(ctx);
        node.insertBefore(crop.node, row.node);
      }
      if (photo) {
        photo.refresh();
        crop.refresh();
      }
      row.node.hidden = !onPicture();
      over.set(work.over || "nothing");
      typed.node.hidden = content() !== "text";
      if (!typed.node.hidden) {
        F.setValue(input, work.text);
        sayText();
      }
      host(kind);
    }

    function sayText() {
      var line = ctx.errors("title") || (!Work.usesValue(work) && ctx.isCut() ? words.tooLong : "");
      off.hidden = work.asText;
      typed.say(line);
      if (line && line !== toldLine && document.activeElement === input) {
        typed.node.scrollIntoView({ block: "nearest" });
      }
      toldLine = line;
    }

    function focus() {
      if (content() === "text") {
        input.focus();
        input.select();
      } else if (hosted) {
        hosted.part.focus();
      } else if (photo) {
        photo.focus();
      }
      if (!node.contains(document.activeElement)) {
        kinds.node.querySelector("[tabindex='0']").focus();
      }
    }

    return {
      node: node, refresh: refresh, focus: focus,
      drawn: function () {
        if (content() === "text") {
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
        if (photo) {
          crop.end();
          photo.end();
        }
        if (hosted) {
          hosted.part.end();
        }
      }
    };
  }

  P.shows = { create: create };
})();