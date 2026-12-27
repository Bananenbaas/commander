/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var MARK = "{value}";
  var MOST_TEXT = 64;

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

  function roomFor(value, part) {
    var other = part === "whole" ? 0 : joinText(Object.assign({}, value, { whole: null, name: "", after: "" }, part === "name" ? { name: "-", after: value.after } : { name: value.name, after: "-" })).length - 1;
    return MOST_TEXT - other;
  }

  function shortName(value, name) {
    return name.slice(0, Math.max(0, roomFor(value, "name"))).trim();
  }

  function setSymbol(work, path) {
    var own = work.show === "picture" ? null : work.own;
    if (own && path && work.titleX === own.x && work.titleY === own.y) {
      work.lowered = true;
      work.titleX = work.titleY = null;
      work.titleOnKey = false;
    } else if (own && !path && work.lowered && work.titleX === null && work.titleY === null) {
      work.lowered = false;
      work.titleX = own.x;
      work.titleY = own.y;
    }
    work.symbol = path;
  }

  function bringAlong(work) {
    var on = work.show === "plugin";
    if (work.by.steps === "value") {
      work.steps = on ? work.came.steps : work.came.was;
    }
    if (["step", "line", "value"].indexOf(work.by.symbol) >= 0) {
      setSymbol(work, on || work.by.symbol !== "value" ? work.brought.path : work.symbolWas);
    }
  }

  function isHidden(button) {
    return !!button.hideTitle || !!button.plugin && !button.pluginText;
  }

  function textOf(work) {
    var text = joinText(work.value);
    var was = work.kept.pluginText;
    return text === joinText(splitText(was)) && (was || !work.asText) ? was : text || MARK;
  }

  function overOf(button) {
    return !button.picture || !button.pictureText ? "" : button.plugin ? "plugin" : "text";
  }

  function showOf(button) {
    return button.picture ? "picture" : button.plugin ? "plugin" : "text";
  }

  function onlyOf(button) {
    var step = button.steps.length === 1 && !button.state && !button.plugin && !button.picture ? button.steps[0] : null;
    return step && typeof step.plugin === "string" ? { plugin: step.plugin, action: step.action, text: "", isOn: true } : null;
  }

  function kindOf(work) {
    var show = work.show || "text";
    return show === "text" && work.only && work.only.isOn ? "plugin" : show;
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
      text: kept.title, titleX: kept.titleX, titleY: kept.titleY, titleOnKey: !!kept.titleOnKey, titleSize: kept.titleSize, font: kept.font, color: kept.color, symbol: kept.symbol,
      value: value, asText: !isHidden(kept), frame: kept.frame !== false, titleColor: kept.titleColor || D.white(),
      symbolSize: typeof kept.symbolSize === "number" ? kept.symbolSize : null,
      picture: { path: kept.picture, zoom: kept.pictureZoom, x: kept.pictureX, y: kept.pictureY }, over: overOf(kept),
      steps: steps,
      when: kept.hold ? "while" : kept.confirmMs > 0 ? "after" : "press", confirmMs: kept.confirmMs,
      held: kept.confirmMs, paused: "", wants: "", off: D.copy(D.holdingOff(kept)), forced: null,
      only: onlyOf(kept), symbolWas: kept.symbol,
      by: { text: kept.title ? "kept" : "", name: kept.plugin ? "kept" : "", symbol: kept.symbol ? "kept" : "", steps: by(steps.length) },
      isSized: false, isSmaller: false, came: null, brought: null, own: device.newTitle,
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

  function showsText(work) {
    return work.show === "picture" ? work.over === "text" : (work.show || "text") === "text";
  }

  function usesValue(work) {
    return work.show === "picture" ? work.over === "plugin" : work.show === "plugin";
  }

  function hasWords(work) {
    return work.asText && (usesValue(work) ? !!work.value.id : showsText(work) && !!work.text.trim());
  }

  function putOver(work, what) {
    var own = work.own;
    if (what) {
      work.asText = true;
      if (!work.over && own && work.titleX === own.x && work.titleY === own.y && !work.titleOnKey) {
        work.titleX = work.titleY = null;
      }
    }
    work.over = what;
  }

  function hasName(work) {
    return hasWords(work) && (usesValue(work) ? textOf(work) : work.text).split("\n").filter(function (line) {
      return !!line.trim();
    }).length > 1;
  }

  function sizeOf(work) {
    return work.isSmaller && showsText(work) ? "small" : work.titleSize;
  }

  function finish(work) {
    var kept = work.kept;
    var show = work.show || "text";
    var asBefore = show === showOf(kept) && work.over === overOf(kept);
    var picture = show === "picture";
    var value = usesValue(work);
    var state = light(work);
    var out = Object.assign(D.copy(kept), {
      title: showsText(work) ? work.text : asBefore ? kept.title : "",
      titleX: work.titleX, titleY: work.titleY, titleOnKey: work.titleOnKey, titleSize: sizeOf(work), font: work.font, color: work.color,
      symbol: !picture ? work.symbol : asBefore ? kept.symbol : "",
      picture: picture ? work.picture.path : "",
      pictureZoom: picture ? work.picture.zoom : null, pictureX: picture ? work.picture.x : null, pictureY: picture ? work.picture.y : null,
      plugin: value ? work.value.plugin : asBefore ? kept.plugin : "",
      pluginValue: value ? work.value.id : asBefore ? kept.pluginValue : "",
      pluginText: value ? textOf(work) : asBefore ? kept.pluginText : "",
      frame: work.frame, hideTitle: !work.asText, symbolSize: work.symbolSize, titleColor: work.titleColor,
      steps: D.copy(actions(work)), state: state ? state.state : "",
      hold: work.when === "while", confirmMs: work.when === "after" ? work.confirmMs : 0
    });
    delete out.pictureText;
    delete out.confirmOff;
    if (work.when === "press" && work.off.length) {
      out.confirmOff = { page: kept.page, position: kept.position, actions: D.copy(work.off) };
    }
    return picture && (value || showsText(work) && work.text.trim()) ? Object.assign(out, { pictureText: true }) : out;
  }

  function tidy(work) {
    bringAlong(work);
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
    return hasWords(work) || !!work.symbol && (work.show !== "plugin" || !!work.value.id);
  }

  window.CommanderButtonWork = {
    kindOf: kindOf, usesValue: usesValue, begin: begin, finish: finish, tidy: tidy, showsSomething: showsSomething, hasWords: hasWords, hasName: hasName, putOver: putOver, setSymbol: setSymbol, sizeOf: sizeOf, roomFor: roomFor, shortName: shortName
  };
})();
