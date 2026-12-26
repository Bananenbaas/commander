/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var GAP = 3;
  var EDGE = 20;
  var TIMES = 3;
  var HIGHEST = 150;

  function placesOf(device, page) {
    var out = [];
    for (var position = 0; position < device.columns * device.rows; position++) {
      if (D.hasPlace(device, page, position)) {
        out.push(position);
      }
    }
    return out;
  }

  function create(ctx) {
    var el = ctx.api.el;
    var device = ctx.device;
    var node = el("button", "bloupe");
    var view = el("span", "bloupe-view");
    var open = false;
    node.type = "button";
    node.setAttribute("data-key", "pop:device");
    node.setAttribute("aria-label", ctx.words.picture.larger);
    view.setAttribute("aria-hidden", "true");
    view.style.setProperty("--columns", String(device.columns));
    node.appendChild(view);
    var places = placesOf(device, ctx.place.page).map(function (position) {
      var place = el("span", "bloupe-place");
      var picture = el("img");
      picture.alt = "";
      picture.draggable = false;
      place.classList.toggle("here", position === ctx.place.position);
      place.appendChild(picture);
      view.appendChild(place);
      return { position: position, node: place, picture: picture };
    });
    node.addEventListener("mousedown", function (e) {
      e.preventDefault();
    });
    node.addEventListener("click", function () {
      grow(!open);
    });
    node.addEventListener("blur", shrink);
    view.addEventListener("mouseleave", shrink);
    grow(false);

    function shrink() {
      grow(false);
    }

    function grow(large) {
      open = large;
      node.classList.toggle("large", open);
      node.setAttribute("aria-expanded", open ? "true" : "false");
    }

    function measure() {
      var dialog = node.closest("dialog").getBoundingClientRect();
      var side = node.parentNode.getBoundingClientRect();
      var mid = node.parentNode.parentNode.getBoundingClientRect();
      var stage = node.previousElementSibling.getBoundingClientRect();
      var at = node.getBoundingClientRect();
      var below = at.top >= stage.bottom;
      var high = below ? Math.min(HIGHEST, mid.bottom - EDGE - at.top) : stage.height;
      var across = side.right - at.left;
      var wide = Math.floor(10 * Math.min((across - GAP * (device.columns - 1)) / device.columns,
        (high - GAP * (device.rows - 1)) / device.rows / device.ratio)) / 10;
      var width = device.columns * wide + GAP * (device.columns - 1);
      var height = device.rows * wide * device.ratio + GAP * (device.rows - 1);
      var room = below ? at.top + height - mid.top : mid.bottom - at.top;
      var times = Math.min(TIMES, (dialog.width - 2 * EDGE - 2) / width, (room - EDGE) / height);
      node.classList.toggle("below", below);
      [["--m", wide + "px"], ["--mh", wide * device.ratio + "px"], ["--z", String(times)],
        ["--tx", Math.min(0, dialog.right - EDGE - 1 - at.left - width * times) + "px"]].forEach(function (v) {
        node.style.setProperty(v[0], v[1]);
      });
    }

    function draw() {
      var list = ctx.list();
      places.forEach(function (p) {
        var here = p.position === ctx.place.position;
        var button = here ? ctx.button() : D.find(list, ctx.place.page, p.position);
        var drawn = here ? ctx.preview() : button ? ctx.pictures.get(button) : { src: "" };
        p.node.classList.toggle("empty", !button);
        if (!drawn) {
          return;
        }
        p.picture.hidden = !drawn.src;
        if (drawn.src && p.picture.getAttribute("src") !== drawn.src) {
          p.picture.src = drawn.src;
        }
      });
    }

    return {
      node: node,
      refresh: function () {
        measure();
        draw();
      },
      closeFirst: function () {
        if (!open) {
          return false;
        }
        shrink();
        return true;
      }
    };
  }

  window.CommanderButtonLoupe = { create: create };
})();
