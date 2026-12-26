/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LANDED_MS = 1200;

  function places(device) {
    var out = [];
    for (var row = 0; row < device.rows; row++) {
      for (var column = 0; column < device.columns; column++) {
        out.push({ row: row, column: column, position: row * device.columns + column });
      }
    }
    return out;
  }

  function makeTile(el, key) {
    var button = el("button", "bplace");
    var tile = { node: button, picture: el("img"), mark: el("span", "bmark") };
    var plus = el("span", "bplus", "+");
    button.type = "button";
    button.setAttribute("data-key", key);
    tile.picture.alt = "";
    tile.picture.draggable = false;
    plus.setAttribute("aria-hidden", "true");
    [tile.picture, plus, tile.mark].forEach(function (n) {
      button.appendChild(n);
    });
    return tile;
  }

  function drawTile(tile, at, button, drawn, faults) {
    var words = window.CommanderButtonWords.page;
    var src = drawn && drawn.src ? drawn.src : "";
    var error = drawn && drawn.error ? drawn.error : "";
    var mark = error ? "!" : button && !src ? button.title : "";
    tile.node.classList.toggle("empty", !button);
    tile.node.classList.toggle("broken", !!error);
    tile.node.title = error;
    tile.node.setAttribute("aria-label", words.place(at.row + 1, at.column + 1) + ": " +
      [button ? button.title || words.noTitle : words.empty].concat(faults).join(". "));
    tile.picture.hidden = !src;
    if (src && tile.picture.getAttribute("src") !== src) {
      tile.picture.src = src;
    }
    if (tile.mark.textContent !== mark) {
      tile.mark.textContent = mark;
    }
    return error;
  }

  function create(api, store, pictures) {
    var el = api.el;
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var D = window.CommanderButtonDraft;
    var node = el("div", "bplaces");
    var page = device.pages[0];
    var picked = window.CommanderButtonSelection.create(function (position) {
      return !!store.at(page, position);
    });
    var told = [];
    var opens = function () {};
    var failed = function () {};
    var landed = null;
    node.setAttribute("role", "group");
    node.addEventListener("keydown", function () {
      node.classList.add("keyed");
    });
    node.addEventListener("pointerdown", function () {
      node.classList.remove("keyed");
    });
    var all = places(device).map(function (at) {
      return makePlace(at);
    });
    all.forEach(function (p) {
      node.appendChild(p.node);
    });

    function makePlace(at) {
      var tile = makeTile(el, "place:" + at.position);
      var button = tile.node;
      var flag = el("span", "bflag");
      flag.appendChild(window.CommanderSigns.sign("warning"));
      button.appendChild(flag);
      button.addEventListener("click", function (e) {
        if (e.detail) {
          press(e, at.position);
        } else {
          open(at.position);
        }
      });
      button.addEventListener("keydown", function (e) {
        onKey(e, at);
      });
      makeDraggable(button, at.position);
      return Object.assign(tile, { at: at, flag: flag });
    }

    function makeDraggable(button, position) {
      button.addEventListener("dragstart", function (e) {
        store.grab({ page: page, position: position });
        e.dataTransfer.effectAllowed = "copyMove";
        e.dataTransfer.setData("text/plain", String(position));
        button.classList.add("dragging");
      });
      button.addEventListener("dragend", function () {
        store.letGo();
        button.classList.remove("dragging");
      });
      takeDrops(button, function (e, from) {
        if (D.samePlace(from, { page: page, position: position })) {
          return "click";
        }
        return !e.ctrlKey ? "move" : store.at(page, position) ? "" : "copy";
      }, function (how, from, e) {
        var to = { page: page, position: position };
        if (how === "click") {
          press(e, position);
        } else if (how === "copy") {
          onlyThis(from.position);
          store.copy(from, to);
        } else {
          picked.moved(from.position, position);
          store.move(from, to);
        }
      });
    }

    function onlyThis(position) {
      if (picked.places().length > 1) {
        choose(page, position);
      }
    }

    function takeDrops(n, takes, drop) {
      function how(e) {
        var from = store.grabbed();
        return from ? takes(e, from) : "";
      }
      n.addEventListener("dragover", function (e) {
        var effect = how(e);
        n.classList.toggle("drop", !!effect && effect !== "click");
        if (effect) {
          e.preventDefault();
          e.dataTransfer.dropEffect = effect !== "click" ? effect : e.ctrlKey ? "copy" : "move";
        }
      });
      n.addEventListener("dragleave", function () {
        n.classList.remove("drop");
      });
      n.addEventListener("drop", function (e) {
        var effect = how(e);
        var from = effect === "click" ? store.letGo() : effect ? store.drop(effect) : null;
        n.classList.remove("drop");
        e.preventDefault();
        if (from) {
          drop(effect, from, e);
        } else if (effect) {
          failed();
        }
      });
    }

    function dropOn(n, profile) {
      takeDrops(n, function (e) {
        return profile === store.profile() ? "" : e.ctrlKey ? "copy" : "move";
      }, function (how, from) {
        onlyThis(from.position);
        store.place(how, from, device.id, profile, null).then(function (went) {
          if (!went && store.error()) {
            failed();
          }
        });
      });
    }

    function land(at) {
      if (landed) {
        clearTimeout(landed.timer);
      }
      landed = {
        page: at.page, position: at.position,
        timer: setTimeout(function () {
          landed = null;
          all.forEach(drawPlace);
        }, LANDED_MS)
      };
      all.forEach(drawPlace);
    }

    function press(e, position) {
      if (e.shiftKey) {
        picked.range(position, e.ctrlKey);
      } else if (e.ctrlKey) {
        picked.toggle(position);
      } else {
        picked.one(position);
      }
      tell();
      if (!e.shiftKey && !e.ctrlKey && !store.at(page, position)) {
        opens(1);
      }
    }

    function open(position) {
      if (position !== picked.here()) {
        choose(page, position);
      }
      opens(1);
    }

    function onKey(e, at) {
      if (e.key === " " && e.ctrlKey) {
        e.preventDefault();
        if (!e.repeat) {
          picked.toggle(at.position);
          tell();
        }
        return;
      }
      var by = { ArrowLeft: [0, -1], ArrowRight: [0, 1], ArrowUp: [-1, 0], ArrowDown: [1, 0] }[e.key];
      if (!by) {
        return;
      }
      e.preventDefault();
      var next = all.filter(function (p) {
        return p.at.row === at.row + by[0] && p.at.column === at.column + by[1] && D.hasPlace(device, page, p.at.position);
      })[0];
      if (next) {
        if (e.shiftKey) {
          picked.range(next.at.position, e.ctrlKey);
        } else if (e.ctrlKey) {
          picked.go(next.at.position);
        } else {
          picked.one(next.at.position);
        }
        tell();
        next.node.focus();
      }
    }

    function choose(onPage, position) {
      page = onPage;
      picked.one(position);
      tell();
    }

    function tell() {
      told.forEach(function (fn) {
        fn();
      });
    }

    function drawPlace(p) {
      var chosen = picked.places();
      var position = p.at.position;
      var shown = D.hasPlace(device, page, position);
      var button = shown ? store.at(page, position) : null;
      var faults = button ? store.errorsAt(page, position) : [];
      var error = drawTile(p, p.at, button, button ? pictures.get(button) : null, faults.map(function (e) {
        return e.message;
      }));
      p.node.hidden = !shown;
      p.node.draggable = !!button;
      p.node.classList.toggle("landed", !!landed && landed.page === page && landed.position === position);
      p.node.classList.toggle("flagged", faults.length > 0);
      p.flag.hidden = !faults.length || !!error;
      p.node.setAttribute("aria-pressed", chosen.indexOf(position) >= 0 ? "true" : "false");
      p.node.tabIndex = position === picked.here() ? 0 : -1;
    }

    return {
      node: node,
      page: function () {
        return page;
      },
      position: function () {
        return picked.places()[0];
      },
      places: picked.places,
      here: picked.here,
      choose: choose,
      every: function () {
        picked.every(all.map(function (p) {
          return p.at.position;
        }));
        tell();
      },
      back: function () {
        var isInside = node.contains(document.activeElement);
        picked.back();
        tell();
        if (isInside) {
          all[picked.here()].node.focus();
        }
      },
      focus: function () {
        all[picked.here()].node.focus();
      },
      land: land,
      dropOn: dropOn,
      onChoose: function (fn) {
        told.push(fn);
      },
      onOpen: function (fn) {
        opens = fn;
      },
      onFailed: function (fn) {
        failed = fn;
      },
      draw: function () {
        node.setAttribute("aria-label", device.pages.length > 1 ? words.buttonsOn(page) : words.buttons);
        all.forEach(drawPlace);
      }
    };
  }

  window.CommanderButtonGrid = { create: create, places: places, makeTile: makeTile, drawTile: drawTile };
})();