/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var P = window.CommanderButtonParts;
  var AT_ONCE = 20;
  var own = [];

  function listed(v) {
    return Array.isArray(v) ? v : [];
  }

  function pathIn(res) {
    if (!res || typeof res.path !== "string" || !res.path) {
      throw new Error(W.page.noReason);
    }
    return res.path;
  }

  function stemOf(path) {
    return String(path).split(/[\\/]/).pop().replace(/\.png$/i, "").toLowerCase();
  }

  function setPicture(node, png) {
    var value = png ? "url(" + JSON.stringify(png) + ")" : "";
    if (node.style.getPropertyValue("--icon") !== value) {
      node.style.setProperty("--icon", value);
    }
  }

  function picture(png) {
    var node = document.createElement("span");
    node.className = "bglyph";
    node.setAttribute("aria-hidden", "true");
    setPicture(node, png);
    return node;
  }

  function pluginPictures(api, failed, tell) {
    var pngs = {};
    var line = Promise.resolve();

    function ask(plugin, entries) {
      return function () {
        return api.call("plugins", { icons: { plugin: plugin, kind: "symbol", ids: entries.map(function (e) {
          return e.args.id;
        }) } }).then(function (res) {
          var icons = res && res.icons || {};
          entries.forEach(function (e) {
            pngs[e.id] = Object.prototype.hasOwnProperty.call(icons, e.args.id) ? icons[e.args.id] : null;
          });
        }).then(tell, function (err) {
          entries.forEach(function (e) {
            pngs[e.id] = null;
          });
          failed(err);
        });
      };
    }

    return {
      of: function (id) {
        return pngs[id];
      },
      want: function (entries) {
        var by = Object.create(null);
        entries.forEach(function (e) {
          if (e.plugin && pngs[e.id] === undefined) {
            pngs[e.id] = "";
            by[e.plugin] = (by[e.plugin] || []).concat(e);
          }
        });
        Object.keys(by).forEach(function (plugin) {
          for (var at = 0; at < by[plugin].length; at += AT_ONCE) {
            line = line.then(ask(plugin, by[plugin].slice(at, at + AT_ONCE)));
          }
        });
      }
    };
  }

  function create(api) {
    var files = {};
    var errors = Object.create(null);
    var of = {};
    var taken = {};
    var asked = {};
    var round = 0;
    var problem = "";
    var told = [];
    var pngs = pluginPictures(api, failed, tell);

    function tell() {
      told.forEach(function (fn) {
        fn();
      });
    }

    function failed(err) {
      problem = api.plainError(W.looks.noIcons, err);
      tell();
    }

    function load(path) {
      if (asked[path] === round || !path && own.length) {
        return;
      }
      var mine = round;
      asked[path] = mine;
      api.call("symbols", path ? { used: [path] } : {}).then(function (res) {
        if (!res || !Array.isArray(res.symbols)) {
          throw new Error(W.page.noReason);
        }
        if (mine !== round) {
          return;
        }
        own = res.symbols;
        if (path) {
          var reason = res.errors && res.errors[path];
          errors[path] = reason ? api.plainError(W.shows.noFile, reason) : "";
          files[path] = res.files && res.files[path] || "";
          of[path] = res.of && res.of[path] || "";
        }
        tell();
      }).then(null, failed);
    }

    function commanders() {
      return own.map(function (s) {
        return { id: s.id, name: s.name, png: s.png, plugin: "", call: "useSymbol", args: { id: s.id } };
      });
    }

    function plugins() {
      return listed(typeof api.plugins === "function" ? api.plugins() : []).map(function (p) {
        var seen = Object.create(null);
        return {
          id: p.id, name: p.name || p.id,
          entries: listed(p.values).concat(listed(p.actions), listed(p.signals)).filter(function (e) {
            var isNew = e.symbol === true && !seen[e.id];
            seen[e.id] = seen[e.id] || isNew;
            return isNew;
          }).map(function (e) {
            var id = p.id + "/" + e.id;
            return { id: id, name: e.name || e.id, png: pngs.of(id), plugin: p.id, call: "importPicture", args: { plugin: p.id, id: e.id, kind: "symbol" } };
          }).filter(function (e) {
            return e.png !== null;
          })
        };
      }).filter(function (p) {
        return p.entries.length;
      });
    }

    function ofPlugin(path) {
      var stem = stemOf(path);
      var all = [].concat.apply([], plugins().map(function (p) {
        return p.entries;
      }));
      return [stem, stem.replace(/-\d+$/, "")].map(function (name) {
        return all.filter(function (e) {
          return (e.plugin + "-" + e.args.id).toLowerCase() === name;
        })[0];
      }).filter(Boolean)[0] || null;
    }

    function entryOf(path) {
      var id = taken[path] || of[path];
      var known = id ? commanders().filter(function (e) {
        return e.id === id;
      })[0] : null;
      return known || ofPlugin(path) || {
        id: "own", name: window.CommanderButtonCards.plainName(path), png: files[path] || "", plugin: "", path: path
      };
    }

    function use(ctx, entry, path, after) {
      if (entry && entry.call) {
        taken[path] = entry.id;
      }
      problem = "";
      ctx.edit("symbol", function (w) {
        window.CommanderButtonWork.setSymbol(w, path);
        w.by.symbol = "user";
      });
      if (after) {
        after();
      }
    }

    return {
      load: load, commanders: commanders, plugins: plugins, entryOf: entryOf, want: pngs.want,
      picture: function (path) {
        return files[path] || "";
      },
      errorOf: function (path) {
        return errors[path] || "";
      },
      problem: function () {
        return problem;
      },
      again: function () {
        round += 1;
      },
      onNews: function (fn) {
        told.push(fn);
      },
      take: function (ctx, entry, after) {
        var isLast = ctx.turns.next("symbol");
        if (!entry.call) {
          use(ctx, entry, entry.path, after);
          return;
        }
        var undo = claim(ctx.work);
        ctx.wait("symbol", api.call(entry.call, entry.args).then(function (res) {
          var path = pathIn(res);
          if (isLast()) {
            use(ctx, entry, path, after);
          }
        }, function (err) {
          if (!isLast()) {
            return "";
          }
          undo();
          return api.plainError(W.shows.noFile, err);
        }));
      },
      takeFile: function (ctx, after, done) {
        fromFile(ctx, {
          field: "symbol", dialog: "__pickPicture", call: "importPicture", args: { kind: "symbol" }, lead: W.shows.noFile, done: done, claim: claim,
          use: function (path) {
            use(ctx, null, path, after);
          }
        });
      }
    };
  }

  function claim(work) {
    var was = work.by.symbol;
    work.by.symbol = "user";
    return function () {
      work.by.symbol = was;
    };
  }

  function isOf(path, plugin, id) {
    var stem = stemOf(path);
    var name = (plugin + "-" + id).toLowerCase();
    return stem === name || stem.replace(/-\d+$/, "") === name;
  }

  function bring(ctx, work, by, icon) {
    var last = work.brought;
    if (work.by.symbol === "user" || work.by.symbol === "kept" || last && last.of === icon.of && work.by.symbol === by) {
      return;
    }
    var isLast = ctx.turns.next("symbol");
    var mine = { of: icon.of, path: icon.id ? work.symbol : "" };
    work.by.symbol = by;
    work.brought = mine;
    if (!icon.id) {
      return;
    }
    ctx.wait("symbol", ctx.api.call("importPicture", { plugin: icon.plugin, id: icon.id, kind: "symbol" }).then(function (res) {
      var path = pathIn(res);
      if (isLast()) {
        ctx.edit("symbol", function () {
          mine.path = path;
        });
      }
    }).then(null, function (err) {
      if (!isLast()) {
        return "";
      }
      ctx.edit("symbol", function () {
        mine.path = "";
      });
      return ctx.api.plainError(W.menu.iconsNotRead(icon.source), err);
    }));
  }

  function fromFile(ctx, o) {
    ctx.edit(o.field, function () {});
    var isFree = ctx.turns.now(o.field);
    ctx.wait(o.field, ctx.api.call(o.dialog).then(function (res) {
      var path = res && typeof res.path === "string" ? res.path : "";
      if (!path || !isFree()) {
        return "";
      }
      var isLast = ctx.turns.next(o.field);
      var undo = o.claim ? o.claim(ctx.work) : function () {};
      return ctx.api.call(o.call, Object.assign({ path: path }, o.args)).then(function (got) {
        var taken = pathIn(got);
        if (isLast()) {
          o.use(taken);
        }
      }, function (err) {
        if (!isLast()) {
          return "";
        }
        undo();
        return o.says || ctx.api.plainError(o.lead, err);
      });
    }, function (err) {
      return ctx.api.plainError(W.shows.noDialog, err);
    }).then(function (text) {
      o.done();
      return text;
    }, function (err) {
      o.done();
      throw err;
    }));
  }

  function row(ctx, label, key, onPick) {
    var F = ctx.fields;
    var tiles = F.tiles({ arrows: "move" });
    var field = F.row(label, tiles.node);
    var made = {};
    var now = {};

    function tileOf(entry) {
      var look = entry.id + " " + entry.name;
      if (!made[look]) {
        var sign = entry.id === "none" ? null : picture("");
        made[look] = { sign: sign, node: F.tile({ key: key + entry.id, id: entry.id, name: entry.name, node: sign, words: !sign, onPick: function (id) {
          onPick(now[id]);
        } }) };
      }
      now[entry.id] = entry;
      if (made[look].sign) {
        setPicture(made[look].sign, entry.png);
      }
      return made[look].node;
    }

    function focus() {
      var on = tiles.node.querySelector("[aria-pressed='true']");
      if (on) {
        on.focus();
      }
      return !!on;
    }

    return {
      node: field.node, say: field.say,
      draw: function (entries, chosen, last) {
        var held = tiles.node.contains(document.activeElement);
        window.CommanderCommon.replaceKeeping(tiles.node, entries.map(tileOf).concat(last || []));
        tiles.set(chosen);
        if (held && !tiles.node.contains(document.activeElement)) {
          focus();
        }
      },
      focus: focus
    };
  }

  function none() {
    return { id: "none", name: W.shows.none, png: "", path: "" };
  }

  function createPart(ctx, source, left) {
    var words = ctx.words.looks;
    var node = ctx.api.el("div", "bstyle bglyphs");
    var file = ctx.fields.small({ key: "pop:icon:file", text: words.fromFile, onClick: fromAFile });
    var main = row(ctx, words.icon, "pop:all:", pick);
    var groups = Object.create(null);
    var busy = false;
    var ended = false;
    var said = "";
    node.appendChild(file);
    node.appendChild(main.node);
    source.onNews(function () {
      if (!ended) {
        draw();
      }
    });

    function leave() {
      if (!ended && !node.closest("[inert]")) {
        ctx.up();
        left();
      }
    }

    function pick(entry) {
      source.take(ctx, entry, leave);
    }

    function fromAFile() {
      if (busy) {
        return;
      }
      busy = true;
      drawFile();
      source.takeFile(ctx, leave, function () {
        busy = false;
        drawFile();
      });
    }

    function drawFile() {
      ctx.fields.setText(file.firstElementChild, busy ? ctx.words.shows.choosing : words.fromFile);
      file.setAttribute("aria-disabled", busy ? "true" : "false");
    }

    function draw() {
      var path = ctx.work.symbol;
      var chosen = path ? source.entryOf(path) : none();
      source.load(path);
      main.draw([none()].concat(chosen.id === "own" ? chosen : [], source.commanders()), chosen.id);
      source.plugins().forEach(function (p) {
        if (!groups[p.id]) {
          groups[p.id] = row(ctx, p.name, "pop:all:", pick);
          node.appendChild(groups[p.id].node);
        }
        source.want(p.entries);
        groups[p.id].draw(p.entries, chosen.id);
      });
      main.say(said || source.problem());
    }

    return {
      node: node,
      refresh: function () {
        said = ctx.errors("symbol");
        draw();
      },
      focus: function () {
        [main].concat(Object.keys(groups).map(function (id) {
          return groups[id];
        })).some(function (r) {
          return r.focus();
        });
      },
      end: function () {
        ended = true;
      }
    };
  }

  window.CommanderButtonIcons = { create: create, picture: picture, row: row, none: none, fromFile: fromFile, bring: bring, isOf: isOf };
  P.icons = { create: createPart };
})();
