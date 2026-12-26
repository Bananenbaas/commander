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

  function create(api) {
    var el = api.el;
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var S = window.CommanderButtonSizes;
    var D = window.CommanderButtonDraft;
    var store = window.CommanderButtonStore.create(api);
    var pictures = window.CommanderButtonPictures.create(api);
    var grid = window.CommanderButtonGrid.create(api, store, pictures);
    var cards = window.CommanderButtonCards.create(api);
    var popup = window.CommanderButtonPopup.create(api, store, pictures);
    var goals = window.CommanderButtonPlace.create(api, store, pictures, { grid: grid, goTo: goTo, failed: placingFailed });

    var node = el("div", "bpage");
    var problem = el("p", "note error");
    var set = el("div", "bset");
    var board = el("div", "bboard");
    var large = el("div", "blarge");
    var picture = el("img");
    var picked = el("div", "bpicked");
    var actions = el("div", "bactions");
    var notes = el("div", "bnote");
    var lines = {
      outside: el("p", "note error warm"), error: el("p", "note error"), saved: el("p", "note bsaid"),
      device: el("p", "note"), hint: el("p", "note")
    };
    var count = el("span", "bcount");
    var pages = pageRow(el, device, words, grid, turnTo);
    large.setAttribute("aria-hidden", "true");
    picture.alt = "";
    large.appendChild(picture);
    board.appendChild(grid.node);
    if (pages) {
      board.appendChild(pages.node);
    }
    [["copy", words.copyTo], ["move", words.moveTo]].forEach(function (how) {
      var button = window.CommanderFields.small({ key: "button:" + how[0], text: how[1], onClick: function () {
        whenPlaced(function () {
          goals.open(how[0]);
        });
      } });
      button.setAttribute("aria-haspopup", "dialog");
      actions.appendChild(button);
    });
    actions.appendChild(window.CommanderFields.small({ key: "button:delete", text: words.remove, sign: "bin", danger: true, onClick: deleteChosen }));
    large.addEventListener("click", function () {
      if (chosen()) {
        change(1);
      }
    });
    picked.appendChild(large);
    picked.appendChild(actions);
    [board, picked, cards.node].forEach(function (n) {
      set.appendChild(n);
    });
    notes.setAttribute("aria-live", "polite");
    Object.keys(lines).forEach(function (name) {
      notes.appendChild(lines[name]);
    });
    [problem, set, notes].forEach(function (n) {
      node.appendChild(n);
    });
    node.style.setProperty("--columns", String(device.columns));
    var view = null;
    var waits = false;
    var wasDirty = false;
    var asked = 0;
    var news = newLines(store, lines, isFree);
    var watch = new ResizeObserver(size);
    var notDrawn = "";
    var followValues = window.CommanderLiveValues.follow({ api: api, pictures: pictures, shown: withAValue, changed: drawNews });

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

    function chosen() {
      return store.at(grid.page(), grid.position());
    }

    function change(step, back) {
      whenPlaced(function () {
        open(step, back);
      }, { page: grid.page(), position: grid.position() });
    }

    function whenPlaced(then, at) {
      var placed = store.placed(at);
      var button = chosen();
      var profile = store.profile();
      asked += 1;
      var mine = asked;
      if (!placed) {
        then();
        return;
      }
      placed.then(function (went) {
        if (mine === asked && node.getClientRects().length && (went || store.profile() === profile) && D.sameButton(button, chosen())) {
          whenPlaced(then, at);
        }
      });
    }

    function stepsFrom(step) {
      var button = chosen();
      if (!button || step === 1 && !button.steps.length && !button.state) {
        return [1, 2, 3];
      }
      return step === 3 ? [3] : [1, 2];
    }

    function open(step, back) {
      popup.open({
        steps: stepsFrom(step), step: step, place: { page: grid.page(), position: grid.position() },
        back: back || "place:" + grid.position(), onClose: closed
      });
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
      return document.visibilityState !== "visible" || set.hidden || !isFree() ? [] : store.list().filter(function (button) {
        return button.page === grid.page() && !!button.plugin;
      });
    }

    function deleteChosen() {
      store.remove({ page: grid.page(), position: grid.position() });
      grid.focus();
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
      say(lines.hint, shown ? words.dragging : "");
    }

    function tellDirty() {
      var dirty = store.dirty();
      if (dirty !== wasDirty) {
        wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
    }

    function saveWaiting() {
      return store.save().then(function (ok) {
        goTo(ok ? null : store.firstError());
        return ok;
      });
    }

    function drawPictures() {
      var button = chosen();
      var drawn = button ? pictures.large(button) : { src: "", error: "" };
      grid.draw();
      showPicture(picture, drawn.src);
      return drawn.error;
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
      var button = chosen();
      followValues();
      notDrawn = drawPictures();
      if (pages) {
        pages.draw();
      }
      large.classList.toggle("none", !button);
      actions.hidden = !button;
      goals.refresh();
      cards.draw(button, errorsOf(store.errorsAt(grid.page(), grid.position()), notDrawn));
    }

    store.onChange(function (fresh) {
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
      draw();
    });
    node.addEventListener("keydown", function (e) {
      if (e.repeat && e.key === "Enter") {
        e.preventDefault();
      }
    });
    node.addEventListener("dragend", news.look);
    pictures.onDrawn(drawNews);
    grid.onChoose(draw);
    grid.onOpen(change);
    grid.onFailed(placingFailed);
    cards.onChange(change);
    store.onLand(function (at, turn) {
      if (turn) {
        grid.choose(at.page, at.position);
      }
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
      refresh: function () {
        pictures.retry();
        goals.retry();
        store.refresh();
      },
      dirty: store.dirty,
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
      putAway: goals.close,
      stopRecording: function () {
        goals.close();
        popup.away();
      }
    };
  }

  window.CommanderButtonPage = {
    create: create
  };
})();