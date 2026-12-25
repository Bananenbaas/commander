/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function places(device) {
    var out = [];
    for (var row = 0; row < device.rows; row++) {
      for (var column = 0; column < device.columns; column++) {
        out.push({ row: row, column: column, position: row * device.columns + column });
      }
    }
    return out;
  }

  function create(api, store, pictures) {
    var el = api.el;
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var D = window.CommanderButtonDraft;
    var node = el("div", "bplaces");
    var page = device.pages[0];
    var chosen = 0;
    var told = [];
    node.setAttribute("role", "group");
    var all = places(device).map(function (at) {
      return makePlace(at);
    });
    all.forEach(function (p) {
      node.appendChild(p.node);
    });

    function makePlace(at) {
      var button = el("button", "bplace");
      var picture = el("img");
      var plus = el("span", "bplus", "+");
      var mark = el("span", "bmark");
      button.type = "button";
      button.setAttribute("data-key", "place:" + at.position);
      picture.alt = "";
      picture.draggable = false;
      plus.setAttribute("aria-hidden", "true");
      [picture, plus, mark].forEach(function (n) {
        button.appendChild(n);
      });
      button.addEventListener("click", function () {
        choose(page, at.position);
      });
      button.addEventListener("keydown", function (e) {
        onArrow(e, at);
      });
      return { at: at, node: button, picture: picture, mark: mark };
    }

    function onArrow(e, at) {
      var by = { ArrowLeft: [0, -1], ArrowRight: [0, 1], ArrowUp: [-1, 0], ArrowDown: [1, 0] }[e.key];
      if (!by) {
        return;
      }
      e.preventDefault();
      var next = all.filter(function (p) {
        return p.at.row === at.row + by[0] && p.at.column === at.column + by[1] && D.hasPlace(device, page, p.at.position);
      })[0];
      if (next) {
        choose(page, next.at.position);
        next.node.focus();
      }
    }

    function choose(onPage, position) {
      page = onPage;
      chosen = position;
      told.forEach(function (fn) {
        fn();
      });
    }

    function drawPlace(p) {
      var position = p.at.position;
      var shown = D.hasPlace(device, page, position);
      var button = shown ? store.at(page, position) : null;
      var drawn = button ? pictures.get(button) : null;
      var src = drawn && drawn.src ? drawn.src : "";
      var error = drawn && drawn.error ? drawn.error : "";
      p.node.hidden = !shown;
      p.node.classList.toggle("empty", !button);
      p.node.classList.toggle("broken", !!error);
      p.node.setAttribute("aria-pressed", position === chosen ? "true" : "false");
      p.node.setAttribute("aria-label", words.place(p.at.row + 1, p.at.column + 1) + ": " +
        (button ? button.title || words.noTitle : words.empty));
      p.node.tabIndex = position === chosen ? 0 : -1;
      p.node.title = error;
      p.picture.hidden = !src;
      if (src && p.picture.getAttribute("src") !== src) {
        p.picture.src = src;
      }
      var mark = error ? "!" : button && !src ? button.title : "";
      if (p.mark.textContent !== mark) {
        p.mark.textContent = mark;
      }
    }

    return {
      node: node,
      page: function () {
        return page;
      },
      position: function () {
        return chosen;
      },
      choose: choose,
      onChoose: function (fn) {
        told.push(fn);
      },
      draw: function () {
        node.setAttribute("aria-label", device.pages.length > 1 ? words.buttonsOn(page) : words.buttons);
        all.forEach(drawPlace);
      }
    };
  }

  window.CommanderButtonGrid = { create: create, places: places };
})();