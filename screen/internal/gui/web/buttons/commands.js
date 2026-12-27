/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(grid, store, selection, isFree, place) {
    function deleteChosen() {
      var all = selection.places();
      if (!selection.buttons().length) {
        return;
      }
      store.remove(all);
      grid.choose(all[0].page, all[0].position);
      grid.focus();
    }

    function undo() {
      var at = store.undo();
      if (at) {
        grid.choose(at.page, at.position);
        grid.focus();
      }
    }

    var words = window.CommanderButtonWords.page;
    var D = window.CommanderButtonDraft;
    var copied = [];
    var menu = window.CommanderButtonSpotMenu.create(grid);

    function copy() {
      var buttons = selection.buttons();
      if (buttons.length) {
        copied = D.copy(buttons);
      }
    }

    function replace() {
      return grid.places().length === 1 && grid.position() === grid.here() && !!store.at(grid.page(), grid.here());
    }

    function paste() {
      if (!copied.length) {
        return;
      }
      var spots = store.arrange("paste", grid.page(), copied, copied[0].position, grid.here(), replace());
      if (spots) {
        grid.group(spots, spots[0]);
        grid.land({ page: grid.page(), positions: spots });
        grid.focus();
      }
    }

    function free() {
      return isFree() && !document.querySelector("dialog[open]");
    }

    function open(button, e) {
      if (!free()) {
        return;
      }
      var count = selection.buttons().length;
      var amount = store.list().filter(function (b) { return b.page === grid.page(); }).length;
      var fits = copied.length && store.plan("paste", grid.page(), copied, copied[0].position, grid.here(), replace()).spots.length;
      menu.show(button, e, [
        { text: words.copy, keys: words.copyKeys, enabled: count, run: copy },
        { text: words.paste, keys: words.pasteKeys, enabled: fits, run: paste },
        { text: words.copyTo, enabled: count === 1, run: function () { place("copy"); } },
        { text: words.moveTo, enabled: count === 1, run: function () { place("move"); } },
        { text: words.remove, keys: words.delKey, enabled: count, run: deleteChosen },
        { text: words.selectAll, keys: words.allKeys, enabled: amount > count, run: grid.every }
      ]);
    }

    grid.onMenu(open);
    grid.node.addEventListener("keydown", function (e) {
      if (e.defaultPrevented || e.target !== document.activeElement || !e.target.matches(".bplace") ||
        e.altKey || e.metaKey || !free()) {
        return;
      }
      var key = e.key.toLowerCase();
      var edit = e.ctrlKey && !e.shiftKey ? { c: copy, v: paste, z: undo }[key] :
        !e.ctrlKey && !e.shiftKey && key === "delete" ? deleteChosen : null;
      var context = !e.ctrlKey && (key === "contextmenu" || e.shiftKey && key === "f10");
      if (edit || context) {
        e.preventDefault();
        if (!e.repeat) {
          if (context) {
            open(e.target);
          } else {
            edit();
          }
        }
      }
    });

    return { remove: deleteChosen, undo: undo, close: menu.close };
  }

  window.CommanderButtonCommands = { create: create };
})();
