/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var MARK = "{value}";

  function wholeText(text) {
    return { name: "", gap: "\n", space: " ", after: "", whole: text };
  }

  function splitText(text) {
    var parts = (text || MARK).split(MARK);
    if (parts.length !== 2) {
      return wholeText(text);
    }
    var name = parts[0].trimEnd();
    var after = parts[1].trimStart();
    if (/[\r\n]/.test(name + after)) {
      return wholeText(text);
    }
    return {
      name: name, gap: name ? parts[0].slice(name.length) : "\n",
      space: after ? parts[1].slice(0, parts[1].length - after.length) : " ", after: after, whole: null
    };
  }

  function joinText(value) {
    if (value.whole !== null) {
      return value.whole;
    }
    return (value.name ? value.name + value.gap : "") + MARK + (value.after ? value.space + value.after : "");
  }

  function textOf(value, kept) {
    var text = joinText(value);
    return text === joinText(splitText(kept.pluginText)) && kept.plugin ? kept.pluginText : text;
  }

  function overOf(button) {
    return !button.picture || !button.pictureText ? "" : button.plugin ? "plugin" : "text";
  }

  function showOf(button) {
    return button.picture ? "picture" : button.plugin ? "plugin" : "text";
  }

  function by(what) {
    return what ? "user" : "";
  }

  function begin(button, place, device) {
    var kept = Object.assign(D.copy(button || D.newButton(device, place.page, place.position)), { page: place.page, position: place.position });
    var steps = D.copy(kept.steps).concat(kept.state ? [{ state: kept.state }] : []);
    var value = Object.assign({ plugin: kept.plugin, id: kept.pluginValue }, splitText(kept.pluginText));
    return {
      show: button ? showOf(kept) : "",
      text: kept.title, titleX: kept.titleX, titleY: kept.titleY, titleSize: kept.titleSize, font: kept.font, color: kept.color, symbol: kept.symbol,
      value: value,
      picture: { path: kept.picture, zoom: kept.pictureZoom, x: kept.pictureX, y: kept.pictureY }, over: overOf(kept),
      steps: steps,
      when: kept.hold ? "while" : kept.confirmMs > 0 ? "after" : "press", confirmMs: kept.confirmMs,
      held: kept.confirmMs, paused: "", wants: "",
      by: { text: by(kept.title), name: by(value.name || value.whole), symbol: by(kept.symbol), steps: by(steps.length) },
      kept: kept
    };
  }

  function actions(work) {
    return work.steps.filter(function (step) {
      return typeof step.state !== "string";
    });
  }

  function light(work) {
    return work.steps.filter(function (step) {
      return typeof step.state === "string";
    })[0];
  }

  function finish(work) {
    var kept = work.kept;
    var show = work.show || "text";
    var asBefore = show === showOf(kept) && work.over === overOf(kept);
    var picture = show === "picture";
    var text = picture ? work.over === "text" : show === "text";
    var value = picture ? work.over === "plugin" : show === "plugin";
    var state = light(work);
    var out = Object.assign(D.copy(kept), {
      title: text ? work.text : asBefore ? kept.title : "",
      titleX: work.titleX, titleY: work.titleY, titleSize: work.titleSize, font: work.font, color: work.color,
      symbol: !picture ? work.symbol : asBefore ? kept.symbol : "",
      picture: picture ? work.picture.path : "",
      pictureZoom: picture ? work.picture.zoom : null, pictureX: picture ? work.picture.x : null, pictureY: picture ? work.picture.y : null,
      plugin: value ? work.value.plugin : asBefore ? kept.plugin : "",
      pluginValue: value ? work.value.id : asBefore ? kept.pluginValue : "",
      pluginText: value ? textOf(work.value, kept) : asBefore ? kept.pluginText : "",
      steps: D.copy(actions(work)), state: state ? state.state : "",
      hold: work.when === "while", confirmMs: work.when === "after" ? work.confirmMs : 0
    });
    delete out.pictureText;
    return picture && work.over ? Object.assign(out, { pictureText: true }) : out;
  }

  function tidy(work) {
    var does = actions(work);
    work.held = work.confirmMs || work.held;
    if (!does.length) {
      work.paused = work.when === "press" ? work.paused : work.when;
      work.when = "press";
    } else if (work.paused) {
      work.when = work.paused;
      work.confirmMs = work.when === "after" ? work.held : 0;
      work.paused = "";
    }
    if (work.when === "while" && (does.length > 1 || D.stepKind(does[0]) !== "keys")) {
      work.when = "press";
    }
    if (work.when !== "after") {
      work.confirmMs = 0;
    }
  }

  function showsSomething(work) {
    if (work.show === "picture") {
      return !!work.picture.path;
    }
    return work.show === "plugin" ? !!work.value.id : !!(work.text.trim() || work.symbol);
  }

  window.CommanderButtonWork = { begin: begin, finish: finish, tidy: tidy, showsSomething: showsSomething };
})();
