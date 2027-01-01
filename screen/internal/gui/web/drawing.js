/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var main = o.main;
    var nav = o.nav;
    var pages = o.pages;
    var ask = o.ask;
    var stateNow = o.state;
    var workDialog = o.workDialog;
    var savedLine = o.savedLine;
    var unsaved = o.unsaved;
    var closing = o.closing;
    var gamePages = o.gamePages;
    var kb7Page = o.kb7Page;

    var redraw = {
      dragging: false,
      renderLater: false
    };

    function renderMain() {
      var page = o.page();
      var out;
      var shown = stateNow() ? pages.find(function (p) { return p.takes(page); }) : null;
      if (!stateNow()) {
        out = [el("p", "note error", o.stateError() ? o.plainError(o.NO_COMMANDER, o.stateError()) : "Connecting to Commander")];
      } else if (shown) {
        out = shown.draw(page);
      } else {
        // The page cannot show (its device is off or not known): the page
        // the window opens on, which always can.
        o.goHome();
        renderMain();
        return;
      }
      gamePages.drawFailed();
      out.unshift(gamePages.failedLine);
      // First what the user has to know when the work dialog gave up.
      workDialog.drawWorkSilent();
      out.unshift(workDialog.workSilent);
      // The save bar comes last in every page and sticks to its bottom.
      savedLine.draw();
      out.push(savedLine.node);
      var asks = unsaved.isClosing() && closing.popupChanged();
      if (!asks) {
        out.push(unsaved.bar);
      }
      var top = main.scrollTop;
      window.CommanderCommon.replaceKeeping(main, out);
      unsaved.draw();
      main.scrollTop = top;
      ask("stopRecording", out);
      ask("drawn");
      closing.askIn(asks ? unsaved.bar : null);
      ask("seen");
    }

    // A drag in progress is canceled by the browser when the element being
    // dragged, or the one it is over, leaves the page; a redraw replaces
    // both. While a drag runs, redraws wait and one follows when it ends
    // (seen 2026-12-02: dragging a button on the KB7 and the DisplayPad did
    // nothing, as state events redrew the page every few seconds).
    document.addEventListener("dragstart", function () {
      redraw.dragging = true;
    }, true);
    document.addEventListener("dragend", function () {
      redraw.dragging = false;
      if (redraw.renderLater) {
        redraw.renderLater = false;
        render();
      }
    }, true);
    // A drag with the pointer on a preview (a title, a picture) loses the
    // pointer when a redraw moves the preview: it says when it starts and
    // ends (buttons/crop.js dragSignal), and redraws wait for it the same way.
    document.addEventListener("previewdragstart", function () {
      redraw.dragging = true;
    });
    document.addEventListener("previewdragend", function () {
      redraw.dragging = false;
      if (redraw.renderLater) {
        redraw.renderLater = false;
        render();
      }
    });

    function render() {
      if (redraw.dragging) {
        redraw.renderLater = true;
        return;
      }
      // Keep the focus on the same control across a redraw.
      var focused = document.activeElement;
      var key = focused && focused.getAttribute ? focused.getAttribute("data-key") : null;
      var removeIndex = key && key.startsWith("removePlugin:") ?
        Array.from(document.querySelectorAll('[data-key^="removePlugin:"]')).indexOf(focused) : -1;
      if (key !== "profile:use") {
        kb7Page.setAdded("");
      }
      o.renderTop();
      renderMain();
      o.syncNotes();
      o.renderNav();
      o.attention.look();
      o.watchHeight();
      if (kb7Page.added() && document.querySelector('[data-key="' + kb7Page.added() + '"]')) {
        key = kb7Page.added();
        kb7Page.setAdded("");
      }
      if (key) {
        var again = document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
        if (!again && key.indexOf("notice:") === 0) {
          // The notice went away with the choice: the focus goes to the tabs.
          again = document.getElementById("tab-" + o.tab());
        }
        if (!again && key.startsWith("installPlugin:")) {
          again = document.querySelector('[data-key="plugin:' + CSS.escape(key.split(":")[1]) + '"]');
        }
        if (!again && removeIndex >= 0) {
          again = document.querySelectorAll('[data-key^="removePlugin:"]')[removeIndex] ||
            document.querySelector('.get-plugins [data-key="checkPluginUpdates"]');
        }
        if (!again && key.startsWith("pluginUpdate:")) {
          again = document.getElementById("plugin-version-" + key.split(":")[2]) ||
            document.querySelector('[data-key="checkPluginUpdates"]');
        }
        if (!again && key.startsWith("nav:")) {
          again = nav.querySelector('[data-key="nav:' + CSS.escape(o.beside(key.slice(4))) + '"]');
        }
        if (!again && document.activeElement === document.body && main.querySelector('.dpage:not(:has([role="tab"]))')) {
          again = nav.querySelector('[data-key="nav:' + CSS.escape(o.page()) + '"]');
        }
        if (again) {
          again.focus({ preventScroll: !/^(installPlugin|removePlugin):/.test(key) || key === again.getAttribute("data-key") });
        }
      }
      unsaved.keepFocus(focused);
      kb7Page.hold(main);
    }

    return { render: render };
  }

  window.CommanderDrawing = { create: create };
})();
