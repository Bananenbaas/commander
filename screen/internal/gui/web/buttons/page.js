/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var DOES = ["action", "confirm", "mode", "state"];

  function pageRow(el, device, words, grid, turnTo) {
    if (device.pages.length < 2) {
      return null;
    }
    var row = el("div", "bpages");
    var label = el("span", "label-caps", words.page);
    label.setAttribute("aria-hidden", "true");
    row.setAttribute("role", "group");
    row.setAttribute("aria-label", words.pages);
    row.appendChild(label);
    var show = window.CommanderFields.pages({ row: row, key: "bpage", pages: device.pages, name: words.pageNumber, onPick: turnTo });
    return {
      node: row,
      draw: function () {
        show(grid.page());
      }
    };
  }

  function fill(node, inside) {
    inside.forEach(function (n) {
      node.appendChild(n);
    });
  }

  function say(n, text) {
    if (n.textContent !== text) {
      n.textContent = text;
    }
    n.hidden = !text;
  }

  function showPicture(img, src) {
    img.hidden = !src;
    if (src && img.getAttribute("src") !== src) {
      img.src = src;
    }
  }

  function errorsOf(list, notDrawn) {
    function said(at) {
      return list.filter(function (e) {
        return (DOES.indexOf(e.field) >= 0) === at;
      }).map(function (e) {
        return e.message;
      });
    }
    return { shows: (notDrawn ? [notDrawn] : []).concat(said(false)), does: said(true) };
  }

  function show(line) {
    if (line) {
      line.scrollIntoView({ block: "nearest" });
    }
  }

  function largeView(el, pictures) {
    var node = el("div", "blarge");
    var picture = el("img");
    var together = window.CommanderButtonTogether.create(el);
    node.setAttribute("aria-hidden", "true");
    picture.alt = "";
    node.appendChild(picture);
    node.appendChild(together.node);
    return {
      node: node,
      draw: function (buttons) {
        var many = buttons.length > 1;
        var drawn = buttons.length === 1 ? pictures.large(buttons[0]) : { src: "", error: "" };
        node.classList.toggle("none", !buttons.length);
        showPicture(picture, drawn.src);
        together.node.hidden = !many;
        together.draw(many ? buttons.map(function (button) {
          return pictures.get(button);
        }) : []);
        return drawn.error;
      }
    };
  }

  function followKeys(node, isFree, grid) {
    node.addEventListener("keydown", function (e) {
      if (e.repeat && e.key === "Enter") {
        e.preventDefault();
      }
    });
    document.addEventListener("keydown", function (e) {
      var isAll = e.ctrlKey && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "a";
      var isBack = e.key === "Escape" && grid.places().length > 1;
      if (e.defaultPrevented || !isAll && !isBack || !isFree() || document.querySelector("dialog[open]") ||
        e.target !== document.body && !node.contains(e.target) || e.target.closest("input, textarea, select, [contenteditable]")) {
        return;
      }
      e.preventDefault();
      grid[isAll ? "every" : "back"]();
    });
  }

  function newLines(store, lines, isFree) {
    var left = "";
    var isLeftNew = false;
    var isErrorNew = false;
    var warned = false;

    function look() {
      if (left !== store.left()) {
        left = store.left();
        isLeftNew = !!left;
      }
      if ((isLeftNew || isErrorNew) && isFree() && (isErrorNew || !lines.saved.hidden)) {
        show(lines.saved);
        show(isErrorNew ? lines.error : null);
        isLeftNew = isLeftNew && lines.saved.hidden;
        isErrorNew = false;
      }
      if (!store.outside()) {
        warned = false;
      } else if (!warned && isFree()) {
        warned = true;
        show(lines.outside);
      }
    }

    return {
      look: look,
      failed: function () {
        isErrorNew = true;
        look();
      }
    };
  }

  function actionsOf(el, words, place, remove) {
    var node = el("div", "bactions");
    [["copy", words.copyTo], ["move", words.moveTo]].forEach(function (how) {
      var button = window.CommanderFields.small({ key: "button:" + how[0], text: how[1], onClick: function () {
        place(how[0]);
      } });
      button.setAttribute("aria-haspopup", "dialog");
      node.appendChild(button);
    });
    node.appendChild(window.CommanderFields.small({ key: "button:delete", text: words.remove, sign: "bin", danger: true, onClick: remove }));
    return {
      node: node,
      draw: function (count) {
        node.hidden = !count;
      }
    };
  }

  function selectionOf(store, grid) {
    function places() {
      return grid.places().map(function (position) {
        return { page: grid.page(), position: position };
      });
    }

    function buttons() {
      return places().map(function (at) {
        return store.at(at.page, at.position);
      }).filter(Boolean);
    }

    return {
      places: places, buttons: buttons,
      areStill: function (was) {
        var now = buttons();
        return now.length === was.length && now.every(function (button, i) {
          return window.CommanderButtonDraft.sameButton(button, was[i]);
        });
      }
    };
  }

  function arrivalsOf(store, grid) {
    var waiting = null;
    return {
      wait: function (at) {
        waiting = at && at.positions.length > 1 && grid.page() === at.page ? at : null;
      },
      look: function () {
        var at = waiting;
        var said = store.said();
        if (at && store.saved()) {
          waiting = null;
          grid.group(at.positions, at.position);
          store.say(said);
        }
      }
    };
  }

  function dirtyNotice(api, store) {
    var wasDirty = false;
    var lastBar = "false ";
    function tellDirty() {
      var dirty = store.dirty();
      var bar = [store.canUndo(), store.said()].join(" ");
      if (bar !== lastBar) {
        lastBar = bar;
        window.CommanderSaveBar.refresh();
      }
      if (dirty !== wasDirty) {
        wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
    }

    return tellDirty;
  }

  function create(api) {
    var el = api.el;
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var several = window.CommanderButtonWords.several;
    var S = window.CommanderButtonSizes;
    var D = window.CommanderButtonDraft;
    var store = window.CommanderButtonStore.create(api);
    var pictures = window.CommanderButtonPictures.create(api);
    var grid = window.CommanderButtonGrid.create(api, store, pictures);
    var selection = selectionOf(store, grid);
    var chosen = selection.buttons;
    var cards = window.CommanderButtonCards.create(api);
    var popup = window.CommanderButtonPopup.create(api, store, pictures);
    var goals = window.CommanderButtonPlace.create(api, store, pictures, { grid: grid, goTo: goTo, failed: placingFailed });

    var node = el("div", "bpage");
    var problem = el("p", "note error");
    var set = el("div", "bset");
    var board = el("div", "bboard");
    var large = largeView(el, pictures);
    var selected = el("p", "note bselected");
    var picked = el("div", "bpicked");
    var beside = el("div", "bpicked-side");
    var commands = window.CommanderButtonCommands.create(grid, store, selection, isFree, sendTo);
    var actions = actionsOf(el, words, sendTo, commands.remove);
    var notes = el("div", "bnote");
    var lines = {
      outside: el("p", "note error warm"), error: el("p", "note error"), saved: el("p", "note bsaid"),
      device: el("p", "note"), select: el("p", "note"), hint: el("p", "note")
    };
    var count = el("span", "bcount");
    var pages = pageRow(el, device, words, grid, turnTo);
    selected.setAttribute("role", "status");
    selected.setAttribute("aria-atomic", "true");
    board.appendChild(grid.node);
    if (pages) {
      board.appendChild(pages.node);
    }
    large.node.addEventListener("click", function () {
      if (chosen().length) {
        change(1);
      }
    });
    fill(beside, [actions.node, selected]);
    fill(picked, [large.node, beside]);
    fill(set, [board, picked, cards.node]);
    notes.setAttribute("aria-live", "polite");
    Object.keys(lines).forEach(function (name) {
      notes.appendChild(lines[name]);
    });
    fill(node, [problem, set, notes]);
    node.style.setProperty("--columns", String(device.columns));
    var view = null;
    var waits = false;
    var tellDirty = dirtyNotice(api, store);
    var asked = 0;
    var arrivals = arrivalsOf(store, grid);
    var news = newLines(store, lines, isFree);
    var watch = new ResizeObserver(size);
    var notDrawn = "";
    var followValues = window.CommanderLiveValues.follow({ api: api, pictures: pictures, shown: withAValue, changed: function () {
      drawNews();
      popup.drawn();
    } });

    function size() {
      var now = node.closest(".main");
      if (!now) {
        return;
      }
      if (view !== now) {
        view = now;
        watch.disconnect();
        watch.observe(view);
        watch.observe(node);
      }
      S.apply(node, S.measure({
        columns: device.columns, rows: device.rows, ratio: device.ratio, pages: device.pages.length,
        room: node.clientWidth, height: view.clientHeight,
        top: node.getBoundingClientRect().top - view.getBoundingClientRect().top + view.scrollTop
      }));
      news.look();
    }

    function sizeSoon() {
      if (!waits) {
        waits = true;
        Promise.resolve().then(function () {
          waits = false;
          size();
        });
      }
    }

    function change(step, back) {
      whenPlaced(function () {
        open(step, back);
      }, selection.places());
    }

    function sendTo(how) {
      whenPlaced(function () {
        goals.open(how);
      });
    }

    function whenPlaced(then, all) {
      var placed = (all || [null]).map(store.placed).filter(Boolean)[0];
      var buttons = chosen();
      var profile = store.profile();
      asked += 1;
      var mine = asked;
      if (!placed) {
        then();
        return;
      }
      placed.then(function (went) {
        if (mine === asked && node.getClientRects().length && (went || store.profile() === profile) && selection.areStill(buttons)) {
          whenPlaced(then, all);
        }
      });
    }

    function stepsFrom(step) {
      var button = chosen()[0];
      if (!button || step === 1 && !button.steps.length && !button.state) {
        return [1, 2, 3];
      }
      return step === 3 ? [3] : [1, 2];
    }

    function open(step, back) {
      var all = selection.places();
      var buttons = chosen();
      if (buttons.length < 2 || buttons.some(D.hasLook)) {
        popup.open({
          steps: all.length > 1 ? [2] : stepsFrom(step), step: all.length > 1 ? 2 : step, places: all, back: back || "place:" + grid.here(), onClose: closed
        });
      }
    }

    function closed(problemAt) {
      if (goTo(problemAt)) {
        grid.focus();
        show(cards.node.querySelector(".error"));
      }
      draw();
    }

    function goTo(at) {
      var found = !!at && device.pages.indexOf(at.page) >= 0;
      if (found) {
        grid.choose(at.page, at.position);
      }
      return found;
    }

    function placingFailed() {
      news.failed();
    }

    function isFree() {
      return !popup.isOpen() && node.getClientRects().length > 0 && !node.querySelector(".dragging");
    }

    function withAValue() {
      return document.visibilityState !== "visible" || set.hidden ? [] : !isFree() ? popup.values() : store.list().filter(function (button) {
        return button.page === grid.page() && !!button.plugin;
      });
    }

    function turnTo(page) {
      if (page !== grid.page()) {
        grid.choose(page, 0);
      }
    }

    function drawNotes(saved) {
      var shown = !set.hidden;
      say(lines.outside, store.outside());
      say(lines.error, store.error());
      say(lines.saved, shown ? store.notes().join("\n") : "");
      say(lines.device, shown && device.line ? device.line(saved, store.profile()) : "");
      say(lines.select, !shown ? "" : grid.places().length > 1 ? several.back : several.how);
      say(lines.hint, !shown ? "" : grid.places().length > 1 ? several.drag(grid.places().length) : words.dragging);
    }

    function saveWaiting() {
      return store.save().then(function (ok) {
        goTo(ok ? null : store.firstError());
        return ok;
      });
    }

    function drawPictures() {
      grid.draw();
      return large.draw(chosen());
    }

    function drawNews() {
      if (set.hidden || drawPictures() !== notDrawn) {
        draw();
      } else {
        goals.refresh();
      }
    }

    function draw() {
      sizeSoon();
      tellDirty();
      var saved = store.saved();
      var failed = store.problem();
      say(problem, failed);
      set.hidden = !saved || !!failed;
      drawNotes(saved);
      say(count, saved && device.count ? " \u00b7 " + device.count(saved) : "");
      if (set.hidden) {
        return;
      }
      var buttons = chosen();
      var many = buttons.length > 1;
      followValues();
      notDrawn = drawPictures();
      if (pages) {
        pages.draw();
      }
      actions.draw(buttons.length);
      window.CommanderFields.setText(selected, many ? several.selected(buttons.length) : "");
      goals.refresh();
      cards.draw(buttons, errorsOf(many ? [] : store.errorsAt(grid.page(), grid.position()), notDrawn));
    }

    store.onChange(function (fresh) {
      commands.close();
      if (store.problem()) {
        goals.close();
        if (!popup.saving()) {
          popup.away();
        }
      }
      if (fresh) {
        pictures.again();
        cards.again();
      }
      arrivals.look();
      draw();
    });
    followKeys(node, isFree, grid);
    node.addEventListener("dragend", news.look);
    pictures.onDrawn(drawNews);
    grid.onChoose(function () {
      commands.close();
      arrivals.wait(null);
      store.say("");
      draw();
    });
    grid.onOpen(change);
    grid.onFailed(placingFailed);
    cards.onChange(change);
    store.onLand(function (at, turn) {
      if (turn) {
        grid.choose(at.page, at.position);
      }
      arrivals.wait(at);
      arrivals.look();
      grid.land(at);
    });
    draw();

    return {
      node: node,
      count: count,
      popup: popup,
      show: function (profile) {
        if (profile !== store.profile()) {
          popup.away();
        }
        if (store.show(profile)) {
          grid.choose(device.pages[0], 0);
        } else {
          draw();
        }
      },
      renumber: commands.renumber,
      refresh: function () {
        pictures.retry();
        goals.retry();
        store.refresh();
      },
      dirty: store.dirty,
      buttonBar: function () {
        return { node: node, undo: store.canUndo() ? commands.undo : null, says: store.said() };
      },
      save: function () {
        return popup.changed() ? popup.save().then(function (ok) {
          return ok && saveWaiting();
        }) : saveWaiting();
      },
      discard: function () {
        popup.leave();
        store.discard();
      },
      dropOn: function (n, profile) {
        grid.dropOn(n, profile);
      },
      putAway: function () {
        commands.close();
        goals.close();
      },
      stopRecording: function () {
        commands.close();
        goals.close();
        popup.away();
        if (grid.places().length > 1) {
          grid.back();
        }
      }
    };
  }

  window.CommanderButtonPage = {
    create: create
  };
})();
