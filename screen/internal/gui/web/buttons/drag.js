/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(el, grid, store, picked, view) {
    var targets = [];
    var count = el("span", "bdrag-count");
    count.setAttribute("aria-hidden", "true");

    function mark(positions) {
      targets.forEach(function (button, i) {
        button.classList.toggle("drop", positions.indexOf(i) >= 0);
      });
    }

    function end() {
      store.letGo();
      count.remove();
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
      positions.forEach(function (i) {
        targets[i].classList.add("dragging");
      });
      if (positions.length > 1) {
        count.textContent = String(positions.length);
        grid.appendChild(count);
        e.dataTransfer.setDragImage(count, -12, -12);
      }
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
