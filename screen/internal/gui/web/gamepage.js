/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var str = o.str;
    var main = o.main;
    var render = o.render;
    var games = o.games;
    var gameProfileNames = o.gameProfileNames;

    // The game profile pages share one editor.
    var game = null;
    var failed = null;

    var copyFailedLine = el("p", "note error worksilent");
    copyFailedLine.setAttribute("aria-live", "polite");
    copyFailedLine.hidden = true;

    // pageOf is the page of the game with this id: "desktop", a game's id,
    // or "" for a new one.
    function pageOf(id) {
      if (id === "desktop") {
        return "desktop";
      }
      return id === "" ? "new" : "game:" + id;
    }

    // gameIdOf is the id of the game a page shows, or null when it shows
    // none. A game's page stays while the editor holds that game, so a save
    // that gives it a new id, or a state event that has not caught up, does
    // not close it.
    function gameIdOf(page) {
      if (page === "desktop") {
        return "desktop";
      }
      if (page === "new") {
        return "";
      }
      if (page.indexOf("game:") !== 0) {
        return null;
      }
      var id = page.slice(5);
      var known = games().some(function (g) {
        return str(g.id) === id;
      });
      return known || (game && game.shows() === id) ? id : null;
    }

    function gamePage(id) {
      if (!game) {
        return [el("p", "note error", "Could not load the game profiles.")];
      }
      game.show(id);
      var out = [game.head];
      out.push(game.node);
      return out;
    }

    // gameSaved follows a game whose save gave it another id.
    function gameSaved(oldId, newId) {
      if (o.page() === pageOf(oldId)) {
        o.setPage(pageOf(newId));
      }
      render();
    }

    function gameCopied(oldId, newId) {
      if (o.page() === pageOf(oldId)) {
        o.setPage(pageOf(newId));
        main.scrollTop = 0;
      }
      render();
    }

    function copyFailed(id, text) {
      failed = gameIdOf(o.page()) === id ? null : { page: o.page(), text: text };
      render();
    }

    function drawCopyFailed() {
      if (failed && failed.page !== o.page()) {
        failed = null;
      }
      var text = failed ? failed.text : "";
      if (copyFailedLine.textContent !== text) {
        copyFailedLine.textContent = text;
      }
      copyFailedLine.hidden = !text;
    }

    function gameDeleted() {
      o.forgetLeaving();
      o.setPage("desktop");
      main.scrollTop = 0;
      render();
    }

    function start() {
      if (window.CommanderGames) {
        game = window.CommanderGames.create({
          call: o.call, save: o.save, el: el, plainError: o.plainError, onDirtyChange: o.onDirtyChange, onlyReads: o.onlyReads,
          onSaved: gameSaved, onCopied: gameCopied, onCopyFailed: copyFailed, onDeleted: gameDeleted, openProfile: o.openProfile,
          whenSaved: o.whenSaved, listed: o.listed, names: o.names, devices: o.devices,
          // Desktop's name as the sidebar shows it, for its page's heading.
          desktopName: function () {
            return gameProfileNames()[0];
          }
        });
      }
    }

    function takes(page) {
      return gameIdOf(page) !== null;
    }

    function editors() {
      return game ? [{ ed: game, tab: "", panel: null, label: game.name(), isSent: true }] : [];
    }

    function refresh() {
      if (game) {
        game.refresh();
      }
    }

    function stateCame(was, readAll) {
      if (readAll && game && game.node.isConnected) {
        game.readLists();
      }
    }

    function drawn() {
      if (game && !game.node.isConnected) {
        game.leave();
      }
    }

    return {
      start: start, takes: takes, editors: editors, refresh: refresh, stateCame: stateCame, drawn: drawn,
      draw: function (page) { return gamePage(gameIdOf(page)); },
      failedLine: copyFailedLine, drawFailed: drawCopyFailed
    };
  }

  window.CommanderGamePage = { create: create };
})();
