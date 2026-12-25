/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(api) {
    var el = api.el;
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var S = window.CommanderButtonSizes;
    var store = window.CommanderButtonStore.create(api);
    var pictures = window.CommanderButtonPictures.create(api);
    var grid = window.CommanderButtonGrid.create(api, store, pictures);
    var cards = window.CommanderButtonCards.create(api);

    var node = el("div", "bpage");
    var problem = el("p", "note error");
    var set = el("div", "bset");
    var board = el("div", "bboard");
    var large = el("div", "blarge");
    var picture = el("img");
    var note = el("p", "note bnote");
    var count = el("span", "bcount");
    var pages = pageRow();
    large.setAttribute("aria-hidden", "true");
    picture.alt = "";
    large.appendChild(picture);
    board.appendChild(grid.node);
    if (pages) {
      board.appendChild(pages.node);
    }
    [board, large, cards.node, note].forEach(function (n) {
      set.appendChild(n);
    });
    node.appendChild(problem);
    node.appendChild(set);
    node.style.setProperty("--columns", String(device.columns));
    var view = null;
    var waits = false;
    var watch = new ResizeObserver(size);

    function size() {
      var now = node.closest(".main");
      if (!now) {
        return;
      }
      if (view !== now) {
        view = now;
        watch.disconnect();
        watch.observe(view);
      }
      S.apply(node, S.measure({
        columns: device.columns, rows: device.rows, ratio: device.ratio, pages: device.pages.length,
        room: node.clientWidth, height: view.clientHeight,
        top: node.getBoundingClientRect().top - view.getBoundingClientRect().top + view.scrollTop
      }));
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

    function pageRow() {
      if (device.pages.length < 2) {
        return null;
      }
      var row = el("div", "bpages");
      var label = el("span", "label-caps", words.page);
      label.setAttribute("aria-hidden", "true");
      row.setAttribute("role", "group");
      row.setAttribute("aria-label", words.pages);
      row.appendChild(label);
      var chips = device.pages.map(function (n) {
        var chip = el("button", "chip");
        chip.type = "button";
        chip.appendChild(el("span", "name", n));
        chip.setAttribute("data-key", "bpage:" + n);
        chip.setAttribute("aria-label", words.pageNumber(n));
        chip.addEventListener("click", function () {
          turnTo(n);
        });
        row.appendChild(chip);
        return chip;
      });
      var settle = window.CommanderFields.rove(row, function (chip) {
        turnTo(device.pages[chips.indexOf(chip)]);
      });
      return {
        node: row,
        draw: function () {
          chips.forEach(function (chip, i) {
            chip.setAttribute("aria-pressed", device.pages[i] === grid.page() ? "true" : "false");
          });
          settle();
        }
      };
    }

    function turnTo(page) {
      if (page !== grid.page()) {
        grid.choose(page, 0);
      }
    }

    function say(n, text) {
      if (n.textContent !== text) {
        n.textContent = text;
      }
      n.hidden = !text;
    }

    function draw() {
      sizeSoon();
      var saved = store.saved();
      var failed = store.problem();
      say(problem, failed);
      set.hidden = !saved || !!failed;
      say(count, saved && device.count ? " \u00b7 " + device.count(saved) : "");
      if (set.hidden) {
        return;
      }
      var button = store.at(grid.page(), grid.position());
      var drawn = button ? pictures.get(button) : null;
      var src = drawn && drawn.src ? drawn.src : "";
      grid.draw();
      if (pages) {
        pages.draw();
      }
      large.classList.toggle("none", !button);
      picture.hidden = !src;
      if (src && picture.getAttribute("src") !== src) {
        picture.src = src;
      }
      cards.draw(button, { shows: drawn && drawn.error ? [drawn.error] : [] });
      say(note, device.line ? device.line(saved, store.profile()) : "");
    }

    store.onChange(function (fresh) {
      if (fresh) {
        pictures.again();
      }
      draw();
    });
    pictures.onDrawn(draw);
    grid.onChoose(draw);
    draw();

    return {
      node: node,
      count: count,
      show: function (profile) {
        if (store.show(profile)) {
          grid.choose(device.pages[0], 0);
        } else {
          draw();
        }
      },
      refresh: store.refresh,
      dirty: function () {
        return false;
      },
      save: function () {
        return Promise.resolve(true);
      },
      discard: function () {},
      drop: function () {},
      dropOn: function () {},
      stopRecording: function () {}
    };
  }

  window.CommanderButtonPage = {
    create: create,
    chipsAbove: true,
    logic: window.CommanderButtons ? window.CommanderButtons.logic : null
  };
})();