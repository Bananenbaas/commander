/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var main = o.main;
    var el = o.el;
    var str = o.str;
    var call = o.call;
    var render = o.render;
    var editors = o.editors;
    var tellWindow = o.tellWindow;
    var focusable = o.focusable;
    var focusBack = o.focusBack;
    var setAtRest = o.setAtRest;
    var putSavedAway = o.putSavedAway;
    var setUnsent = o.setUnsent;

    var going = {
      leaving: null, // what to do once the unsaved-changes question is answered
      afterSave: null,
      savingAll: false
    };

    function dropLeaving() {
      if (dirtyEditors().length === 0) {
        going.leaving = null;
      }
    }

    function dirtyEditors() {
      var out = editors().filter(function (e) {
        return e.ed.dirty() || going.leaving === closeWindow && !!e.ed.popup && e.ed.popup.changed();
      });
      if (going.leaving === closeWindow && o.typed()) {
        out.push(o.typedEditor());
      }
      return out;
    }

    // onDirtyChange can come in the middle of a redraw (render shows the
    // editor a profile), so the redraw it asks for waits for that one.
    function onDirtyChange(dirty) {
      // The question stays while another tab still has changes.
      if (!dirty) {
        dropLeaving();
      }
      if (dirty) {
        setAtRest(false);
        putSavedAway();
      }
      Promise.resolve().then(render);
    }

    // whenSaved runs go now or, while a tab has unsaved changes, once the
    // user has answered the question in the page.
    function whenSaved(go) {
      going.leaving = going.afterSave = go;
      if (dirtyEditors().length === 0) {
        going.leaving = going.afterSave = null;
        go();
        return;
      }
      render();
      saveAllBtn.focus();
    }

    function closeWindow() {
      tellWindow("__close");
    }

    // unsavedText names what has changes as the screen shows it, so Discard
    // says what it drops: the tabs of the page shown, else the page.
    function unsavedText(asks) {
      var more = asks ? " Save or discard them to continue." : "";
      var dirty = dirtyEditors();
      var names = dirty.reduce(function (all, e) {
        var tabs = e.ed.changedTabs && e.page === o.page() ? e.ed.changedTabs() : [];
        return all.concat(tabs.length ? tabs : e.label);
      }, []).filter(function (name, i, all) {
        return all.indexOf(name) === i;
      });
      dirty.forEach(function (e) {
        more += e.ed.more ? " " + e.ed.more() : "";
      });
      if (names.length === 0) {
        return "You have unsaved changes." + more;
      }
      var list = names.length < 3 ? names.join(" and ") :
        names.slice(0, -1).join(", ") + ", and " + names[names.length - 1];
      return "You have unsaved changes in " + list + "." + more;
    }

    // The save bar is the one place where changes are saved or dropped, for
    // every page and tab. It shows while anything is unsaved, stays in view
    // at the bottom, and is also the question asked before a page or profile
    // with unsaved changes is left.
    var saveBar = el("div", "savebar");
    saveBar.hidden = true;
    saveBar.setAttribute("role", "group");
    saveBar.setAttribute("aria-label", "Unsaved changes");
    var saveBarText = el("p", "savebar-text");
    saveBarText.setAttribute("aria-live", "polite");
    var saveBarActs = el("div", "savebar-acts");
    var barButton = window.CommanderSaveBar.buttons(el, saveBarActs);
    var undoBtn = barButton("save:undo", "btn", window.CommanderButtonWords.page.undo, function () {
      if (!going.savingAll && !undoBtn.hidden && undoBtn.action) {
        undoBtn.action();
      }
    });
    var saveAllBtn = barButton("save:all", "btn primary", "Save", saveAll);
    var discardAllBtn = barButton("save:discard", "btn", "Discard", discardAll);
    var keepBtn = barButton("save:keep", "btn", "Keep editing", keepEditing);
    function keepEditing() {
      if (!going.savingAll) {
        going.leaving = null;
        render();
      }
    }
    saveBar.appendChild(saveBarText);
    saveBar.appendChild(saveBarActs);
    var measureBar = window.CommanderSaveBar.keepRoom(main, saveBar);
    window.CommanderSaveBar.onRefresh(function () {
      var focused = document.activeElement;
      drawSaveBar();
      keepBarFocus(focused);
    });
    function keepBarFocus(focused) {
      if (saveBar.contains(focused) && !focusable(focused)) {
        focusBack(barFrom, barFromKey);
      }
    }
    var barFrom = null;
    var barFromKey = "";
    saveBar.addEventListener("focusin", function (e) {
      if (e.relatedTarget && !e.relatedTarget.closest("dialog, .savebar")) {
        barFrom = e.relatedTarget;
        barFromKey = str(barFrom.getAttribute("data-key"));
      }
    });

    // saveAll saves every editor with changes, in turn, as one batch: Commander
    // reloads or writes to the keyboard once, after the last. The first editor
    // that does not go through stops the way out, and says why in its tab.
    function saveAll() {
      var list = dirtyEditors();
      if (going.savingAll || list.length === 0) {
        return;
      }
      var go = going.leaving;
      var failed = null;
      var quiet = function () {};
      var resting = list.filter(function (e) {
        return !!e.resting;
      });
      going.savingAll = true;
      going.afterSave = going.leaving;
      setAtRest(false);
      render();
      var begun = false;
      var unsent = false;
      call("saveBegin", {}).then(function () {
        begun = true;
      }, quiet).then(function () {
        return list.reduce(function (p, e) {
          return p.then(function () {
            if (failed) {
              return null;
            }
            return e.ed.save().then(function (ok) {
              if (!ok) {
                failed = e;
              }
            }, function () {
              failed = e;
            });
          });
        }, Promise.resolve());
      }).then(function () {
        return call("saveEnd", {}).then(quiet, function () {
          unsent = begun && !o.connectionLost() && failed !== list[0] && list.some(function (e) {
            return !!e.isSent;
          });
        });
      }).then(function () {
        going.savingAll = false;
        going.leaving = null;
        go = o.closingEnd() ? closeWindow : go && going.afterSave;
        if (!failed && resting.some(function (e) { return e.resting(); })) {
          setAtRest(true);
        }
        if (!failed && go) {
          whenSaved(go);
        }
        setUnsent(unsent);
        if (failed && failed.tab) {
          o.setTab(failed.tab);
        }
        if (failed && failed.page) {
          o.setPage(failed.page);
        }
        render();
        if (failed) {
          showErrorLine(failed.panel || failed.ed.node || main);
        }
      });
    }

    // firstShownError is the first error line inside within that is shown, as
    // one in a hidden panel has no place to scroll to: the first one in the
    // page's open tab panel if there is one, else the first one anywhere.
    function firstShownError(within) {
      if (!within || !within.querySelectorAll) {
        return null;
      }
      var shown = Array.prototype.filter.call(within.querySelectorAll(".note.error:not([hidden])"), function (n) {
        return n.getClientRects().length > 0;
      });
      var panel = within.querySelector('[role="tabpanel"]:not([hidden])') || (within.closest ? within.closest('[role="tabpanel"]') : null);
      var inPanel = panel ? shown.filter(function (n) {
        return panel.contains(n);
      }) : [];
      return inPanel[0] || shown[0] || null;
    }

    function shownNotice(within) {
      return within && within.querySelectorAll ? Array.prototype.filter.call(within.querySelectorAll(".mpproblem, .banner"), function (n) {
        return n.getClientRects().length > 0;
      })[0] || null : null;
    }

    // showErrorLine scrolls the first error line of the page that did not save,
    // or without one the notice that says why it can't be used now,
    // into view, clear of the save bar (savebar.js). It holds for every page
    // with a save bar, as they all save through it.
    function showErrorLine(within) {
      var line = firstShownError(within) || shownNotice(within);
      if (!line || !line.scrollIntoView) {
        return;
      }
      measureBar();
      line.scrollIntoView({ block: "nearest" });
    }

    function discardAll() {
      if (going.savingAll) {
        return;
      }
      var go = going.leaving;
      var list = dirtyEditors();
      going.leaving = null;
      list.forEach(function (e) {
        e.ed.discard();
      });
      if (go) {
        go();
        return;
      }
      render();
    }

    function drawSaveBar() {
      var dirty = dirtyEditors().length > 0;
      o.tellClosing(false);
      var asking = !!going.leaving && dirty;
      var state = window.CommanderSaveBar.actions(editors(), undoBtn, dirty, asking, going.savingAll);
      saveBar.hidden = !dirty && !state.says;
      saveBar.classList.toggle("asking", asking);
      var text = state.says || unsavedText(asking);
      if (saveBarText.textContent !== text) {
        saveBarText.textContent = text;
      }
      if (asking || state.says) {
        saveBarText.setAttribute("role", "alert");
      } else {
        saveBarText.removeAttribute("role");
      }
      saveAllBtn.hidden = discardAllBtn.hidden = !dirty;
      keepBtn.hidden = !asking;
      saveAllBtn.textContent = going.savingAll ? "Saving" : "Save";
      window.CommanderSaveBar.busy([saveAllBtn, discardAllBtn, keepBtn, undoBtn], going.savingAll);
    }

    function onTyped() {
      if (going.leaving && !going.savingAll && dirtyEditors().length === 0) {
        going.leaving = null;
      }
      drawSaveBar();
    }

    return {
      bar: saveBar, draw: drawSaveBar, keepFocus: keepBarFocus,
      dirtyEditors: dirtyEditors, onDirtyChange: onDirtyChange, onTyped: onTyped, dropLeaving: dropLeaving,
      whenSaved: whenSaved, closeWindow: closeWindow, saveAll: saveAll, keepEditing: keepEditing,
      savingAll: function () {
        return going.savingAll;
      },
      isClosing: function () {
        return going.leaving === closeWindow;
      },
      forgetLeaving: function () {
        going.leaving = null;
      }
    };
  }

  window.CommanderUnsaved = { create: create };
})();
