/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function look(effect, color) {
    var pic = window.CommanderMousePic;
    if (effect === "cycle" && pic) {
      return pic.cycleLook();
    }
    if (effect === "color") {
      return color || "";
    }
    if (effect === "breathing") {
      return "linear-gradient(90deg, transparent, " + (color || "#FFFFFF") + ")";
    }
    return "";
  }

  function create(el) {
    function card(cls, title) {
      var box = el("div", "lsec" + (cls ? " " + cls : ""));
      box.appendChild(el("h2", "label-caps", title));
      return box;
    }

    function field() {
      var box = el("div", "lfld");
      for (var i = 0; i < arguments.length; i++) {
        box.appendChild(arguments[i]);
      }
      return box;
    }

    function slider(key, labelId, min, max, value, say, off, onSet) {
      var input = el("input", "brange");
      input.type = "range";
      input.id = key.replace(/:/g, "-");
      input.min = String(min);
      input.max = String(max);
      input.step = "1";
      input.value = String(value);
      input.disabled = off;
      input.setAttribute("data-key", key);
      input.setAttribute("aria-labelledby", labelId);
      var shown = el("span", "lrange-val", say(null));
      input.setAttribute("aria-valuetext", say(null));
      input.addEventListener("input", function () {
        var text = say(input.value);
        if (shown.textContent !== text) {
          shown.textContent = text;
        }
        input.setAttribute("aria-valuetext", text);
      });
      input.addEventListener("change", function () {
        onSet(Number(input.value));
      });
      return { input: input, value: shown };
    }

    function dot(color, cycle) {
      var d = el("span", "ldot");
      if (cycle && window.CommanderMousePic) {
        d.style.background = look("cycle", "");
      } else {
        d.style.backgroundColor = /^#[0-9A-F]{6}$/i.test(color) ? color : "transparent";
      }
      var box = el("span", "ldots");
      box.appendChild(d);
      return box;
    }

    function words(text) {
      var n = el("span", "lpart-text", text);
      n.title = text;
      return n;
    }

    function sign(kind) {
      var box = el("span", "ldots");
      if (window.CommanderMousePic) {
        box.appendChild(window.CommanderMousePic.icon(kind));
      }
      return box;
    }

    function sumLine(mark, text) {
      var row = el("span", "mprow");
      row.appendChild(mark);
      row.appendChild(words(text));
      return row;
    }

    function lamp(z, name, speed, brightness) {
      var list = el("span", "mplist");
      list.appendChild(sumLine(dot(z.color, z.effect === "cycle"), name));
      if (speed) {
        list.appendChild(sumLine(sign("speed"), speed));
      }
      if (brightness) {
        list.appendChild(sumLine(sign("brightness"), brightness));
      }
      return [list];
    }

    function part(p) {
      var row = el("div", "lpart" + (p.on ? " on" : "") + (p.cls ? " " + p.cls : ""));
      var pick = el(p.onPick ? "button" : "div", "lpart-name");
      if (p.onPick) {
        pick.type = "button";
        pick.disabled = !!p.off;
        pick.setAttribute("data-key", p.key);
        pick.setAttribute("aria-pressed", p.on ? "true" : "false");
        pick.addEventListener("click", p.onPick);
      }
      var name = el("span", "lpart-title", p.title);
      name.id = p.id;
      if (p.clip) {
        name.title = p.title;
      }
      var line = el("span", "lpart-sum");
      p.sum.forEach(function (n) {
        line.appendChild(n);
      });
      pick.appendChild(name);
      row.appendChild(pick);
      if (p.help) {
        var asks = el("div", "lpart-asks");
        asks.appendChild(line);
        asks.appendChild(p.help);
        row.appendChild(asks);
        pick.title = p.clip ? p.title + "\n" + line.textContent : line.textContent;
        if (p.clip) {
          line.id = p.id + "-sum";
          pick.setAttribute("aria-describedby", line.id);
        }
      } else {
        pick.appendChild(line);
      }
      return row;
    }

    function tile(t) {
      var b = el("button", "ltile" + (t.on ? " on" : ""));
      b.type = "button";
      b.setAttribute("data-key", t.key);
      b.setAttribute("aria-pressed", t.on ? "true" : "false");
      b.disabled = t.off;
      var bar = el("span", "ltile-bar");
      bar.style.background = look(t.effect, t.color);
      var name = el("span", "ltile-name", t.name);
      name.title = t.name;
      b.appendChild(name);
      b.appendChild(bar);
      b.addEventListener("click", t.onPick);
      return b;
    }

    return { lamp: lamp, card: card, field: field, slider: slider, dot: dot, words: words, part: part, tile: tile };
  }

  window.CommanderLightParts = { create: create };
})();
