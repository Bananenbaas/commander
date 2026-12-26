/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var ID = ":mixed";

  function lead(ctx, o) {
    var button = ctx.fields.tile({ key: o.key + ":mixed", id: ID, name: ctx.words.several.mixed, words: true, node: o.node, onPick: function () {
      ctx.edit(o.field, function (work) {
        work[o.field] = undefined;
      });
    } });
    var isShown = false;
    button.classList.add("bmixed");
    return {
      node: button,
      refresh: function () {
        var is = !!ctx.mixed(o.field);
        if (is !== isShown) {
          isShown = is;
          o.put(is ? [button] : []);
        }
      }
    };
  }

  window.CommanderMixed = { ID: ID, lead: lead };
})();