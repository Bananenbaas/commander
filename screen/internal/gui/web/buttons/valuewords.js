/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var F = window.CommanderFields;
  var Work = window.CommanderButtonWork;

  function createWords(ctx) {
    var words = W.looks;
    var work = ctx.work;
    var value = work.value;
    var el = ctx.api.el;
    var name = F.text({ key: "pop:name", onInput: put("name") });
    var after = F.text({ key: "pop:after", onInput: put("after") });
    var whole = F.text({ key: "pop:whole", onInput: put("whole"), lines: /\n/.test(value.whole || "") });
    var hint = el("p", "note");
    var pair = el("div", "bwords-pair");
    var one = F.row(words.whole, whole).node;
    var said = F.text({ key: "pop:only-text", lines: /\n/.test(work.text) || work.by.text === "step", onInput: function (text) {
      ctx.edit("title", function (w) {
        w.text = text;
        w.by.text = "user";
        w.isSmaller = false;
      });
    } });
    var only = F.row(W.shows.textOnButton, said);
    var full = el("p", "note error");
    var flip = F.flip({ key: "pop:as-text", text: words.asText, onFlip: function () {
      ctx.edit("plugin", function (w) {
        w.asText = !w.asText;
      });
    } });
    var node = el("div", "bwords");
    var tried = "";
    var now = window.CommanderButtonValue.live(ctx, node, function () {});
    pair.append(F.row(words.name, name).node, F.row(words.after, after).node);
    node.append(only.node, flip.node, pair, one, full);
    hint.textContent = words.wholeHelp;
    hint.id = whole.id + "-hint";
    whole.setAttribute("aria-describedby", hint.id);
    one.insertBefore(hint, one.lastElementChild);
    full.setAttribute("role", "status");
    [["name", name], ["after", after], ["whole", whole]].forEach(function (one) {
      var input = one[1];
      input.addEventListener("beforeinput", function (e) {
        var more = (e.data || "").length - (input.selectionEnd - input.selectionStart);
        if (more > 0 && input.value.length + more > input.maxLength) {
          tried = one[0];
          sayFull();
        }
      });
    });

    function sayFull() {
      F.setText(full, !work.asText || !tried && !(work.show === "plugin" && ctx.isCut()) ? "" : value.whole !== null ? W.shows.tooLong : words.tooLong);
    }

    function put(part) {
      return function (text) {
        ctx.edit("plugin", function (w) {
          w.value[part] = text;
          w.by.name = "user";
        });
      };
    }

    function write(input, part) {
      F.setValue(input, value[part]);
      input.maxLength = Math.max(value[part].length, Work.roomFor(value, part));
    }

    return {
      node: node, drawn: sayFull,
      refresh: function () {
        var isWhole = value.whole !== null;
        only.node.hidden = work.show === "plugin" || Work.kindOf(work) !== "plugin";
        node.hidden = Work.kindOf(work) !== "plugin";
        [flip.node, pair, one].forEach(function (n) {
          n.hidden = !only.node.hidden;
        });
        F.setValue(said, work.text);
        only.say(ctx.errors("title"));
        if (node.hidden || !only.node.hidden) {
          return;
        }
        flip.set(work.asText);
        pair.hidden = isWhole || !work.asText;
        one.hidden = !isWhole || !work.asText;
        if (isWhole) {
          write(whole, "whole");
        } else {
          write(name, "name");
          write(after, "after");
        }
        if (tried && value[tried].length < Work.roomFor(value, tried)) {
          tried = "";
        }
        sayFull();
        now.ask();
      },
      focus: function () {
        (!only.node.hidden ? said : !work.asText ? flip.node : value.whole !== null ? whole : name).focus();
      },
      end: now.end
    };
  }

  window.CommanderButtonParts.words = { create: createWords };
})();
