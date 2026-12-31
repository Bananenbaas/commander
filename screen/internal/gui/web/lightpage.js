/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var SAYS = {
    nothing: "You haven't set any lighting here yet. Choose an effect to start.",
    fallback: function (name) { return "This profile uses " + name + "'s lighting. Choose an effect to give it its own."; }
  };
  var LABELS = {
    one: "One color", two: "Two colors", rainbow: "Rainbow",
    left: "Left", right: "Right", up: "Up", down: "Down",
    clockwise: "Clockwise", counterclockwise: "Counterclockwise"
  };

  function create(el, kit, page) {
    function label(field, text) {
      var lab = el("label", "label-caps", text);
      lab.htmlFor = page.id + "-" + field;
      lab.id = lab.htmlFor + "-label";
      return lab;
    }

    function range(light, field, min, max, suffix) {
      var made = kit.slider(page.id + ":" + field, page.id + "-" + field + "-label", min, max, light[field], function (v) {
        return (v === null ? light[field] : v) + suffix;
      }, page.locked(), function (v) {
        page.edit(field, v);
      });
      made.input.addEventListener("input", function () {
        page.preview(field, Number(made.input.value));
      });
      window.CommanderCrop.holdRedraws(made.input);
      return made;
    }

    function choices(light, field, options, title) {
      var group = el("div", "seg");
      var head = el("span", "label-caps", title);
      head.id = page.id + "-" + field + "-label";
      group.setAttribute("role", "group");
      group.setAttribute("aria-labelledby", head.id);
      options.forEach(function (value) {
        var b = el("button", "", LABELS[value]);
        b.type = "button";
        b.disabled = page.locked();
        b.setAttribute("data-key", page.id + ":" + field + ":" + value);
        b.setAttribute("aria-pressed", String(value === light[field]));
        b.addEventListener("click", function () {
          page.edit(field, value);
        });
        group.appendChild(b);
      });
      return kit.field(head, group);
    }

    function color(light, field, title) {
      var input = el("input", "lcolor");
      input.type = "color";
      input.id = page.id + "-" + field;
      input.disabled = page.locked();
      input.value = light[field];
      input.setAttribute("data-key", page.id + ":" + field);
      input.setAttribute("aria-label", title);
      input.addEventListener("change", function () {
        page.edit(field, input.value.toUpperCase());
      });
      return input;
    }

    function brightness(light) {
      var made = range(light, "brightness", 1, 100, "%");
      var row = el("div", "row lrange-row");
      row.append(made.input, made.value);
      return kit.field(label("brightness", "Brightness"), row);
    }

    function settings(light, can, has) {
      var box = kit.card("", page.effects[light.effect]);
      var controls = el("div", "lctl");
      if (can.kinds) {
        controls.appendChild(choices(light, "kind", can.kinds, "Colors"));
      }
      if (light.color) {
        var colors = el("div", "lcolors");
        colors.appendChild(color(light, "color", light.color2 ? "First color" : "Color"));
        if (light.color2) {
          colors.appendChild(color(light, "color2", "Second color"));
        }
        controls.appendChild(can.kinds ? colors : kit.field(label("color", light.color2 ? "Colors" : "Color"), colors));
      }
      if (has && has.brightness) {
        controls.appendChild(brightness(light));
      }
      if (can.speed) {
        var speed = range(light, "speed", 1, 5, "");
        var row = el("div", "row lrange-row");
        row.append(el("span", "muted", "Slow"), speed.input, el("span", "muted", "Fast"));
        controls.appendChild(kit.field(label("speed", "Speed"), row));
      }
      if (can.directions) {
        controls.appendChild(choices(light, "direction", can.directions, "Direction"));
      }
      box.appendChild(controls);
      return box;
    }

    function removeButton() {
      var remove = el("button", "bsmall danger", "Remove lighting");
      remove.type = "button";
      remove.disabled = page.locked();
      remove.setAttribute("data-key", page.id + ":remove");
      remove.addEventListener("click", function () {
        page.edit("effect", "");
      });
      return remove;
    }

    function colorOf(light) {
      var isKept = !!light && (light.effect === "color" || light.effect === "off");
      return isKept && light.color || page.first;
    }

    function effects(light, line, has) {
      var box = kit.card("", "Effect");
      var tiles = el("div", "ltiles");
      box.firstChild.id = page.id + "-effect";
      tiles.setAttribute("role", "group");
      tiles.setAttribute("aria-labelledby", box.firstChild.id);
      Object.keys(page.effects).forEach(function (effect) {
        var tile = kit.tile({
          key: page.id + ":effect:" + effect, name: page.effects[effect], effect: effect,
          color: colorOf(light),
          on: !!light && light.effect === effect, off: page.locked(),
          onPick: function () {
            if (!light || light.effect !== effect) {
              page.edit("effect", effect);
            }
          }
        });
        if (page.bars[effect]) {
          tile.lastChild.style.background = page.bars[effect];
        }
        tiles.appendChild(tile);
      });
      box.appendChild(tiles);
      if (!light) {
        box.appendChild(el("p", "note", line));
      } else if (has.remove) {
        var row = el("div", "lremove");
        row.appendChild(removeButton());
        box.appendChild(row);
      }
      return box;
    }

    return { label: label, range: range, settings: settings, effects: effects, removeButton: removeButton };
  }

  window.CommanderLightPage = { create: create, SAYS: SAYS };
})();