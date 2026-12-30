/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var FOLLOW_EXPLAINED = "When you change the profile on the device you choose here, Commander switches your other devices to the same game profile.";
  var FOLLOW_NO_DEVICE = "None of the devices turned on in Commander has its own profiles.";

  function create(api) {
    var el = api.el;
    var str = api.str;
    var requests = api.requests;
    var noteLine = requests.noteLine;
    var saveSetting = api.saveSetting;
    var moduleOf = api.moduleOf;
    var deviceName = api.names.bare;

    function switchingSection(s) {
      var devices = (Array.isArray(s.followDevices) ? s.followDevices : []).filter(function (d) {
        return d && typeof d === "object" && str(d.id) && str(d.name);
      });
      var sec = el("section", "section half");
      sec.appendChild(el("h2", "", "Switching game profiles"));
      var card = el("div", "card");
      var f = el("div", "field");
      f.appendChild(el("p", "label-caps", "Device to follow"));
      var seg = el("div", "seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", "Device to follow");
      seg.dataset.order = "devices";
      if (requests.isBusy("follow")) {
        seg.setAttribute("aria-busy", "true");
      }
      var follow = str(s.follow) || "none";
      [["none", "None"]].concat(devices.map(function (d) {
        return [d.id, moduleOf(d.id) ? deviceName(d.id) : d.name];
      })).forEach(function (o) {
        var b = el("button", "", o[1]);
        b.type = "button";
        b.setAttribute("data-key", "follow:" + o[0]);
        b.dataset.place = o[0];
        b.setAttribute("aria-pressed", follow === o[0] ? "true" : "false");
        if (requests.isBusy("follow")) {
          b.setAttribute("aria-disabled", "true");
        }
        b.addEventListener("click", function () {
          if (!requests.isBusy("follow") && (str(api.settings().follow) || "none") !== o[0]) {
            saveSetting("follow", { follow: o[0] });
          }
        });
        seg.appendChild(b);
      });
      f.appendChild(seg);
      f.appendChild(el("p", "note", devices.length > 0 ? FOLLOW_EXPLAINED : FOLLOW_NO_DEVICE));
      f.appendChild(noteLine("follow"));
      card.appendChild(f);
      sec.appendChild(card);
      return sec;
    }

    return { card: switchingSection };
  }

  window.CommanderSettingsSwitching = { create: create };
})();
