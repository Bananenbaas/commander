/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(ctx) {
    var F = window.CommanderFields;
    var node = ctx.api.el("div", "bpop-stage");
    var picture = ctx.api.el("img");
    var error = ctx.api.el("p", "note error");
    picture.alt = "";
    picture.draggable = false;
    node.appendChild(picture);
    node.appendChild(error);

    return {
      node: node,
      refresh: function () {
        var drawn = ctx.pictures.get(ctx.button(), true);
        if (!drawn) {
          return;
        }
        F.setText(error, drawn.error || "");
        error.hidden = !drawn.error;
        picture.hidden = !drawn.src;
        if (drawn.src && picture.getAttribute("src") !== drawn.src) {
          picture.src = drawn.src;
        }
      }
    };
  }

  window.CommanderButtonStage = { create: create };
})();