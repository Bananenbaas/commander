/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var head = o.head;
    var rename = o.rename;
    var device = o.device;
    var moduleOf = o.moduleOf;
    var refusedLines = o.refusedLines;
    var deviceName = o.deviceName;
    var deviceInSentence = o.deviceInSentence;

    // The G703's page: its three tabs are one editor.
    var mousePg = null;

    // mousePage is the G703's page: its heading with the mouse's name and
    // the line the page gives, Rename as on every device module's page, then
    // the page.
    function mousePage() {
      var out = head(deviceName("g703"), mousePg ? mousePg.lead() : "");
      if (!mousePg) {
        out.push(el("p", "note error", "Could not load " + deviceInSentence("g703") + " page."));
        return out;
      }
      if (moduleOf("g703")) {
        out.push(rename.row("g703"));
      }
      out = rename.beside(out);
      if (!mousePg.node.isConnected) {
        mousePg.draw();
      }
      out.push(mousePg.node);
      return out;
    }

    function editors() {
      return mousePg ? [{ ed: mousePg, tab: "", panel: null, page: mousePg.id, label: deviceName(mousePg.id) }] : [];
    }

    function before() {
      return {
        isConnected: !!(device("g703") && device("g703").connected),
        refused: refusedLines("g703").join(" ")
      };
    }

    // The mouse page reads the mouse again when Commander has just
    // found or lost it, or says something else about its firmware.
    function stateCame(was, readAll) {
      var now = before();
      var refusedNow = now.refused !== was.refused;
      if (mousePg && mousePg.node.isConnected && refusedNow) {
        mousePg.draw();
      }
      if (mousePg && o.page() === "g703" && (readAll || refusedNow || was.isConnected !== now.isConnected)) {
        mousePg.refresh();
      }
    }

    // The mouse page reads the mouse on every visit.
    function visited(page) {
      if (page === "g703" && mousePg) {
        mousePg.refresh();
      }
    }

    function stopRecording(out) {
      if (mousePg && out.indexOf(mousePg.node) < 0) {
        mousePg.stopRecording();
      }
    }

    function drawn() {
      // A question in a dialog over the window goes with the page it asks
      // about, as a box in that page did.
      if (mousePg && !mousePg.node.isConnected) {
        mousePg.leave();
      }
    }

    function start() {
      if (window.CommanderMouse) {
        mousePg = window.CommanderMouse.create(o.api);
      }
    }

    function takes(page) {
      return page === "g703" && o.listed("g703");
    }

    return {
      start: start, takes: takes, draw: mousePage, editors: editors, before: before, stateCame: stateCame,
      visited: visited, stopRecording: stopRecording, drawn: drawn,
      focused: function () { visited(o.page()); }
    };
  }

  window.CommanderMousePage = { create: create };
})();
