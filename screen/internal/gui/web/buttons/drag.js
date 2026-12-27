/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var WIDTH = 64;
  var RIGHT = 14;
  var DOWN = 2;

  function picture(el, tile) {
    var drawn = tile.querySelector("img");
    if (drawn.hidden || !drawn.naturalWidth) {
      return el("span", "bcarry-name", tile.querySelector(".bmark").textContent);
    }
    var canvas = el("canvas");
    canvas.width = WIDTH * 2;
    canvas.height = Math.round(canvas.width * tile.clientHeight / tile.clientWidth);
    var scale = Math.min(canvas.width / drawn.naturalWidth, canvas.height / drawn.naturalHeight);
    var width = drawn.naturalWidth * scale;
    var height = drawn.naturalHeight * scale;
    canvas.getContext("2d").drawImage(drawn, (canvas.width - width) / 2, (canvas.height - height) / 2, width, height);
    return canvas;
  }

  function carry(el, tile, count) {
    var node = el("div", "bcarry");
    var stack = el("div", "bcarry-stack");
    var face = el("div", "bcarry-face");
    node.setAttribute("aria-hidden", "true");
    stack.style.setProperty("--wide", WIDTH + "px");
    stack.style.setProperty("--ratio", String(tile.clientWidth / tile.clientHeight));
    for (var i = Math.min(2, count - 1); i > 0; i--) {
      stack.appendChild(el("i", "bcarry-edge")).style.setProperty("--behind", String(i));
    }
    face.appendChild(picture(el, tile));
    stack.appendChild(face);
    stack.appendChild(el("span", "bdrag-count", String(count)));
    node.appendChild(stack);
    return node;
  }

  function create(el, grid, store, picked, view) {
    var targets = [];
    var carried = null;

    function mark(positions) {
      targets.forEach(function (button, i) {
        button.classList.toggle("drop", positions.indexOf(i) >= 0);
      });
    }

    function end() {
      store.letGo();
      if (carried) {
        carried.remove();
        carried = null;
      }
      mark([]);
      targets.forEach(function (button) {
        button.classList.remove("dragging");
      });
    }

    function start(e, position) {
      var positions = picked.places();
      if (positions.indexOf(position) < 0) {
        positions = [position];
      }
      store.grab({ page: view.page(), position: position }, positions);
      e.dataTransfer.effectAllowed = "copyMove";
      e.dataTransfer.setData("text/plain", String(position));
      if (positions.length > 1) {
        carried = grid.appendChild(carry(el, targets[position], positions.length));
        e.dataTransfer.setDragImage(carried, -RIGHT, -DOWN);
      }
      positions.forEach(function (i) {
        targets[i].classList.add("dragging");
      });
    }

    function source(from) {
      return from.map(function (at) {
        return store.at(at.page, at.position);
      });
    }

    function attach(button, position) {
      targets.push(button);
      button.addEventListener("dragstart", function (e) {
        start(e, position);
      });
      button.addEventListener("dragend", end);
      button.addEventListener("dragleave", function (e) {
        if (!button.contains(e.relatedTarget)) {
          mark([]);
        }
      });
      view.takeDrops(button, function (e, from) {
        if (from.position === position && from.page === view.page()) {
          mark([]);
          return "click";
        }
        var mode = e.ctrlKey ? "copy" : "move";
        var list = source(from);
        mark(list.every(Boolean) ? store.plan(mode, view.page(), list, from.position, position).spots : []);
        return mode;
      }, function (mode, at, e) {
        if (mode === "click") {
          view.press(e, position);
          return;
        }
        var spots = store.arrange(mode, view.page(), source(at.group), at.position, position);
        if (!spots) {
          return;
        }
        if (spots.length > 1) {
          picked.group(spots, spots[0]);
        } else if (picked.places().length > 1) {
          picked.one(spots[0]);
        } else if (mode === "move") {
          picked.moved(at.position, position);
        }
        view.tell();
        view.land({ page: view.page(), positions: spots });
      });
    }

    return { attach: attach };
  }

  window.CommanderButtonDrag = { create: create };
})();
