/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var SHOWN = 6;
  var SIZES = ["small", "medium", "large"];
  var MORE = ":more";

  function iconRow(ctx) {
    var Icons = window.CommanderButtonIcons;
    var words = ctx.words.looks;
    var work = ctx.work;
    var source = Icons.create(ctx.api);
    var icons = Icons.row(ctx, words.icon, "pop:icon:", function (entry) {
      source.take(ctx, entry);
    });
    var more = ctx.fields.small({ key: "pop:icons", text: words.moreIcons, onClick: function () {
      ctx.deeper("icons", function (level) {
        return P.icons.create(level, source, icons.focus);
      }, "pop:icons");
    } });
    var front = null;
    var said = "";
    more.classList.add("bmore");
    source.onNews(draw);

    function offered() {
      var wanted = (work.show === "plugin" ? [work.value.plugin + "/" + work.value.id] : []).concat(work.steps.map(function (step) {
        return typeof step.plugin === "string" ? step.plugin + "/" + step.action : "";
      }));
      var all = [].concat.apply([], source.plugins().map(function (p) {
        return p.entries;
      }));
      return wanted.map(function (id) {
        return all.filter(function (e) {
          return e.id === id;
        })[0];
      }).filter(Boolean);
    }

    function firstOf(entries) {
      var seen = {};
      return entries.filter(function (e) {
        var isNew = !seen[e.id];
        seen[e.id] = true;
        return isNew;
      }).slice(0, SHOWN);
    }

    function has(list, entry) {
      return list.some(function (e) {
        return e.id === entry.id;
      });
    }

    function draw() {
      source.load(work.symbol);
      var chosen = work.symbol ? source.entryOf(work.symbol) : Icons.none();
      var offers = offered();
      var rest = offers.concat(source.commanders());
      var list = firstOf((front ? [source.entryOf(front)] : []).concat(rest));
      if (work.symbol && !has(list, chosen)) {
        front = work.symbol;
        list = firstOf([chosen].concat(rest));
      }
      source.want(offers);
      icons.draw([Icons.none()].concat(list), chosen.id, more);
      icons.say(said || source.problem());
    }

    return {
      node: icons.node, focus: icons.focus,
      refresh: function () {
        said = ctx.errors("symbol");
        draw();
      }
    };
  }

  function colorRow(ctx) {
    var F = ctx.fields;
    var words = ctx.words.looks;
    var C = window.CommanderColors;
    var paints = window.CommanderButtonDraft.paints();
    var tiles = F.tiles({ arrows: "move" });
    var row = F.row(words.color, tiles.node);
    var chips = paints.map(function () {
      return chipOf();
    });
    var own = chipOf();
    var any = F.tile({ key: "pop:color:any", id: "any", name: words.anyColor, node: own, sign: "drop", onPick: function () {
      ctx.deeper("color", P.color.create, "pop:color:any");
    } });
    any.classList.add("bpaint-tile", "bpaint-any");
    tiles.put(paints.map(function (paint, i) {
      var tile = F.tile({ key: "pop:color:" + paint.id, id: paint.id, name: paint.name, node: chips[i], onPick: function () {
        ctx.edit("color", function (w) {
          w.color = paint.value;
        });
      } });
      tile.classList.add("bpaint-tile");
      return tile;
    }).concat(any));

    function chipOf() {
      return ctx.api.el("span", "bpaint");
    }

    return {
      node: row.node,
      refresh: function () {
        var color = (ctx.work.color || paints[0].value).toUpperCase();
        var chosen = paints.filter(function (p) {
          return p.value === color;
        })[0];
        chips.forEach(function (chip, i) {
          C.paint(chip, paints[i].value, true);
        });
        own.hidden = !!chosen;
        if (!chosen) {
          C.paint(own, color, true);
        }
        tiles.set(chosen ? chosen.id : "any");
        row.say(ctx.errors("color"));
      }
    };
  }

  function fontRow(ctx) {
    var F = ctx.fields;
    var words = ctx.words.looks;
    var work = ctx.work;
    var plainName = window.CommanderButtonCards.plainName;
    var sizes = F.choice({ key: "pop:size", onPick: pickSize, options: SIZES.map(function (id) {
      return { id: id, name: "A" };
    }) });
    var fonts = F.list({ key: "pop:font", onPick: pickFont });
    var box = ctx.api.el("div", "bfont");
    var files = [work.kept.font];
    var busy = false;
    sizes.node.setAttribute("role", "group");
    sizes.node.setAttribute("aria-label", words.size);
    sizes.node.querySelectorAll("button").forEach(function (b, i) {
      F.named(b, words[SIZES[i]]);
    });
    box.appendChild(sizes.node);
    box.appendChild(fonts.node);
    var browsing = false;
    fonts.node.addEventListener("keydown", function (e) {
      browsing = !e.altKey && ["Enter", " ", "F4"].indexOf(e.key) < 0;
      if (e.key === "Enter" && fonts.node.value === MORE) {
        e.preventDefault();
        if (!e.repeat) {
          pickFont(MORE);
        }
      }
    });
    ["keyup", "mousedown"].forEach(function (type) {
      fonts.node.addEventListener(type, function () {
        browsing = false;
      });
    });
    fonts.node.addEventListener("blur", function () {
      browsing = false;
      draw();
    });
    var row = F.row(words.font, box);

    function sizeNow() {
      return window.CommanderButtonWork.sizeOf(work) || "medium";
    }

    function pickSize(id) {
      if (id !== sizeNow()) {
        ctx.edit("titleSize", function (w) {
          w.titleSize = id === "medium" ? "" : id;
          w.isSized = true;
          w.isSmaller = false;
        });
      }
    }

    function setFont(font) {
      ctx.edit("font", function (w) {
        w.font = font;
      });
    }

    function pickFont(font) {
      if (font !== MORE) {
        ctx.turns.next("font");
        busy = false;
        setFont(font);
        return;
      }
      if (browsing) {
        return;
      }
      draw();
      if (!busy) {
        busy = true;
        window.CommanderButtonIcons.fromFile(ctx, {
          field: "font", dialog: "__pickFont", call: "importFont", says: words.noFont, use: setFont,
          done: function () {
            busy = false;
          }
        });
      }
    }

    function draw() {
      if (files.indexOf(work.font) < 0) {
        files.push(work.font);
      }
      fonts.set(words.fonts.map(function (name, i) {
        return { id: i ? name : "", name: name };
      }).concat(files.filter(function (font) {
        return font && words.fonts.indexOf(font) < 0;
      }).map(function (font) {
        return { id: font, name: plainName(font) };
      }), { id: MORE, name: words.moreFonts }), work.font === words.fonts[0] ? "" : work.font);
    }

    function sayFont() {
      row.say(ctx.errors("font") || (work.show !== "plugin" && ctx.isCut() ? ctx.words.shows.tooLong : ""));
    }

    return {
      node: row.node, drawn: sayFont,
      refresh: function () {
        sizes.set(sizeNow());
        draw();
        sayFont();
      }
    };
  }

  function create(ctx) {
    var node = ctx.api.el("div", "bstyle");
    var icons = iconRow(ctx);
    var colors = colorRow(ctx);
    var font = fontRow(ctx);
    [icons, colors, font].forEach(function (row) {
      node.appendChild(row.node);
    });

    function shown() {
      var isPicture = ctx.work.show === "picture";
      return (isPicture ? [] : [icons, colors]).concat((isPicture ? ctx.work.over : window.CommanderButtonWork.hasWords(ctx.work)) ? font : []);
    }

    return {
      node: node, drawn: font.drawn,
      refresh: function () {
        var rows = shown();
        [icons, colors, font].forEach(function (row) {
          row.node.hidden = rows.indexOf(row) < 0;
        });
        rows.forEach(function (row) {
          row.refresh();
        });
      },
      focus: function () {
        icons.focus();
      },
      end: function () {}
    };
  }

  P.look = { create: create };
})();
