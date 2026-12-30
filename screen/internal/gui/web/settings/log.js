/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LOG_DETAIL = "Log detail";
  var LOG_DETAIL_NOTE = "Detailed also records what was saved and what was sent to each device. Choose it when you're looking for the cause of a problem.";
  var LOG_LIMIT = "Maximum log size";
  var LOG_LIMIT_NOTE = "When the logs reach this size, Commander deletes the oldest entries.";
  var LOG_NO_LIMIT = "No limit";
  var LOG_USED_LESS = "Less than 1 MB used for logs";

  function logMB(n) {
    return n + " MB";
  }

  function logUsed(n) {
    return n > 0 ? n + " MB used for logs" : LOG_USED_LESS;
  }

  var LOG_MIN = 2;
  var LOG_MAX = 128;

  function create(api) {
    var el = api.el;
    var requests = api.requests;
    var run = requests.run;
    var noteLine = requests.noteLine;
    var setNote = requests.setNote;
    var saveSetting = api.saveSetting;
    var logLimitDraft;

    function logDetailField(s) {
      var f = el("div", "field");
      var label = el("p", "label-caps", LOG_DETAIL);
      label.id = "log-detail-label";
      f.appendChild(label);
      var seg = el("div", "seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-labelledby", "log-detail-label");
      seg.setAttribute("aria-describedby", "log-detail-hint");
      if (requests.isBusy("logDetail")) {
        seg.setAttribute("aria-busy", "true");
      }
      var level = s.logDetail === "detailed" ? "detailed" : "normal";
      [["normal", "Normal"], ["detailed", "Detailed"]].forEach(function (o) {
        var b = el("button", "", o[1]);
        b.type = "button";
        b.setAttribute("data-key", "logDetail:" + o[0]);
        b.setAttribute("aria-pressed", level === o[0] ? "true" : "false");
        if (requests.isBusy("logDetail")) {
          b.setAttribute("aria-disabled", "true");
        }
        b.addEventListener("click", function () {
          var now = api.settings() && api.settings().logDetail === "detailed" ? "detailed" : "normal";
          if (!requests.isBusy("logDetail") && now !== o[0]) {
            saveSetting("logDetail", { logDetail: o[0] });
          }
        });
        seg.appendChild(b);
      });
      f.appendChild(seg);
      var hint = el("p", "note", LOG_DETAIL_NOTE);
      hint.id = "log-detail-hint";
      f.appendChild(hint);
      f.appendChild(noteLine("logDetail"));
      return f;
    }

    function saveLogLimit(v) {
      logLimitDraft = v;
      if (requests.isBusy("logLimit")) {
        return;
      }
      run("logLimit", "saveSettings", { logLimitMB: v }, function (result) {
        api.setSettings(result);
        setNote("logLimit", "Saved", false);
        var next = logLimitDraft;
        logLimitDraft = undefined;
        if (typeof next === "number" && result && next !== result.logLimitMB) {
          saveLogLimit(next);
        }
      });
    }

    function logLimitField(s) {
      var f = el("div", "field");
      var label = el("p", "label-caps", LOG_LIMIT);
      label.id = "log-limit-label";
      f.appendChild(label);
      var saved = typeof s.logLimitMB === "number" ? s.logLimitMB : 4;
      var v = requests.isBusy("logLimit") && typeof logLimitDraft === "number" ? logLimitDraft : saved;
      var row = el("div", "row");
      var range = el("input", "brange");
      range.type = "range";
      range.min = String(LOG_MIN);
      range.max = String(LOG_MAX);
      range.step = "1";
      range.value = String(v);
      range.id = "log-limit";
      range.setAttribute("data-key", "logLimit");
      range.setAttribute("aria-labelledby", "log-limit-label");
      range.setAttribute("aria-describedby", "log-limit-hint");
      range.setAttribute("aria-valuetext", logMB(v));
      range.disabled = s.logNoLimit === true;
      if (requests.isBusy("logLimit")) {
        range.setAttribute("aria-busy", "true");
      }
      var val = el("span", "bconfirm-val", logMB(v));
      range.addEventListener("input", function () {
        var n = parseInt(range.value, 10);
        if (n >= LOG_MIN && n <= LOG_MAX) {
          val.textContent = logMB(n);
          range.setAttribute("aria-valuetext", logMB(n));
        }
      });
      range.addEventListener("change", function () {
        var n = parseInt(range.value, 10);
        if (n >= LOG_MIN && n <= LOG_MAX && api.settings() && !api.settings().logNoLimit) {
          saveLogLimit(n);
        }
      });
      row.appendChild(range);
      row.appendChild(val);
      f.appendChild(row);
      var check = el("label", "bcheck");
      var box = el("input");
      box.type = "checkbox";
      box.id = "log-no-limit";
      box.checked = s.logNoLimit === true;
      box.setAttribute("data-key", "logNoLimit");
      box.setAttribute("aria-describedby", "log-limit-hint");
      if (requests.isBusy("logNoLimit")) {
        box.setAttribute("aria-busy", "true");
      }
      box.addEventListener("change", function () {
        if (requests.isBusy("logNoLimit") || !api.settings()) {
          box.checked = !!(api.settings() && api.settings().logNoLimit);
          return;
        }
        saveSetting("logNoLimit", { logNoLimit: box.checked });
      });
      check.appendChild(box);
      check.appendChild(el("span", "", LOG_NO_LIMIT));
      f.appendChild(check);
      var hint = el("p", "note", LOG_LIMIT_NOTE);
      hint.id = "log-limit-hint";
      f.appendChild(hint);
      f.appendChild(el("p", "note", logUsed(typeof s.logUsedMB === "number" ? s.logUsedMB : 0)));
      f.appendChild(noteLine("logLimit"));
      f.appendChild(noteLine("logNoLimit"));
      return f;
    }

    return { detail: logDetailField, limit: logLimitField };
  }

  window.CommanderSettingsLog = { create: create };
})();
