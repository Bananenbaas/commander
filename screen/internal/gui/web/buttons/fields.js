/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var TIP_GAP = 8;
  var FIELDS = "input, select, textarea";
  var made = 0;
  var tip = null;
  var tipOf = null;

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) {
      n.className = cls;
    }
    n.textContent = text === undefined ? "" : String(text);
    return n;
  }

  function newId() {
    made += 1;
    return "bfield-" + made;
  }

  function button(key, cls, text) {
    var n = el("button", cls, text);
    n.type = "button";
    n.setAttribute("data-key", key);
    return n;
  }

  function put(parent, nodes) {
    nodes.forEach(function (n) {
      parent.appendChild(n);
    });
    return parent;
  }

  function setValue(input, value) {
    value = String(value);
    if (input.value !== value) {
      input.value = value;
    }
  }

  function neighbor(all, at, key) {
    var from = all[at].getBoundingClientRect();
    var rows = all.some(function (b) {
      return Math.abs(b.getBoundingClientRect().top - from.top) > 1;
    });
    var by = key === "ArrowLeft" || key === "ArrowUp" ? -1 : 1;
    if (!rows || key === "ArrowLeft" || key === "ArrowRight") {
      return all[(at + by + all.length) % all.length];
    }
    function far(b) {
      var r = b.getBoundingClientRect();
      return Math.abs(r.top - from.top) * 10000 + Math.abs(r.left + r.width / 2 - from.left - from.width / 2);
    }
    return all.filter(function (b) {
      return (b.getBoundingClientRect().top - from.top) * by > 1;
    }).sort(function (a, b) {
      return far(a) - far(b);
    })[0] || all[at];
  }

  function rove(row, choose) {
    function choices() {
      return Array.prototype.filter.call(row.querySelectorAll("button"), function (b) {
        return !b.disabled && !b.hidden;
      });
    }

    row.addEventListener("keydown", function (e) {
      var all = choices();
      var at = all.indexOf(document.activeElement);
      if (at < 0 || !/^Arrow/.test(e.key) || e.ctrlKey || e.altKey || e.metaKey) {
        return;
      }
      e.preventDefault();
      var to = neighbor(all, at, e.key);
      if (to !== all[at]) {
        to.focus();
        if (choose) {
          choose(to);
        }
      }
    });

    function stop(at) {
      var all = choices();
      var on = all.indexOf(at) >= 0 ? at : all.filter(function (b) {
        return b.getAttribute("aria-pressed") === "true";
      })[0] || all[0];
      all.forEach(function (b) {
        b.tabIndex = b === on ? 0 : -1;
      });
    }

    row.addEventListener("focusin", function (e) {
      stop(e.target);
    });
    row.addEventListener("focusout", function (e) {
      if (!row.contains(e.relatedTarget)) {
        stop(null);
      }
    });

    return function () {
      stop(document.activeElement);
    };
  }

  function pages(o) {
    var chips = o.pages.map(function (n) {
      var chip = button(o.key + ":" + n, "chip");
      chip.appendChild(el("span", "name", n));
      chip.setAttribute("aria-label", o.name(n));
      chip.addEventListener("click", function () {
        o.onPick(n);
      });
      o.row.appendChild(chip);
      return chip;
    });
    var settle = rove(o.row, function (chip) {
      o.onPick(o.pages[chips.indexOf(chip)]);
    });
    return function (page) {
      chips.forEach(function (chip, i) {
        chip.setAttribute("aria-pressed", o.pages[i] === page ? "true" : "false");
      });
      settle();
    };
  }

  function row(label, content) {
    var control = content.matches(FIELDS) ? content : content.querySelector(FIELDS);
    var node = el("div", "bfield");
    var name = el(control ? "label" : "span", "label-caps", label);
    var error = el("p", "note error");
    error.id = newId();
    error.hidden = true;
    if (control) {
      control.id = control.id || newId();
      name.htmlFor = control.id;
    } else {
      name.id = newId();
      content.setAttribute("role", "group");
      content.setAttribute("aria-labelledby", name.id);
    }
    put(node, [name, content, error]);
    return {
      node: node,
      say: function (text) {
        error.hidden = !text;
        setText(error, text || "");
        [["aria-invalid", "true"], ["aria-describedby", error.id]].forEach(function (a) {
          if (text) {
            (control || content).setAttribute(a[0], a[1]);
          } else {
            (control || content).removeAttribute(a[0]);
          }
        });
      }
    };
  }

  function setText(n, text) {
    if (n.textContent !== text) {
      n.textContent = text;
    }
  }

  function text(o) {
    var input = el(o.lines ? "textarea" : "input", "binput");
    if (o.lines) {
      input.rows = 1;
    } else {
      input.type = "text";
    }
    input.autocomplete = "off";
    input.spellcheck = false;
    input.setAttribute("data-key", o.key);
    input.addEventListener("input", function () {
      o.onInput(input.value);
    });
    return input;
  }

  function list(o) {
    var select = el("select", "binput");
    var shape = "";
    select.setAttribute("data-key", o.key);
    select.addEventListener("change", function () {
      o.onPick(select.value);
    });
    return {
      node: select,
      set: function (options, value) {
        var known = options.some(function (one) {
          return one.id === value;
        });
        var all = known || !value ? options : options.concat([{ id: value, name: value }]);
        if (shape !== JSON.stringify(all)) {
          shape = JSON.stringify(all);
          select.replaceChildren.apply(select, all.map(function (one) {
            var n = el("option", "", one.name);
            n.value = one.id;
            return n;
          }));
        }
        setValue(select, value);
      }
    };
  }

  function slider(o) {
    var node = el("div", "bslide");
    var input = el("input", "brange");
    var says = el("span", "bslide-value");
    input.type = "range";
    ["min", "max", "step"].forEach(function (name) {
      input[name] = String(o[name]);
    });
    input.setAttribute("data-key", o.key);
    function say() {
      setText(says, o.say(Number(input.value)));
      input.setAttribute("aria-valuetext", says.textContent);
    }
    input.addEventListener("input", function () {
      say();
      o.onInput(Number(input.value));
    });
    put(node, [input, says]);
    return {
      node: node,
      set: function (value, least) {
        input.min = String(least || o.min);
        setValue(input, value);
        say();
      }
    };
  }

  function chooser(node, arrows) {
    var settle = rove(node, arrows === "move" ? null : function (to) {
      to.click();
    });
    var chosen;
    function draw() {
      node.querySelectorAll("button[data-choice]").forEach(function (b) {
        b.setAttribute("aria-pressed", b.getAttribute("data-choice") === String(chosen) ? "true" : "false");
      });
      settle();
    }
    return {
      node: node,
      put: function (tiles) {
        node.replaceChildren.apply(node, tiles);
        draw();
      },
      set: function (id) {
        chosen = id;
        draw();
      }
    };
  }

  function choice(o) {
    var out = chooser(el("div", "seg"));
    out.put(o.options.map(function (one) {
      var b = button(o.key + ":" + one.id, "", one.name);
      b.setAttribute("data-choice", one.id);
      b.addEventListener("click", function () {
        o.onPick(one.id);
      });
      return b;
    }));
    return out;
  }

  function tile(o) {
    var b = button(o.key, "btile");
    b.setAttribute("data-choice", o.id);
    if (o.sign) {
      b.appendChild(window.CommanderSigns.sign(o.sign));
    }
    if (o.node) {
      b.appendChild(o.node);
    }
    if (o.words) {
      b.appendChild(el("span", "btile-name", o.name));
    } else {
      named(b, o.name);
    }
    b.addEventListener("click", function () {
      o.onPick(o.id);
    });
    return b;
  }

  function tiles(o) {
    return chooser(el("div", "btiles"), o && o.arrows);
  }

  function small(o) {
    var b = button(o.key, "btn baction" + (o.danger ? " danger" : ""));
    if (o.sign) {
      b.appendChild(window.CommanderSigns.sign(o.sign));
    }
    b.appendChild(el("span", "", o.text));
    b.addEventListener("click", o.onClick);
    return b;
  }

  function closeTip() {
    if (!tip) {
      return false;
    }
    window.removeEventListener("scroll", moveTip, true);
    tip.remove();
    tip = tipOf = null;
    return true;
  }

  function closeTipOf(at) {
    if (tipOf === at) {
      closeTip();
    }
  }

  function placeTip() {
    var from = tipOf.getBoundingClientRect();
    var is = tip.getBoundingClientRect();
    var above = from.top - is.height - TIP_GAP;
    tip.style.left = Math.max(TIP_GAP, Math.min(from.left - TIP_GAP, window.innerWidth - is.width - TIP_GAP)) + "px";
    tip.style.top = (above >= TIP_GAP ? above : from.bottom + TIP_GAP) + "px";
  }

  function moveTip() {
    var at = tipOf.getBoundingClientRect();
    if (tipOf.contains(document.elementFromPoint(at.left + at.width / 2, at.top + at.height / 2))) {
      placeTip();
    } else {
      closeTip();
    }
  }

  function openTip(at, words) {
    closeTip();
    tip = put(el("div", "btip"), [el("span", "", words)]);
    tipOf = at;
    (at.closest("dialog") || document.body).appendChild(tip);
    placeTip();
    window.addEventListener("scroll", moveTip, true);
  }

  function named(b, name) {
    b.setAttribute("aria-label", name);
    b.addEventListener("mouseenter", function () {
      openTip(b, name);
    });
    b.addEventListener("focus", function () {
      if (b.matches(":focus-visible")) {
        openTip(b, name);
      }
    });
    ["mouseleave", "blur"].forEach(function (type) {
      b.addEventListener(type, function () {
        closeTipOf(b);
      });
    });
  }

  function help(o) {
    var node = el("span", "bhelp");
    var b = button(o.key, "bstep-q", "?");
    var words = el("span", "", o.text);
    words.id = newId();
    words.hidden = true;
    b.setAttribute("aria-label", o.name || "?");
    b.setAttribute("aria-describedby", words.id);
    ["mouseenter", "focus", "click"].forEach(function (name) {
      b.addEventListener(name, function () {
        openTip(b, o.text);
      });
    });
    ["mouseleave", "blur"].forEach(function (name) {
      b.addEventListener(name, closeTip);
    });
    b.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && closeTip()) {
        e.preventDefault();
        e.stopPropagation();
      }
    });
    return put(node, [b, words]);
  }

  window.CommanderFields = {
    rove: rove, pages: pages, row: row, text: text, list: list, slider: slider, choice: choice, tile: tile, tiles: tiles, small: small,
    help: help, named: named, closeTip: closeTip, setValue: setValue, setText: setText
  };
  window.CommanderButtonParts = {};
})();
