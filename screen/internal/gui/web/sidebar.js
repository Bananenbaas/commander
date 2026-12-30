/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var str = o.str;
    var nav = o.nav;
    var state = o.state;
    var run = o.run;
    var noteLine = o.noteLine;
    var games = o.games;
    var gameName = o.gameName;
    var activeGame = o.activeGame;
    var follower = o.follower;
    var everyDeviceOff = o.everyDeviceOff;
    var deviceName = o.deviceName;
    var capitalFirst = o.capitalFirst;
    var markOf = o.markOf;
    var plusMark = o.marks.plusMark;
    var triangleMark = o.marks.triangleMark;
    var iconRow = o.marks.iconRow;
    var gearMark = o.marks.gearMark;
    var updatesMark = o.marks.updatesMark;
    var helpMark = o.marks.helpMark;
    var rowTips = o.rowTips;
    var rowOrder = o.rowOrder;
    var attention = o.attention;
    var updateOffered = o.updateOffered;
    var deviceOffer = o.deviceOffer;
    var pluginOffers = o.pluginOffers;
    var renderFoot = o.renderFoot;

    function markSlot() {
      var m = el("span", "nav-mark");
      m.setAttribute("aria-hidden", "true");
      return m;
    }

    function navItem(page, label) {
      var b = el("button", "nav-item");
      b.type = "button";
      b.setAttribute("data-key", "nav:" + page);
      if (o.page() === page) {
        b.setAttribute("aria-current", "page");
      }
      b.appendChild(markSlot());
      b.appendChild(el("span", "label", label));
      b.addEventListener("click", function () {
        o.open(page);
      });
      return b;
    }

    function helpItem() {
      var b = el("button", "nav-item");
      b.type = "button";
      b.setAttribute("data-key", "nav:help");
      b.appendChild(markSlot());
      b.appendChild(el("span", "label", "Help"));
      rowTips.tell(b, ["Opens in your browser"]);
      b.addEventListener("click", function () {
        run("openHelp", "openHelp", undefined, function () {});
      });
      return b;
    }

    var NO_DEVICES_ON = "No devices are turned on in Commander. Turn one on in Settings.";
    var NO_DEVICES_FOUND = "No devices connected yet. Devices show up here when you connect them.";

    function deviceRow(page, name, markOf) {
      var item = navItem(page, name);
      var mark = markOf(page);
      var slot = item.firstChild;
      slot.classList.add(mark.kind);
      if (mark.kind === "alert") {
        slot.appendChild(triangleMark(page));
        attention.pulse(slot, page, mark.lines[0]);
      } else {
        attention.still(page);
        slot.appendChild(el("span", mark.kind === "ok" ? "pip" : "pip ring"));
      }
      item.appendChild(el("span", "sr-only", spoken(name, mark.lines[0])));
      item.markOf = markOf;
      return rowTips.tell(item, mark.lines, true, stateAlone(name, mark.lines[0]));
    }

    function stateAlone(name, line) {
      var state = spoken(name, line).slice(1);
      return state !== line && /^\p{Ll}/u.test(state) ? capitalFirst(state) : "";
    }

    function spoken(name, line) {
      if (line.indexOf(name + " ") === 0) {
        return " " + line.slice(name.length + 1);
      }
      return " " + line;
    }

    function renderNav() {
      var st = state() || {};
      var kids = [];
      kids.push(el("h2", "", "Game profiles"));
      var desk = st.desktop || {};
      var active = activeGame();
      var onDesktop = !!follower() && active < 0;
      kids.push(profileRow("desktop", str(desk.name) || "Desktop", onDesktop));
      kids = kids.concat(rowOrder.movable("profiles", games().map(function (g, i) {
        return profileRow("game:" + str(g.id), gameName(g), i === active);
      })));
      kids.push(iconRow(navItem("new", "New"), plusMark()));
      kids.push(noteLine("order:profiles"));

      kids.push(el("h2", "", "Devices"));
      var devices = o.devices();
      if (state() && devices.length === 0) {
        kids.push(el("p", "nav-note", everyDeviceOff() ? NO_DEVICES_ON : NO_DEVICES_FOUND));
      }
      kids = kids.concat(rowOrder.movable("devices", devices.map(function (id) {
        return deviceRow(id, deviceName(id), markOf(id));
      })));
      kids.push(noteLine("order:devices"));

      kids.push(el("h2", "", "Commander"));
      kids.push(attention.settingsRow(iconRow(navItem("settings", "Settings"), gearMark())));
      kids.push(updatesRow(iconRow(navItem("updates", "Updates"), updatesMark(updateOffered()))));
      kids.push(iconRow(helpItem(), helpMark()));
      kids.push(noteLine("openHelp"));
      rowTips.replaceRows(kids);
      rowOrder.drawn();
      renderFoot();
    }

    function drawNavStatus() {
      nav.querySelectorAll("[data-key]").forEach(function (row) {
        var id = row.getAttribute("data-key").slice(4);
        var lines = row.markOf ? row.markOf(id).lines : [];
        if (!lines.length || lines.join("\n") === row.tipLines.join("\n")) {
          return;
        }
        row.querySelector(".sr-only").textContent = spoken(deviceName(id), lines[0]);
        rowTips.tell(row, lines, true, stateAlone(deviceName(id), lines[0]));
      });
    }

    function updatesRow(item) {
      var versions = [updateOffered() ? str(o.update().available) : "", deviceOffer()];
      var lines = versions.concat(pluginOffers()).filter(Boolean).map(function (v) { return "Update available: " + v; });
      return lines.length ? rowTips.tell(item, lines) : item;
    }

    var ACTIVE = "active";

    function profileRow(page, name, isActive) {
      var item = navItem(page, name);
      if (isActive) {
        item.firstChild.appendChild(el("span", "bar"));
        item.appendChild(el("span", "sr-only", " " + ACTIVE));
      }
      return item;
    }

    return { renderNav: renderNav, drawNavStatus: drawNavStatus };
  }

  window.CommanderSidebar = { create: create };
})();
