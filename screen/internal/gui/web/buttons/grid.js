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

  function create(api, store, pictures) {
    var el = api.el;
    var device = api.device;
    var words = window.CommanderButtonWords.page;
    var D = window.CommanderButtonDraft;
    var node = el("div", "bplaces");
    var page = device.pages[0];
    var chosen = 0;
    var told = [];
    var opens = function () {};
    var dragged = -1;
    var landed = null;
    node.setAttribute("role", "group");
    var all = places(device).map(function (at) {
      return makePlace(at);
    });
    all.forEach(function (p) {
      node.appendChild(p.node);
    });

    function makePlace(at) {
      var button = el("button", "bplace");
      var picture = el("img");
      var plus = el("span", "bplus", "+");
      var mark = el("span", "bmark");
      var flag = el("span", "bflag");
      button.type = "button";
      button.setAttribute("data-key", "place:" + at.position);
      picture.alt = "";
      picture.draggable = false;
      plus.setAttribute("aria-hidden", "true");
      flag.appendChild(window.CommanderSigns.sign("warning"));
      [picture, plus, mark, flag].forEach(function (n) {
        button.appendChild(n);
      });
      button.addEventListener("click", function (e) {
        choose(page, at.position);
        if (!e.detail || !store.at(page, at.position)) {
          opens(1, "place:" + at.position);
        }
      });
      button.addEventListener("keydown", function (e) {
        onArrow(e, at);
      });
      makeDraggable(button, at.position);
      return { at: at, node: button, picture: picture, mark: mark, flag: flag };
    }

    function makeDraggable(button, position) {
      button.addEventListener("dragstart", function (e) {
        dragged = position;
        e.dataTransfer.effectAllowed = "copyMove";
        e.dataTransfer.setData("text/plain", String(position));
        button.classList.add("dragging");
      });
      button.addEventListener("dragend", function () {
        dragged = -1;
        button.classList.remove("dragging");
      });
      takeDrops(button, function (e) {
        if (dragged === position) {
          return "";
        }
        return !e.ctrlKey ? "move" : store.at(page, position) ? "" : "copy";
      }, function (how, from) {
        var to = { page: page, position: position };
        if (how === "copy") {
          store.copy(from, to);
          return;
        }
        chosen = chosen === from.position ? position : chosen === position ? from.position : chosen;
        store.move(from, to);
      });
    }

    function takeDrops(n, takes, drop) {
      function how(e) {
        return dragged >= 0 && store.at(page, dragged) ? takes(e) : "";
      }
      n.addEventListener("dragover", function (e) {
        var effect = how(e);
        n.classList.toggle("drop", !!effect);
        if (effect) {
          e.preventDefault();
          e.dataTransfer.dropEffect = effect;
        }
      });
      n.addEventListener("dragleave", function () {
        n.classList.remove("drop");
      });
      n.addEventListener("drop", function (e) {
        var effect = how(e);
        var from = { page: page, position: dragged };
        n.classList.remove("drop");
        e.preventDefault();
        if (effect) {
          dragged = -1;
          drop(effect, from);
        }
      });
    }

    function dropOn(n, profile) {
      takeDrops(n, function (e) {
        return profile === store.profile() ? "" : e.ctrlKey ? "copy" : "move";
      }, function (how, from) {
        store.place(how, from, device.id, profile, null);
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

    function onArrow(e, at) {
      var by = { ArrowLeft: [0, -1], ArrowRight: [0, 1], ArrowUp: [-1, 0], ArrowDown: [1, 0] }[e.key];
      if (!by) {
        return;
      }
      e.preventDefault();
      var next = all.filter(function (p) {
        return p.at.row === at.row + by[0] && p.at.column === at.column + by[1] && D.hasPlace(device, page, p.at.position);
      })[0];
      if (next) {
        choose(page, next.at.position);
        next.node.focus();
      }
    }

    function choose(onPage, position) {
      page = onPage;
      chosen = position;
      told.forEach(function (fn) {
        fn();
      });
    }

    function drawPlace(p) {
      var position = p.at.position;
      var shown = D.hasPlace(device, page, position);
      var button = shown ? store.at(page, position) : null;
      var drawn = button ? pictures.get(button) : null;
      var src = drawn && drawn.src ? drawn.src : "";
      var error = drawn && drawn.error ? drawn.error : "";
      var faults = button ? store.errorsAt(page, position) : [];
      p.node.hidden = !shown;
      p.node.draggable = !!button;
      p.node.classList.toggle("landed", !!landed && landed.page === page && landed.position === position);
      p.node.classList.toggle("flagged", faults.length > 0);
      p.flag.hidden = !faults.length || !!error;
      p.node.classList.toggle("empty", !button);
      p.node.classList.toggle("broken", !!error);
      p.node.setAttribute("aria-pressed", position === chosen ? "true" : "false");
      p.node.setAttribute("aria-label", words.place(p.at.row + 1, p.at.column + 1) + ": " +
        [button ? button.title || words.noTitle : words.empty].concat(faults.map(function (e) {
          return e.message;
        })).join(". "));
      p.node.tabIndex = position === chosen ? 0 : -1;
      p.node.title = error;
      p.picture.hidden = !src;
      if (src && p.picture.getAttribute("src") !== src) {
        p.picture.src = src;
      }
      var mark = error ? "!" : button && !src ? button.title : "";
      if (p.mark.textContent !== mark) {
        p.mark.textContent = mark;
      }
    }

    return {
      node: node,
      page: function () {
        return page;
      },
      position: function () {
        return chosen;
      },
      choose: choose,
      focus: function () {
        all[chosen].node.focus();
      },
      land: land,
      dropOn: dropOn,
      onChoose: function (fn) {
        told.push(fn);
      },
      onOpen: function (fn) {
        opens = fn;
      },
      draw: function () {
        node.setAttribute("aria-label", device.pages.length > 1 ? words.buttonsOn(page) : words.buttons);
        all.forEach(drawPlace);
      }
    };
  }

  window.CommanderButtonGrid = { create: create, places: places };
})();