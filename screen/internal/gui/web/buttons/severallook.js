/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var F = window.CommanderFields;
  var P = window.CommanderButtonParts;
  var MIXED = window.CommanderMixed.ID;

  function flipOf(ctx, field, key, text) {
    var says = ctx.api.el("span", "bmixed-word", ctx.words.several.mixed);
    var one = F.flip({ key: key, text: text, onFlip: function () {
      var now = ctx.read(field);
      ctx.edit(field, function (work) {
        work[field] = now === MIXED ? true : now ? false : ctx.mixed(field) ? undefined : true;
      });
    } });
    one.node.setAttribute("role", "checkbox");
    one.node.appendChild(says);
    return {
      node: one.node,
      refresh: function () {
        var now = ctx.read(field);
        one.node.hidden = !ctx.uses(field);
        says.hidden = now !== MIXED;
        one.set(now === MIXED ? "mixed" : now);
      }
    };
  }

  function flips(ctx) {
    var node = ctx.api.el("div", "bflips");
    var keeps = ctx.api.el("p", "note bkeeps");
    var all = [flipOf(ctx, "asText", "pop:as-text", ctx.words.looks.asText), flipOf(ctx, "frame", "pop:frame", ctx.words.looks.frame)];
    keeps.setAttribute("role", "status");
    all.concat({ node: keeps }).forEach(function (one) {
      node.appendChild(one.node);
    });
    return {
      node: node,
      refresh: function () {
        node.hidden = !ctx.uses("frame");
        all.forEach(function (one) {
          one.refresh();
        });
        F.setText(keeps, ctx.words.several.keepText(ctx.keepText()));
      },
      focus: function () {
        var first = all.filter(function (one) {
          return !one.node.hidden;
        })[0];
        if (first) {
          first.node.focus();
        }
      },
      end: function () {}
    };
  }

  function look(ctx) {
    var node = ctx.api.el("div", "bstyle");
    var words = ctx.words.looks;
    var Rows = window.CommanderLookRows;
    var ink = Rows.color(ctx, { label: words.textColor, key: "pop:text-color", field: "titleColor", paints: Rows.inks() });
    var rows = [
      ["symbolSize", window.CommanderIconSize.create(ctx)],
      ["color", Rows.color(ctx, { label: words.color, key: "pop:color", field: "color", paints: window.CommanderButtonDraft.paints() })],
      ["titleColor", ink],
      ["font", Rows.font(ctx)]
    ];
    rows.forEach(function (row) {
      node.appendChild(row[1].node);
    });
    return {
      node: node,
      refresh: function () {
        rows.forEach(function (row) {
          row[1].node.hidden = !ctx.uses(row[0]);
          if (!row[1].node.hidden) {
            row[1].refresh();
          }
        });
      },
      focus: ink.focus,
      end: function () {}
    };
  }

  function ends(ctx) {
    var node = ctx.api.el("div", "bends");
    [ctx.words.several.keepOwn].concat(ctx.hasPictures ? ctx.words.several.onlyPictures : []).forEach(function (text) {
      node.appendChild(ctx.api.el("p", "note", text));
    });
    return { node: node, refresh: function () {}, focus: function () {}, end: function () {} };
  }

  P.flipsOfAll = { create: flips };
  P.lookOfAll = { create: look };
  P.ends = { create: ends };
})();