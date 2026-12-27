/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var Work = window.CommanderButtonWork;
  var STEPS = {
    1: { name: W.shows.heading, parts: ["shows"] },
    2: { name: W.looks.heading, parts: ["flips", "words", "crop", "look"] },
    3: { name: W.steps.heading, parts: ["does"] }
  };
  var RUNS = ["action", "state", "mode", "confirm"];

  function read(work, field) {
    var value = work[field];
    if (field === "color" || field === "titleColor") {
      return (value || D.paints()[0].value).toUpperCase();
    }
    if (field === "titleSize") {
      return Work.sizeOf(work) || "medium";
    }
    return field === "font" && value === W.looks.fonts[0] ? "" : value;
  }

  function create(places, api, store, pictures) {
    var place = places[0];
    var button = store.at(place.page, place.position);
    var work = Work.begin(button, place, api.device);
    var latest = pictures.latest();

    function now() {
      return Work.finish(work);
    }

    function preview() {
      return latest(now());
    }

    function isCut() {
      var drawn = preview();
      return !!drawn && !!drawn.cut;
    }

    function isEmptied() {
      return !work.asText && !Work.showsSomething(work);
    }

    return {
      isNew: !button, work: work, steps: STEPS, stage: window.CommanderButtonStage.create,
      finish: function () {
        return [now()];
      },
      context: {
        isNew: !button, button: now, preview: preview, isCut: isCut,
        at: function (position) {
          return position === place.position ? { button: now(), drawn: preview() } : null;
        },
        read: function (field) {
          return read(work, field);
        },
        mixed: function () {
          return null;
        },
        fonts: function () {
          return [work.kept.font];
        },
        iconSize: function () {
          return window.CommanderIconSize.sizeOf(work, api.device);
        },
        isTextCut: function () {
          return !Work.usesValue(work) && isCut();
        }
      },
      edit: function (fields, fn, ctx) {
        var steps = D.copy(work.steps);
        fn(work);
        Work.tidy(work);
        window.CommanderButtonSteps.followText(ctx, work);
        if (!D.alike(steps, work.steps) || fields.some(function (one) { return RUNS.indexOf(one) >= 0; })) {
          window.CommanderDanger.settle(work, ctx.plugins());
        }
      },
      problems: function (errors) {
        return { errors: errors, text: "" };
      },
      nothing: function () {
        return isEmptied() ? W.looks.nothingLeft : "";
      },
      isEmpty: function () {
        var missingValue = work.show === "picture" && work.over === "plugin" && !work.value.id;
        return missingValue || isEmptied() || !button && !Work.showsSomething(work);
      },
      values: function () {
        return [];
      }
    };
  }

  window.CommanderButtonOne = { create: create, read: read };
})();