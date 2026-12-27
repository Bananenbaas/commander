/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var P = window.CommanderButtonParts;
  var SHOWN = 6;
  var SIZES = ["small", "medium", "large"];
  var MORE = ":more";
  var Mixed = window.CommanderMixed;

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
        return e.id === entry.id && e.path === entry.path;
      });
    }

    function draw() {
      source.load(work.symbol);
      var chosen = work.symbol ? source.entryOf(work.symbol) : Icons.none();
      var rest = offered().concat(source.commanders());
      var list = firstOf((front ? [source.entryOf(front)] : []).concat(rest));
      if (work.symbol && !has(list, chosen)) {
        front = work.symbol;
        list = firstOf([chosen].concat(rest));
      }
      source.want(list);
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

  function colorRow(ctx, o) {
    var F = ctx.fields;
    var C = window.CommanderColors;
    var tiles = F.tiles({ arrows: "move" });
    var row = F.row(o.label, tiles.node);
    var chips = o.paints.map(function () {
      return chipOf();
    });
    var own = chipOf();
    var any = F.tile({ key: o.key + ":any", id: "any", name: ctx.words.looks.anyColor, node: own, sign: "drop", onPick: function () {
      ctx.deeper("color", function (level) {
        return P.color.create(level, o.field);
      }, o.key + ":any");
    } });
    any.classList.add("bpaint-tile", "bpaint-any");
    var stripes = ctx.api.el("span", "bstripes");
    var mixed = Mixed.lead(ctx, { field: o.field, key: o.key, node: stripes, put: put });
    var choices = o.paints.map(function (paint, i) {
      var tile = F.tile({ key: o.key + ":" + paint.id, id: paint.id, name: paint.name, node: chips[i], onPick: function () {
        ctx.edit(o.field, function (w) {
          w[o.field] = paint.value;
        });
      } });
      tile.classList.add("bpaint-tile");
      return tile;
    }).concat(any);
    put([]);

    function put(first) {
      tiles.put(first.concat(choices));
      row.node.classList.toggle("bhas-mixed", first.length > 0);
    }

    function drawStripes() {
      stripes.replaceChildren.apply(stripes, (ctx.mixed(o.field) || []).map(function (color) {
        var stripe = ctx.api.el("i");
        C.paint(stripe, color, true);
        return stripe;
      }));
    }

    function chipOf() {
      return ctx.api.el("span", "bpaint");
    }

    return {
      node: row.node,
      focus: function () {
        tiles.node.querySelector("[tabindex='0']").focus();
      },
      refresh: function () {
        var color = ctx.read(o.field);
        var isMixed = color === Mixed.ID;
        mixed.refresh();
        drawStripes();
        var chosen = o.paints.filter(function (p) {
          return p.value === color;
        })[0];
        chips.forEach(function (chip, i) {
          C.paint(chip, o.paints[i].value, true);
        });
        own.hidden = !!chosen || isMixed;
        if (!own.hidden) {
          C.paint(own, color, true);
        }
        tiles.set(isMixed ? Mixed.ID : chosen ? chosen.id : "any");
        row.say(ctx.errors(o.field));
      }
    };
  }

  function inks() {
    var D = window.CommanderButtonDraft;
    return D.paints().map(function (paint) {
      return paint.id === "white" ? Object.assign({}, paint, { value: D.white() }) : paint;
    });
  }

  function fontRow(ctx) {
    var F = ctx.fields;
    var words = ctx.words.looks;
    var plainName = window.CommanderButtonCards.plainName;
    var sizes = F.choice({ key: "pop:size", onPick: pickSize, options: SIZES.map(function (id) {
      return { id: id, name: "A" };
    }) });
    var fonts = F.list({ key: "pop:font", onPick: pickFont });
    var box = ctx.api.el("div", "bfont");
    var files = ctx.fonts();
    var busy = false;
    sizes.node.setAttribute("role", "group");
    sizes.node.setAttribute("aria-label", words.size);
    sizes.node.querySelectorAll("button").forEach(function (b, i) {
      F.named(b, words[SIZES[i]]);
    });
    var choices = Array.from(sizes.node.children);
    var mixed = Mixed.lead(ctx, { field: "titleSize", key: "pop:size", put: function (first) {
      sizes.put(first.concat(choices));
    } });
    mixed.node.classList.remove("btile");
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

    function pickSize(id) {
      if (id !== ctx.read("titleSize")) {
        ctx.edit("titleSize", function (w) {
          w.titleSize = id === "medium" ? "" : id;
          w.isSized = true;
          w.isSmaller = false;
        });
      }
    }

    function setFont(font) {
      ctx.edit("font", function (w) {
        w.font = font === Mixed.ID ? undefined : font;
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
      var now = ctx.read("font");
      if (now !== Mixed.ID && files.indexOf(now) < 0) {
        files.push(now);
      }
      fonts.set((ctx.mixed("font") ? [{ id: Mixed.ID, name: ctx.words.several.mixed }] : []).concat(words.fonts.map(function (name, i) {
        return { id: i ? name : "", name: name };
      }), files.filter(function (font) {
        return font && words.fonts.indexOf(font) < 0;
      }).map(function (font) {
        return { id: font, name: plainName(font) };
      }), { id: MORE, name: words.moreFonts }), now);
    }

    function sayFont() {
      row.say(ctx.errors("font") || (ctx.isTextCut() ? ctx.words.shows.tooLong : ""));
    }

    return {
      node: row.node, drawn: sayFont,
      refresh: function () {
        mixed.refresh();
        sizes.set(ctx.read("titleSize"));
        draw();
        sayFont();
      }
    };
  }

  function create(ctx) {
    var node = ctx.api.el("div", "bstyle");
    var words = ctx.words.looks;
    var work = ctx.work;
    var icons = iconRow(ctx);
    var size = window.CommanderIconSize.create(ctx);
    var colors = colorRow(ctx, { label: words.color, key: "pop:color", field: "color", paints: window.CommanderButtonDraft.paints() });
    var ink = colorRow(ctx, { label: words.textColor, key: "pop:text-color", field: "titleColor", paints: inks() });
    var font = fontRow(ctx);
    var all = [icons, size, colors, ink, font];
    all.forEach(function (row) {
      node.appendChild(row.node);
    });

    function shown() {
      if (work.show === "picture") {
        return work.over ? [ink, font] : [];
      }
      return [icons].concat(work.symbol ? size : [], work.symbol || work.frame ? colors : [], window.CommanderButtonWork.hasWords(work) ? [ink, font] : []);
    }

    return {
      node: node, drawn: font.drawn,
      refresh: function () {
        var rows = shown();
        all.forEach(function (row) {
          row.node.hidden = rows.indexOf(row) < 0;
        });
        rows.forEach(function (row) {
          row.refresh();
        });
      },
      focus: function () {
        (work.show === "picture" ? ink : icons).focus();
      },
      end: function () {}
    };
  }

  P.look = { create: create };
  window.CommanderLookRows = { color: colorRow, font: fontRow, inks: inks };
})();
