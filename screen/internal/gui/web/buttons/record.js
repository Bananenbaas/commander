/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var K = window.CommanderKeys;

  function create(ctx, o) {
    var F = ctx.fields;
    var W = ctx.words.recording;
    var el = ctx.api.el;
    var chord = o.mode === "chord";
    var node = el("div", "brecord");
    var caps = el("div", "bcaps");
    var skipped = el("p", "note");
    var picked = [];
    var held = [];
    var isLeft = false;
    var recorder = K.recorder({
      oneChord: chord, within: node, onChange: draw, ignore: isLeftAlone,
      onDone: function (steps) {
        o.onSteps(steps);
        draw();
      },
      onStop: function () {
        var names = recorder.skipped();
        o.onStop(names.length ? W.skipped(names) : "", isLeft);
      }
    });
    var list = F.list({ key: "pop:record:list", onPick: function (name) {
      list.node.value = "";
      if (recorder.pick(name)) {
        picked.push(name);
        draw();
        done.focus();
      }
    } });
    var done = F.small({ key: "pop:record:done", text: W.done, onClick: function () {
      recorder.stop(true);
    } });
    var end = chord ? endButton("cancel", ctx.words.popup.cancel, false) : endButton("stop", W.stop, true);
    var said = el("p", "brecord-text", chord ? W.chord : W.steps);

    node.tabIndex = -1;
    node.setAttribute("data-key", "pop:record");
    node.setAttribute("role", "group");
    node.setAttribute("aria-label", W.start);
    said.setAttribute("aria-live", "polite");
    [said, caps, skipped].concat(chord ? [picker()] : [el("p", "note", W.windows)], [actions()]).forEach(function (n) {
      node.appendChild(n);
    });
    node.addEventListener("focusout", function (e) {
      if (!node.contains(e.relatedTarget)) {
        isLeft = true;
        recorder.stop(true);
      }
    });
    node.addEventListener("focusin", function (e) {
      if (chord) {
        recorder.rest(e.target !== node);
      }
    });
    node.addEventListener("keydown", onKey);

    function endButton(key, text, keep) {
      var b = F.small({ key: "pop:record:" + key, text: text, onClick: function () {
        recorder.stop(keep);
      } });
      b.appendChild(el("kbd", "", K.capLabel("Escape")));
      return b;
    }

    function picker() {
      list.set([{ id: "", name: "" }].concat(K.KEY_LIST.map(function (name) {
        return { id: name, name: K.keyWords(name) };
      })), "");
      return F.row(W.pick, list.node).node;
    }

    function actions() {
      var row = el("div", "binline");
      (chord ? [done, end] : [end]).forEach(function (b) {
        row.appendChild(b);
      });
      return row;
    }

    function isAlone(e) {
      return !held.length && !e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey;
    }

    function isLeftAlone(e) {
      if (e.target !== node && node.contains(e.target)) {
        return true;
      }
      if (e.type === "keyup") {
        held = held.filter(function (code) {
          return code !== e.code;
        });
      } else if (isAlone(e) && (e.code === "Escape" || e.code === "Tab" && chord)) {
        return true;
      } else if (!/^(Control|Shift|Alt|Meta)/.test(e.code) && held.indexOf(e.code) < 0) {
        held.push(e.code);
      }
      return false;
    }

    function onKey(e) {
      if (e.code === "Escape") {
        e.preventDefault();
        recorder.stop(!chord);
      } else if (e.target === node && e.code === "Tab") {
        e.preventDefault();
        list.node.focus();
      } else if (e.target === list.node && !/^(Tab|Shift|Control|Alt|Meta)/.test(e.code)) {
        e.preventDefault();
        list.node.showPicker();
      }
    }

    function draw() {
      var names = recorder.chord();
      var missed = recorder.skipped();
      K.caps(names, caps);
      caps.hidden = !names.length;
      F.setText(skipped, missed.length ? W.skipped(missed) : "");
      skipped.hidden = !missed.length;
      done.hidden = !picked.length;
      if (node.contains(document.activeElement)) {
        node.scrollIntoView({ block: "nearest" });
      }
    }

    recorder.start();
    draw();

    return {
      node: node, refresh: draw,
      focus: function () {
        node.focus();
        draw();
      },
      end: function () {
        recorder.stop(false);
      }
    };
  }

  window.CommanderButtonParts.record = { create: create };
})();
