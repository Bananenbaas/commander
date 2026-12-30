/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DEVICES_NOTE = "Commander only looks for the devices you turn on here. If you turn a device off here, you won't see it anywhere else in this window.";

  function create(api) {
    var el = api.el;
    var str = api.str;
    var render = api.render;
    var requests = api.requests;
    var run = requests.run;
    var noteLine = requests.noteLine;
    var setNote = requests.setNote;
    var deviceName = api.names.bare;
    var deviceInSentence = api.names.inSentence;

    function switchedOffLine(id) {
      return "Turned off. Commander doesn't look for " + deviceInSentence(id) + ".";
    }

    function kb7OffQuestion() {
      return "Turn off " + deviceInSentence("kb7") + " in Commander?";
    }

    function offQuestionMore(id) {
      return "Commander stops using it, and " + deviceInSentence(id) + " goes back to the lighting stored on it.";
    }

    var deviceAskDlg = null;
    var deviceAskKey = "";

    function askDevice(m, back) {
      if (!deviceAskDlg) {
        deviceAskDlg = api.askDialog(el);
        deviceAskDlg.node.addEventListener("close", function () {
          var key = deviceAskKey;
          deviceAskKey = "";
          var now = key ? document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]') : null;
          if (now && document.activeElement !== now) {
            now.focus();
          }
        });
      }
      deviceAskKey = str(back.getAttribute("data-key"));
      deviceAskDlg.open(kb7OffQuestion(), "Turn off", back, function () {
        setDevice(m, false);
      }, offQuestionMore(m.id));
    }

    function followDeviceAsk() {
      if (!deviceAskDlg || !deviceAskDlg.isOpen()) {
        return;
      }
      var sw = deviceAskKey ? document.querySelector('[data-key="' + deviceAskKey.replace(/["\\]/g, "") + '"]') : null;
      if (!sw || sw.getAttribute("aria-checked") !== "true") {
        deviceAskDlg.close();
        return;
      }
      deviceAskDlg.hold(sw.getAttribute("aria-busy") === "true");
    }

    function setDevice(m, on) {
      var key = "device:" + m.id;
      requests.setLead(key, "Could not save");
      run(key, "setDevice", { id: m.id, on: on }, function (res) {
        if (res && Array.isArray(res.modules) && api.state()) {
          api.state().modules = res.modules;
        }
        if (res && res.ok === false) {
          setNote(key, str(res.error), true);
        }
        api.loadSettings("settings");
      });
    }

    function devicesSection() {
      var list = api.state() && Array.isArray(api.state().modules) ? api.state().modules : [];
      if (list.length === 0) {
        return null;
      }
      var sec = el("section", "section cols");
      sec.appendChild(el("h2", "", "Devices"));
      var card = el("div", "card");
      card.appendChild(el("p", "note", DEVICES_NOTE));
      card.dataset.order = "devices";
      list.forEach(function (m) {
        var key = "device:" + m.id;
        var name = deviceName(m.id);
        var f = el("div", "field plugin");
        f.dataset.place = m.id;
        var row = el("div", "row");
        var sw = el("button", "toggle");
        sw.type = "button";
        sw.setAttribute("role", "switch");
        sw.setAttribute("data-key", key);
        sw.setAttribute("aria-checked", m.on ? "true" : "false");
        sw.setAttribute("aria-label", name);
        if (requests.isBusy(key)) {
          sw.setAttribute("aria-busy", "true");
          sw.setAttribute("aria-disabled", "true");
        }
        var track = el("span", "track");
        track.appendChild(el("span", "knob"));
        sw.appendChild(track);
        sw.appendChild(el("span", "", m.on ? "On" : "Off"));
        sw.addEventListener("click", function () {
          if (requests.isBusy(key)) {
            return;
          }
          if (m.on && m.id === "kb7") {
            requests.clearNote(key);
            render();
            askDevice(m, sw);
            return;
          }
          setDevice(m, !m.on);
        });
        var label = el("span", "plugin-name device-name", name);
        label.title = name;
        row.appendChild(label);
        row.appendChild(sw);
        f.appendChild(row);
        f.appendChild(el("p", "note", m.on ? str(m.lead) : switchedOffLine(m.id)));
        f.appendChild(noteLine(key));
        card.appendChild(f);
      });
      sec.appendChild(card);
      return sec;
    }

    return { card: devicesSection, follow: followDeviceAsk };
  }

  window.CommanderSettingsDevices = { create: create };
})();
