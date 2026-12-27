/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var Offers = window.CommanderOffers;
  var Work = window.CommanderButtonWork;

  function ownSteps(work) {
    return work.steps.length > 1 || work.steps.some(function (step) {
      return typeof step.plugin !== "string";
    });
  }

  function onlyStep(work) {
    return ownSteps(work) ? null : work.steps[0] || null;
  }

  function chosenIn(work) {
    var step = onlyStep(work);
    if (work.only) {
      return { plugin: step ? step.plugin : work.only.plugin, id: "", action: step ? step.action : work.only.action };
    }
    return { plugin: work.value.plugin, id: work.value.id, action: step && step.plugin === work.value.plugin ? step.action : "" };
  }

  function nameOfValue(work, plugins) {
    var found = Offers.find(plugins, "values", work.value.plugin, work.value.id);
    return (found.choice || found.line || { name: "" }).name;
  }

  function letGo(work, plugins) {
    var name = work.value.id ? nameOfValue(work, plugins) : "";
    if (work.by.name === "kept" && work.value.whole === null && name && work.value.name === Work.shortName(work.value, name)) {
      work.by.name = "value";
    }
    if (work.by.symbol === "kept") {
      work.by.symbol = "value";
      work.lowered = work.titleX === null && work.titleY === null;
    }
  }

  function showValue(work, line, overlay) {
    work.only = null;
    work.value.plugin = line.plugin;
    work.value.id = line.id;
    if (work.by.name === "" || work.by.name === "value") {
      work.value.name = Work.shortName(work.value, line.name);
      work.by.name = "value";
    }
    if (overlay) {
      work.by.text = work.by.text === "line" ? "kept" : work.by.text;
      Work.putOver(work, "plugin");
      return;
    }
    work.show = work.wants = "plugin";
    if (["value", "step", "line"].indexOf(work.by.text) >= 0) {
      work.text = work.by.text = "";
    }
  }

  function showAction(work, line, action) {
    var isTyped = work.by.text === "user" && !!work.text.trim();
    work.only = { plugin: line.plugin, action: action, text: Offers.titleOf({ line: line, choice: byId(line.choices, action) }), isOn: true };
    work.value.plugin = work.value.id = "";
    if (work.over === "plugin") {
      work.over = "";
    }
    if (work.by.name === "value") {
      work.value.name = work.by.name = "";
    }
    work.show = work.wants = "text";
    if (!isTyped) {
      work.by.text = ownSteps(work) ? "line" : "step";
    }
  }

  function byId(list, id) {
    return list.filter(function (one) {
      return one.id === id;
    })[0] || null;
  }

  function takeSteps(work, line, action) {
    var steps = action ? [{ plugin: line.plugin, action: action }] : [];
    if (ownSteps(work)) {
      return;
    }
    if (line.shows) {
      work.came = { steps: steps, name: line.name, was: work.by.steps === "value" ? work.came.was : work.steps };
    }
    work.steps = steps;
    work.by.steps = line.shows ? "value" : "user";
  }

  function putOver(ctx, work, line) {
    var press = Offers.pressOfValue(ctx.plugins(), line.plugin, line.id);
    showValue(work, line, true);
    if (work.by.steps === "value") {
      work.came = { steps: press ? [{ plugin: line.plugin, action: press.id }] : [], name: line.name, was: work.came.was };
    }
    if (["", "value"].indexOf(work.by.symbol) >= 0) {
      window.CommanderButtonIcons.bring(ctx, work, "value", Offers.iconOf(line, null));
    }
  }

  function choose(ctx, line, action, overlay) {
    ctx.edit(["plugin", "symbol", "title", "action"], function (work) {
      letGo(work, ctx.plugins());
      if (overlay) {
        putOver(ctx, work, line);
        return;
      }
      if (line.shows) {
        showValue(work, line);
      } else {
        showAction(work, line, action);
      }
      takeSteps(work, line, action);
      if (line.shows) {
        window.CommanderButtonIcons.bring(ctx, work, "value", Offers.iconOf(line, null));
      } else {
        window.CommanderButtonSteps.bringIcon(ctx, work, { plugin: line.plugin, action: action }, ownSteps(work) ? "line" : "step");
      }
    });
  }

  window.CommanderButtonFill = { choose: choose, chosenIn: chosenIn, onlyStep: onlyStep };
})();
