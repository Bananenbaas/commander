/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(api) {
    var el = api.el;
    var requests = api.requests;
    var run = requests.run;
    var noteLine = requests.noteLine;
    var setNote = requests.setNote;

    function saveSetting(key, args) {
      run(key, "saveSettings", args, function (result) {
        api.setSettings(result);
        setNote(key, "Saved", false);
      });
    }

    function toggle(key, label, on, field, about) {
      var b = el("button", "toggle");
      b.type = "button";
      b.setAttribute("role", "switch");
      b.setAttribute("data-key", key);
      b.setAttribute("aria-checked", on ? "true" : "false");
      if (requests.isBusy(key)) {
        b.setAttribute("aria-busy", "true");
        b.setAttribute("aria-disabled", "true");
      }
      var track = el("span", "track");
      track.appendChild(el("span", "knob"));
      b.appendChild(track);
      b.appendChild(el("span", "", label));
      b.addEventListener("click", function () {
        if (requests.isBusy(key) || !api.settings()) {
          return;
        }
        var args = {};
        args[field] = !api.settings()[field];
        saveSetting(key, args);
      });
      var f = el("div", "field");
      f.appendChild(about ? withHelp(b, about) : b);
      f.appendChild(noteLine(key));
      return f;
    }

    function withHelp(control, text) {
      var help = window.CommanderTips.help({ key: "about:" + control.getAttribute("data-key"), name: "About this setting", text: text });
      var row = el("div", "lkeep");
      control.setAttribute("aria-describedby", help.id);
      row.appendChild(control);
      row.appendChild(help.node);
      return row;
    }

    return { save: saveSetting, toggle: toggle };
  }

  window.CommanderSettingsSwitch = { create: create };
})();
