/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(el) {
    var node = el("div", "btogether");
    var tiles = [];

    function tile() {
      var picture = el("img");
      var box = el("span");
      picture.alt = "";
      picture.draggable = false;
      box.appendChild(picture);
      node.appendChild(box);
      return { node: box, picture: picture };
    }

    return {
      node: node,
      draw: function (drawn) {
        while (tiles.length < drawn.length) {
          tiles.push(tile());
        }
        tiles.splice(drawn.length).forEach(function (t) {
          t.node.remove();
        });
        node.style.setProperty("--across", String(Math.ceil(Math.sqrt(drawn.length))));
        tiles.forEach(function (t, i) {
          var src = drawn[i] && drawn[i].src || "";
          t.picture.hidden = !src;
          if (src && t.picture.getAttribute("src") !== src) {
            t.picture.src = src;
          }
        });
      }
    };
  }

  window.CommanderButtonTogether = { create: create };
})();