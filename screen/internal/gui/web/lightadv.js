/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The advanced view of the Lighting tab: the whole layer stack, top first,
// with on/off, reordering and removing, and the selected layer's settings.
// It is three cards of the tab's dock, in the places of the simple view's
// (docs/design/window-redesign.md): Layers, Effect and the layer's own
// card. Every field is drawn from the effect's settings as lightingInfo
// lists them (the lighting engine's own declarations), so a new effect needs
// no code here. The Lighting tab (lighting.js) holds the draft, the preview
// and the key picker; this view edits the draft's stack through it. Built
// with createElement and textContent only.

(function () {
  var NEW_COLOR = "#00AAFF";
  var SECOND_COLOR = "#FF9A3D";
  var RIPPLE_COLOR = "#FFFFFF"; // the rings' color when neither color nor colors is given

  // The effects' names as the user reads them, the same as in the simple
  // view; any other effect shows its own name with a capital.
  var EFFECT_NAMES = {
    static: "One color", fixed: "Highlight keys", wave: "Wave",
    breathing: "Breathing", ripple: "Ripple", state: "Status light"
  };

  // The order of the effects' tiles; any other effect follows in the
  // engine's order.
  var EFFECT_ORDER = ["static", "fixed", "wave", "breathing", "ripple", "state"];

  // The settings' labels in the simple view's words; any other setting
  // shows its own name with a capital.
  var SETTING_LABELS = { color: "Color", colors: "Colors", toggle: "Key" };

  // The words at the ends of a slider, for the settings that have them.
  var SLIDER_ENDS = { speed: ["Slow", "Fast"], length: ["Short", "Long"] };

  // The accessible name of a color where the label alone says too little.
  var COLOR_NAMES = { state: "Color while the status light is on" };

  // Logic: plain functions, no page involved.
  //
  // The stack is deviceLight's light: {fps, layers}, bottom first, each
  // layer {effect, enabled, keys, leds, settings} with the settings as the
  // file holds them. A layer whose keys were picked on the picture also
  // holds ledsEdited (its leds are the picked LEDs) and orig (its keys and
  // LEDs before the first pick); neither goes to Commander.

  function copy(v) {
    return JSON.parse(JSON.stringify(v));
  }

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  function num(v) {
    return typeof v === "number" && isFinite(v) ? v : 0;
  }

  function capital(s) {
    s = str(s);
    return s.charAt(0).toUpperCase() + s.slice(1);
  }

  function has(map, key) {
    return Object.prototype.hasOwnProperty.call(map, key);
  }

  function effectName(name) {
    return has(EFFECT_NAMES, name) ? EFFECT_NAMES[name] : capital(name);
  }

  // settingLabel is a setting's name as a label.
  function settingLabel(name) {
    return has(SETTING_LABELS, name) ? SETTING_LABELS[name] : capital(str(name).replace(/_/g, " "));
  }

  function layersOf(light) {
    return light && Array.isArray(light.layers) ? light.layers : [];
  }

  function specOf(effects, name) {
    var list = Array.isArray(effects) ? effects : [];
    for (var i = 0; i < list.length; i++) {
      if (list[i] && list[i].name === name) {
        return list[i];
      }
    }
    return null;
  }

  function settingsOf(spec) {
    return spec && Array.isArray(spec.settings) ? spec.settings : [];
  }

  // effectOrder lists the effects in the order of their tiles.
  function effectOrder(effects) {
    var list = (Array.isArray(effects) ? effects : []).filter(function (e) {
      return e && typeof e.name === "string";
    });
    var rank = function (e) {
      var at = EFFECT_ORDER.indexOf(e.name);
      return at < 0 ? EFFECT_ORDER.length + list.indexOf(e) : at;
    };
    return list.slice().sort(function (a, b) {
      return rank(a) - rank(b);
    });
  }

  // displayOrder lists the file's layer indexes (bottom first) as the page
  // shows them: top first.
  function displayOrder(count) {
    var out = [];
    for (var i = count - 1; i >= 0; i--) {
      out.push(i);
    }
    return out;
  }

  // moveLayer moves the layer at index from (bottom first) to index to; a
  // new list.
  function moveLayer(layers, from, to) {
    var out = layers.slice();
    if (from < 0 || from >= out.length || to < 0 || to >= out.length || from === to) {
      return out;
    }
    var moved = out.splice(from, 1)[0];
    out.splice(to, 0, moved);
    return out;
  }

  // parseDuration reads a duration as the file writes it ("4s", "600ms",
  // "1m30s") in seconds; NaN when it is not one.
  var DURATION_UNITS = { ns: 1e-9, us: 1e-6, "µs": 1e-6, "μs": 1e-6, ms: 1e-3, s: 1, m: 60, h: 3600 };
  var DURATION_PART = /^(\d+\.?\d*|\.\d+)(ns|us|µs|μs|ms|s|m|h)/;

  function parseDuration(v) {
    if (typeof v !== "string") {
      return NaN;
    }
    var s = v.trim();
    var sign = 1;
    if (s.charAt(0) === "-" || s.charAt(0) === "+") {
      sign = s.charAt(0) === "-" ? -1 : 1;
      s = s.slice(1);
    }
    if (s === "0") {
      return 0;
    }
    if (!s) {
      return NaN;
    }
    var total = 0;
    while (s) {
      var m = DURATION_PART.exec(s);
      if (!m) {
        return NaN;
      }
      total += parseFloat(m[1]) * DURATION_UNITS[m[2]];
      s = s.slice(m[0].length);
    }
    return sign * total;
  }

  // formatSeconds writes seconds as a duration for the file: 1.5 is "1.5s".
  function formatSeconds(sec) {
    return String(Math.round(sec * 1000) / 1000) + "s";
  }

  function bounded(setting) {
    return !(num(setting.min) === 0 && num(setting.max) === 0);
  }

  // stepFor is a slider's step for a range.
  function stepFor(min, max) {
    var span = max - min;
    if (span <= 2) {
      return 0.01;
    }
    if (span <= 20) {
      return 0.05;
    }
    return 0.1;
  }

  // fieldOf says what the page draws for a setting, from its kind. A range
  // may have words at its ends; a speed that spans a wide range moves on a
  // log scale, as the simple view's does.
  function fieldOf(setting) {
    var min = num(setting.min);
    var max = num(setting.max);
    switch (setting.kind) {
      case "color":
        return { type: "color" };
      case "colors":
        return { type: "colors" };
      case "number":
        if (bounded(setting)) {
          var f = { type: "range", min: min, max: max, step: stepFor(min, max) };
          if (has(SLIDER_ENDS, setting.name)) {
            f.ends = SLIDER_ENDS[setting.name].slice();
          }
          if (setting.name === "speed" && min > 0 && max / min >= 10) {
            f.log = true;
          }
          return f;
        }
        return { type: "number" };
      case "choice":
        return { type: "select", choices: Array.isArray(setting.choices) ? setting.choices.slice() : [] };
      case "duration":
        return bounded(setting) ? { type: "seconds", min: min, max: max } : { type: "seconds" };
      case "chord":
        return { type: "chord" };
      case "name":
        return { type: "text" };
    }
    return { type: "text" };
  }

  // Sliders on a log scale run from 0 to 100.
  function toSlider(f, v) {
    if (!f.log) {
      return Math.min(f.max, Math.max(f.min, v));
    }
    var s = Math.min(f.max, Math.max(f.min, v));
    return Math.round(100 * Math.log(s / f.min) / Math.log(f.max / f.min));
  }

  function fromSlider(f, p) {
    if (!f.log) {
      return Math.round(p * 1000) / 1000;
    }
    var s = f.min * Math.pow(f.max / f.min, Math.min(100, Math.max(0, p)) / 100);
    return Math.round(s * 100) / 100;
  }

  function given(settings, name) {
    return !!settings && Object.prototype.hasOwnProperty.call(settings, name) &&
      settings[name] !== null && settings[name] !== undefined;
  }

  // newLayer is a new layer of an effect, on and everywhere, with a color
  // for each color setting it must have.
  function newLayer(spec) {
    var settings = {};
    settingsOf(spec).forEach(function (st) {
      if (!st.required) {
        return;
      }
      if (st.kind === "color") {
        settings[st.name] = NEW_COLOR;
      } else if (st.kind === "colors") {
        settings[st.name] = [NEW_COLOR, SECOND_COLOR];
      }
    });
    return { effect: str(spec && spec.name), enabled: true, keys: [], leds: [], settings: settings };
  }

  // colorsOf are the colors a layer shows, for its summary and its tile:
  // its colors, or its color, else the effect's defaults.
  function colorsOf(layer, spec) {
    var s = (layer && layer.settings) || {};
    var out = [];
    var pick = function (v) {
      if (Array.isArray(v)) {
        out = v.filter(function (c) {
          return typeof c === "string";
        });
        return true;
      }
      if (typeof v === "string" && v) {
        out = [v];
        return true;
      }
      return false;
    };
    var cols = settingsOf(spec).filter(function (st) {
      return st.kind === "colors" || st.kind === "color";
    });
    var found = cols.some(function (st) {
      return given(s, st.name) && pick(s[st.name]);
    }) || cols.some(function (st) {
      return pick(st.default);
    });
    if (!found && !spec) {
      found = pick(s.colors) || pick(s.color);
    }
    if (!found && layer && layer.effect === "ripple") {
      out = [RIPPLE_COLOR];
    }
    return out;
  }

  // lacksValue says whether a layer misses a value it must have: a setting
  // its effect requires, or keys for an effect that lights only keys.
  function lacksValue(layer, spec) {
    if (!layer || !spec) {
      return false;
    }
    var keys = Array.isArray(layer.keys) ? layer.keys : [];
    if (spec.needsKeys && keys.length === 0) {
      return true;
    }
    return settingsOf(spec).some(function (st) {
      return st.required && !given(layer.settings, st.name);
    });
  }

  function ledSet(list) {
    var out = [];
    (Array.isArray(list) ? list : []).forEach(function (i) {
      if (typeof i === "number" && out.indexOf(i) < 0) {
        out.push(i);
      }
    });
    return out.sort(function (a, b) {
      return a - b;
    });
  }

  function sameSet(a, b) {
    return JSON.stringify(ledSet(a)) === JSON.stringify(ledSet(b));
  }

  // pickLed adds the LED to the layer's keys or takes it out, in place.
  // Picked keys are one name per LED; back at the LEDs the layer started
  // with, it gets its keys as written again.
  function pickLed(layer, i, names) {
    if (!layer.orig) {
      layer.orig = { keys: (layer.keys || []).slice(), leds: ledSet(layer.leds) };
    }
    var set = ledSet(layer.leds);
    var at = set.indexOf(i);
    if (at >= 0) {
      set.splice(at, 1);
    } else {
      set.push(i);
    }
    layer.leds = ledSet(set);
    if (sameSet(layer.leds, layer.orig.leds)) {
      layer.keys = layer.orig.keys.slice();
      delete layer.ledsEdited;
    } else {
      layer.keys = layer.leds.map(function (n) {
        return names[n] || String(n);
      });
      layer.ledsEdited = true;
    }
    return layer;
  }

  // showEverywhere makes the layer cover the whole keyboard, in place.
  function showEverywhere(layer) {
    if (!layer.orig) {
      layer.orig = { keys: (layer.keys || []).slice(), leds: ledSet(layer.leds) };
    }
    layer.keys = [];
    layer.leds = [];
    delete layer.ledsEdited;
    return layer;
  }

  // payload is the stack as saveDeviceLight and lightFrames take it: the
  // values as received or edited, leds only for a layer picked on the
  // picture.
  function payload(light) {
    return {
      fps: typeof light.fps === "number" ? light.fps : 0,
      layers: layersOf(light).map(function (l) {
        var settings = {};
        Object.keys(l.settings || {}).forEach(function (k) {
          if (given(l.settings, k)) {
            settings[k] = l.settings[k];
          }
        });
        var out = {
          effect: str(l.effect), enabled: l.enabled !== false,
          keys: (Array.isArray(l.keys) ? l.keys : []).filter(function (k) {
            return typeof k === "string";
          }),
          settings: settings
        };
        if (l.ledsEdited) {
          out.leds = ledSet(l.leds);
        }
        return out;
      })
    };
  }

  // Errors: Commander names a layer by its place in the file (1 for the
  // bottom one, switched-off layers counted, 0 for the lighting as a
  // whole) and a setting ("" for the layer). The page files them as
  // "L<layer>" and "L<layer>.<setting>"; "" holds the rest.

  function layerKey(n) {
    return "L" + n;
  }

  function settingKey(n, setting) {
    return "L" + n + "." + setting;
  }

  // parseKey reads "L<layer>.<setting>" or "L<layer>"; null for others.
  function parseKey(key) {
    var m = /^L(\d+)(?:\.(.*))?$/.exec(str(key));
    return m ? { layer: Number(m[1]), setting: m[2] === undefined ? "" : m[2] } : null;
  }

  function errorsByLayer(list, count) {
    var out = {};
    (Array.isArray(list) ? list : []).forEach(function (e) {
      var n = e && typeof e.layer === "number" ? e.layer : 0;
      var text = str(e && e.message);
      if (!text) {
        return;
      }
      var key = "";
      if (n >= 1 && n <= count) {
        key = str(e.setting) ? settingKey(n, e.setting) : layerKey(n);
      }
      out[key] = out[key] || [];
      if (out[key].indexOf(text) < 0) {
        out[key].push(text);
      }
    });
    return out;
  }

  // layersWithErrors lists the layers (1-based, bottom first) errors name.
  function layersWithErrors(errors) {
    var out = [];
    Object.keys(errors || {}).forEach(function (k) {
      var p = parseKey(k);
      if (p && (errors[k] || []).length > 0 && out.indexOf(p.layer) < 0) {
        out.push(p.layer);
      }
    });
    return out.sort(function (a, b) {
      return a - b;
    });
  }

  var logic = {
    effectName: effectName, settingLabel: settingLabel, effectOrder: effectOrder, displayOrder: displayOrder,
    moveLayer: moveLayer, parseDuration: parseDuration, formatSeconds: formatSeconds,
    fieldOf: fieldOf, toSlider: toSlider, fromSlider: fromSlider,
    newLayer: newLayer, colorsOf: colorsOf, lacksValue: lacksValue,
    pickLed: pickLed, showEverywhere: showEverywhere, payload: payload,
    layerKey: layerKey, settingKey: settingKey, parseKey: parseKey,
    errorsByLayer: errorsByLayer, layersWithErrors: layersWithErrors
  };

  // The view
  //
  // host is the Lighting tab:
  //   el(tag, cls, text), keys (CommanderKeys)
  //   info()           the lightingInfo answer, or null
  //   light()          the draft's stack, or null
  //   names()          LED index -> the name that picks it alone
  //   edit(key, fn)    fn changes the draft's stack in place; key names
  //                    what changed, for its errors
  //   restack(fn)      the same for a change that moves layers
  //   clear()          the draft becomes no lighting
  //   errors()         key -> [message], as errorsByLayer files them
  //   picking(), startPicking(key), stopPicking()   the key picker
  //   redraw()         draws the tab again

  function create(host) {
    var el = host.el;
    var K = host.keys;
    var selected = -1; // the selected layer, bottom first
    var stackGen = 0; // counts changes that move layers, so the fields are made again
    var dragFrom = -1;
    // adding: the Effect card offers the kinds for a new layer, which is
    // made when one is chosen. A stack without layers is always adding.
    var adding = false;

    function add(parent) {
      for (var i = 1; i < arguments.length; i++) {
        parent.appendChild(arguments[i]);
      }
      return parent;
    }

    function setText(n, text) {
      if (n.textContent !== text) {
        n.textContent = text;
      }
    }

    function setTextAndTitle(n, text) {
      setText(n, text);
      n.title = text;
    }

    function setValue(input, v) {
      if (document.activeElement !== input && input.value !== v) {
        input.value = v;
      }
    }

    function setPressed(b, on) {
      b.setAttribute("aria-pressed", on ? "true" : "false");
    }

    function setUsable(b, on) {
      if (on) {
        b.removeAttribute("aria-disabled");
      } else {
        b.setAttribute("aria-disabled", "true");
      }
      b.tabIndex = on ? 0 : -1;
    }

    function smallBtn(text, cls) {
      var b = el("button", "bsmall" + (cls ? " " + cls : ""), text);
      b.type = "button";
      return b;
    }

    function errLine() {
      var p = el("p", "note error");
      p.hidden = true;
      return p;
    }

    function showErr(p, lines) {
      var text = (lines || []).join("\n");
      setText(p, text);
      p.hidden = !text;
    }

    var uid = 0;
    function nextId(prefix) {
      uid += 1;
      return prefix + uid;
    }

    function effects() {
      var info = host.info();
      return info && Array.isArray(info.effects) ? info.effects : [];
    }

    function layers() {
      return layersOf(host.light());
    }

    function errs(key) {
      return (host.errors() || {})[key] || [];
    }

    function isAdding() {
      return adding || layers().length === 0;
    }

    function isColor(c) {
      return /^#[0-9A-F]{6}$/i.test(str(c));
    }

    // drawDots shows colors as a row of dots, as the simple view does.
    function drawDots(box, colors) {
      var key = colors.join(" ");
      if (box.getAttribute("data-colors") === key) {
        return;
      }
      box.setAttribute("data-colors", key);
      box.replaceChildren.apply(box, colors.map(function (c) {
        var d = el("span", "ldot");
        d.style.backgroundColor = isColor(c) ? c : "transparent";
        return d;
      }));
      box.hidden = colors.length === 0;
    }

    function drawCaps(box, keys) {
      if (box.getAttribute("data-keys") !== keys.join(" ")) {
        box.setAttribute("data-keys", keys.join(" "));
        K.caps(keys, box);
      }
      box.hidden = keys.length === 0;
    }

    // tileBar paints the bar of an effect's tile in its colors.
    function tileBar(barNode, name, cols) {
      cols = cols.filter(isColor);
      var look = "";
      if (cols.length === 1 && name === "breathing") {
        look = "linear-gradient(90deg, transparent, " + cols[0] + ")";
      } else if (cols.length === 1) {
        look = cols[0];
      } else if (cols.length > 1) {
        look = "linear-gradient(90deg, " + cols.join(", ") + ")";
      }
      if (barNode.getAttribute("data-look") !== look) {
        barNode.setAttribute("data-look", look);
        barNode.style.background = look;
      }
    }

    // The three cards stand in the dock; this box only holds them.
    var node = el("div", "ladv-stack");

    // Layers: the stack, top first, with the way to add a layer and to
    // remove the lighting at its foot.
    var listSec = el("div", "lsec llist");
    var listHeadRow = el("div", "lsec-head");
    var listHead = el("h2", "label-caps", "Layers");
    var topFirst = el("span", "note ltop", "Top first");
    topFirst.title = "The top layer covers the ones below it. Drag a layer, or select it and use its arrows, to change the order.";
    add(listHeadRow, listHead, topFirst);
    var list = el("ol", "llayers");
    list.setAttribute("aria-label", "Layers, top first");
    var rows = [];

    var listFoot = el("div", "lremove lfoot");
    var addBtn = smallBtn("Add layer");
    addBtn.addEventListener("click", function () {
      if (!host.light()) {
        return;
      }
      host.stopPicking();
      stopRecording();
      adding = !isAdding();
      host.redraw();
      if (isAdding()) {
        focusFirstTile();
      }
    });
    var clearBtn = smallBtn("Remove lighting", "danger");
    clearBtn.addEventListener("click", function () {
      host.stopPicking();
      stopRecording();
      adding = false;
      host.clear();
    });
    add(listFoot, addBtn, clearBtn);
    add(listSec, listHeadRow, list, listFoot);

    // Effect: the kinds as tiles. The kind of a layer cannot change: its
    // tile shows as chosen and the others are not offered. While a layer
    // is being added, choosing a tile makes it. Under the tiles, where the
    // selected layer shows.
    var effSec = el("div", "lsec leffect");
    var effHead = el("h2", "label-caps", "Effect");
    effHead.id = nextId("l-effect-");
    var tiles = el("div", "ltiles");
    tiles.setAttribute("role", "group");
    var tileList = []; // {spec, node, bar}
    var shownEffects = "";
    var whereSlot = el("div", "lwhere");
    add(effSec, effHead, tiles, whereSlot);

    function buildTiles(effs) {
      tileList = effectOrder(effs).map(function (spec) {
        var b = el("button", "ltile");
        b.type = "button";
        var bar = el("span", "ltile-bar");
        var name = el("span", "ltile-name", effectName(str(spec.name)));
        name.title = name.textContent;
        add(b, name, bar);
        b.addEventListener("click", function () {
          if (isAdding()) {
            addLayer(spec);
          }
        });
        return { spec: spec, node: b, bar: bar };
      });
      tiles.replaceChildren.apply(tiles, tileList.map(function (t) {
        return t.node;
      }));
    }

    function focusFirstTile() {
      for (var i = 0; i < tileList.length; i++) {
        if (!tileList[i].node.disabled) {
          tileList[i].node.focus();
          return;
        }
      }
    }

    // addLayer puts a new layer of the effect on top and selects it; an
    // effect that lights only keys starts the picking of them.
    function addLayer(spec) {
      if (!host.light()) {
        return;
      }
      host.stopPicking();
      stopRecording();
      var n = layers().length;
      host.restack(function (light) {
        light.layers = layersOf(light).concat([newLayer(spec)]);
      });
      selected = n;
      adding = false;
      stackGen += 1;
      if (spec.needsKeys) {
        host.startPicking(settingKey(n + 1, "keys"));
      }
      host.redraw();
      if (rows[0]) {
        rows[0].pick.focus();
      }
    }

    // The selected layer's own card, named after its effect, with Remove
    // in its head.
    var detail = el("div", "lsec ldetail");
    var detailHeadRow = el("div", "lsec-head");
    var detailHead = el("h2", "label-caps");
    var detailRemove = smallBtn("Remove", "danger");
    detailRemove.addEventListener("click", function () {
      if (selected >= 0 && selected < layers().length) {
        removeLayer(selected);
      }
    });
    add(detailHeadRow, detailHead, detailRemove);
    var detailHelp = el("p", "note");
    var detailErr = errLine(); // errors about the layer, or a setting not shown
    var detailBody = el("div", "lctl lfields");
    add(detail, detailHeadRow, detailHelp, detailErr, detailBody);
    var detailKey = "";
    var fields = []; // {name, draw(layer)} per field shown
    var where = null;

    add(node, listSec, effSec, detail);

    // Moving and removing layers.

    function restack(fn, select) {
      host.stopPicking();
      stopRecording();
      host.restack(fn);
      selected = select;
      stackGen += 1;
      host.redraw();
    }

    function move(from, to) {
      if (to < 0 || to >= layers().length || from === to) {
        return;
      }
      restack(function (light) {
        light.layers = moveLayer(layersOf(light), from, to);
      }, to);
    }

    function removeLayer(i) {
      var n = layers().length;
      if (n <= 1) {
        host.stopPicking();
        stopRecording();
        adding = false;
        host.clear();
        return;
      }
      // The selection stays on its layer; a removed selected layer passes
      // it to the one that was above it, or below for the top one.
      var next = selected > i ? selected - 1 : selected;
      restack(function (light) {
        light.layers = layersOf(light).filter(function (l, at) {
          return at !== i;
        });
      }, Math.max(0, Math.min(next, n - 2)));
    }

    // A layer's row in the list, at a place counted from the top: the grip,
    // the arrows on the selected layer, the name over the summary, and the
    // switch.
    function makeRow(pos) {
      var li = el("li", "lpart llayer");
      li.draggable = true;
      var grip = el("span", "lgrip");
      grip.setAttribute("aria-hidden", "true");
      var pick = el("button", "lpart-name llayer-name");
      pick.type = "button";
      var title = el("span", "lpart-title");
      var sum = el("span", "lpart-sum");
      var state = el("span", "llayer-state");
      var dots = el("span", "ldots");
      var stateName = el("span", "lpart-text");
      var whereText = el("span", "lpart-text");
      var caps = el("span", "bcaps");
      add(sum, state, dots, stateName, whereText, caps);
      add(pick, title, sum);
      var arrows = el("span", "larrows");
      var up = smallBtn(String.fromCharCode(0x2191), "bicon");
      var down = smallBtn(String.fromCharCode(0x2193), "bicon");
      add(arrows, up, down);
      var sw = el("button", "toggle lswitch");
      sw.type = "button";
      sw.setAttribute("role", "switch");
      var track = el("span", "track");
      track.appendChild(el("span", "knob"));
      sw.appendChild(track);
      add(li, grip, arrows, pick, sw);

      function index() {
        return layers().length - 1 - pos;
      }

      pick.addEventListener("click", function () {
        var i = index();
        if (i !== selected || isAdding()) {
          host.stopPicking();
          stopRecording();
          selected = i;
          adding = false;
        }
        host.redraw();
      });
      sw.addEventListener("click", function () {
        var i = index();
        var on = layers()[i] && layers()[i].enabled !== false;
        host.edit(layerKey(i + 1), function (light) {
          light.layers[i].enabled = !on;
        });
      });
      // The focus follows the layer to its new row.
      function follow(r, b) {
        if (r) {
          r[b].focus();
        }
      }
      up.addEventListener("click", function () {
        move(index(), index() + 1);
        follow(rows[pos - 1], "up");
      });
      down.addEventListener("click", function () {
        move(index(), index() - 1);
        follow(rows[pos + 1], "down");
      });

      li.addEventListener("dragstart", function (e) {
        dragFrom = index();
        if (e.dataTransfer) {
          e.dataTransfer.effectAllowed = "move";
          e.dataTransfer.setData("text/plain", String(dragFrom));
        }
        li.classList.add("dragging");
      });
      li.addEventListener("dragend", function () {
        dragFrom = -1;
        li.classList.remove("dragging");
        rows.forEach(function (r) {
          r.node.classList.remove("drop");
        });
      });
      li.addEventListener("dragover", function (e) {
        if (dragFrom < 0) {
          return;
        }
        e.preventDefault();
        if (e.dataTransfer) {
          e.dataTransfer.dropEffect = "move";
        }
        li.classList.toggle("drop", dragFrom !== index());
      });
      li.addEventListener("dragleave", function () {
        li.classList.remove("drop");
      });
      li.addEventListener("drop", function (e) {
        e.preventDefault();
        li.classList.remove("drop");
        var from = dragFrom;
        dragFrom = -1;
        if (from >= 0 && from !== index()) {
          move(from, index());
        }
      });

      return {
        node: li, pick: pick, up: up, down: down,
        draw: function () {
          var all = layers();
          var i = index();
          var layer = all[i];
          var spec = specOf(effects(), str(layer.effect));
          var name = effectName(str(layer.effect));
          var on = layer.enabled !== false;
          var flagged = layersWithErrors(host.errors()).indexOf(i + 1) >= 0 || lacksValue(layer, spec);
          var chosen = i === selected && !isAdding();
          setTextAndTitle(title, name);
          var word = !on ? "Off" : (flagged ? "Needs a fix" : "");
          setText(state, word);
          state.hidden = !word;
          // The summary: the colors, the state's name, and where it
          // shows; an off layer says only that, and one that needs a fix
          // says so in place of where it shows.
          var keys = on && !flagged && Array.isArray(layer.keys) ? layer.keys.filter(function (k) {
            return typeof k === "string";
          }) : [];
          drawDots(dots, on ? colorsOf(layer, spec) : []);
          var sName = on && layer.effect === "state" ? str((layer.settings || {}).name).trim() : "";
          setTextAndTitle(stateName, sName);
          stateName.hidden = !sName;
          var w = !on || flagged || keys.length > 0 ? "" : (spec && spec.needsKeys ? "No keys yet" : "Everywhere");
          setTextAndTitle(whereText, w);
          whereText.hidden = !w;
          drawCaps(caps, keys);
          caps.title = keys.join(", ");
          setPressed(pick, chosen);
          li.classList.toggle("on", chosen);
          li.classList.toggle("off", !on);
          li.classList.toggle("flagged", flagged);
          sw.setAttribute("aria-checked", on ? "true" : "false");
          sw.setAttribute("aria-label", name + " on");
          arrows.style.visibility = chosen ? "" : "hidden";
          setUsable(up, i < all.length - 1);
          setUsable(down, i > 0);
          up.setAttribute("aria-label", "Move " + name + " up");
          down.setAttribute("aria-label", "Move " + name + " down");
        }
      };
    }

    // Recording a chord setting: one chord, as a button's keys are recorded.
    var rec = null; // {index, name, key}
    var recorder = K.recorder({
      oneChord: true,
      onDone: function (steps) {
        var keys = steps[0] && Array.isArray(steps[0].keys) ? steps[0].keys : [];
        var r = rec;
        if (!r || keys.length === 0) {
          return;
        }
        host.edit(r.key, function (light) {
          var l = layersOf(light)[r.index];
          if (l) {
            l.settings = l.settings || {};
            l.settings[r.name] = keys.join("+");
          }
        });
      },
      onStop: function () {
        rec = null;
        host.redraw();
      },
      onChange: function () {
        host.redraw();
      }
    });

    function stopRecording() {
      recorder.stop(false);
    }

    // Fields of the selected layer. Each gets the layer's index (bottom
    // first) and its setting, and draws from the layer it is given. A
    // setting that is left out shows the effect's default; emptying a
    // field, or removing an optional color or key, leaves it out again.

    function setSetting(i, name, v) {
      host.edit(settingKey(i + 1, name), function (light) {
        var l = layersOf(light)[i];
        if (l) {
          l.settings = l.settings || {};
          l.settings[name] = v;
        }
      });
    }

    function clearSetting(i, name) {
      host.edit(settingKey(i + 1, name), function (light) {
        var l = layersOf(light)[i];
        if (l && l.settings) {
          delete l.settings[name];
        }
      });
    }

    function colorInput(label, onInput) {
      var input = el("input", "lcolor");
      input.type = "color";
      input.setAttribute("aria-label", label);
      input.addEventListener("input", function () {
        onInput(String(input.value).toUpperCase());
      });
      return input;
    }

    function colorValue(c) {
      var s = str(c);
      return /^#[0-9a-fA-F]{6}$/.test(s) ? s.toLowerCase() : "#000000";
    }

    // makeField is a setting as the simple view shows one: its label over
    // its control. A slider's exact value stands beside the label.
    function makeField(i, st, effect) {
      var name = st.name;
      var f = fieldOf(st);
      var label = settingLabel(name);
      var id = nextId("l-set-");
      var box = el("div", "lfld");
      var head = el("div", "lfld-head");
      var lab = el("label", "label-caps", label);
      lab.htmlFor = id;
      head.appendChild(lab);
      var ctl = el("div", "row lfield-ctl");
      var err = errLine();
      add(box, head, ctl, err);

      var aria = st.kind === "color" && has(COLOR_NAMES, effect) ? COLOR_NAMES[effect] : label;
      var drawCtl = makeControl(i, st, f, id, label, aria, head, ctl);
      return {
        name: name,
        node: box,
        draw: function (layer) {
          drawCtl(layer, given(layer.settings, name));
          showErr(err, errs(settingKey(i + 1, name)));
        }
      };
    }

    // makeControl puts the control for a setting into ctl (and a slider's
    // number into head) and returns how it draws: draw(layer, has).
    function makeControl(i, st, f, id, label, aria, head, ctl) {
      var name = st.name;
      var def = st.default;

      function value(layer) {
        return layer.settings[name];
      }

      if (f.type === "color") {
        // An optional color that is left out has only Add color; a given
        // one can be removed again.
        var c = colorInput(aria, function (v) {
          setSetting(i, name, v);
        });
        c.id = id;
        var addOne = smallBtn("Add color");
        addOne.addEventListener("click", function () {
          setSetting(i, name, NEW_COLOR);
        });
        var rmOne = smallBtn("Remove");
        rmOne.setAttribute("aria-label", "Remove " + label.toLowerCase());
        rmOne.addEventListener("click", function () {
          clearSetting(i, name);
        });
        var one = el("div", "lcolor-row");
        add(one, c, rmOne);
        add(ctl, one, addOne);
        return function (layer, has) {
          var shown = has ? value(layer) : def;
          var blank = !st.required && !has && !isColor(shown);
          one.hidden = blank;
          addOne.hidden = !blank;
          rmOne.hidden = !!st.required || !has;
          setValue(c, colorValue(shown));
        };
      }

      if (f.type === "colors") {
        var colorsBox = el("div", "lcolors");
        var listBox = el("div", "lcolor-list");
        var addC = smallBtn("Add color");
        addC.id = id;
        var crow = [];
        var shown = [];
        add(colorsBox, listBox, addC);
        ctl.appendChild(colorsBox);
        var current = function () {
          var layer = layers()[i];
          var v = layer && given(layer.settings, name) ? value(layer) : def;
          return Array.isArray(v) ? v.slice() : [];
        };
        addC.addEventListener("click", function () {
          var cur = current();
          cur.push(cur.length > 0 ? str(cur[cur.length - 1]).toUpperCase() : NEW_COLOR);
          setSetting(i, name, cur);
        });
        var makeCRow = function (at) {
          var r = el("div", "lcolor-row");
          var input = colorInput(label + " " + (at + 1), function (v) {
            var cur = current();
            cur[at] = v;
            setSetting(i, name, cur);
          });
          var rm = smallBtn("Remove");
          rm.setAttribute("aria-label", "Remove " + label.toLowerCase() + " " + (at + 1));
          rm.addEventListener("click", function () {
            var cur = current();
            cur.splice(at, 1);
            // The last color of an optional list leaves the setting out.
            if (cur.length === 0) {
              clearSetting(i, name);
            } else {
              setSetting(i, name, cur);
            }
          });
          add(r, input, rm);
          return { node: r, input: input, remove: rm };
        };
        return function (layer, has) {
          var v = has ? value(layer) : def;
          shown = Array.isArray(v) ? v : [];
          if (crow.length !== shown.length) {
            crow = shown.map(function (x, at) {
              return makeCRow(at);
            });
            listBox.replaceChildren.apply(listBox, crow.map(function (r) {
              return r.node;
            }));
          }
          listBox.hidden = shown.length === 0;
          crow.forEach(function (r, at) {
            setValue(r.input, colorValue(shown[at]));
            r.remove.disabled = !has || (!!st.required && shown.length <= 1);
          });
        };
      }

      if (f.type === "range" || f.type === "number") {
        var range = null;
        if (f.type === "range") {
          range = el("input", "brange");
          range.type = "range";
          range.min = f.log ? "0" : String(f.min);
          range.max = f.log ? "100" : String(f.max);
          range.step = f.log ? "1" : String(f.step);
          range.setAttribute("aria-label", label);
          range.addEventListener("input", function () {
            var v = parseFloat(range.value);
            if (isFinite(v)) {
              setSetting(i, name, fromSlider(f, v));
            }
          });
          var line = el("div", "row lrange-row");
          if (f.ends) {
            add(line, el("span", "muted", f.ends[0]), range, el("span", "muted", f.ends[1]));
          } else {
            line.appendChild(range);
          }
          ctl.appendChild(line);
        }
        var n = el("input", "binput lnum");
        n.type = "number";
        n.id = id;
        n.step = "any";
        if (f.type === "range") {
          n.min = String(f.min);
          n.max = String(f.max);
          head.appendChild(n);
        } else {
          ctl.appendChild(n);
        }
        n.addEventListener("input", function () {
          var raw = String(n.value).trim();
          if (raw === "") {
            if (!st.required) {
              clearSetting(i, name);
            }
            return;
          }
          var v = parseFloat(raw);
          if (isFinite(v)) {
            setSetting(i, name, v);
          }
        });
        return function (layer, has) {
          var v = has ? value(layer) : def;
          var shownNum = typeof v === "number" ? v : NaN;
          if (range) {
            setValue(range, String(toSlider(f, isFinite(shownNum) ? shownNum : f.min)));
            range.setAttribute("aria-valuetext", isFinite(shownNum) ? String(shownNum) : "");
          }
          if (has) {
            setValue(n, typeof v === "number" ? String(v) : "");
            n.placeholder = typeof v === "number" ? "" : String(v);
          } else {
            setValue(n, "");
            n.placeholder = isFinite(shownNum) ? String(shownNum) : "";
          }
        };
      }

      if (f.type === "select") {
        var sel = el("select", "binput");
        sel.id = id;
        sel.addEventListener("change", function () {
          if (sel.value === "") {
            clearSetting(i, name);
          } else {
            setSetting(i, name, sel.value);
          }
        });
        head.appendChild(sel);
        var optKey = "";
        return function (layer, has) {
          var v = has ? value(layer) : def;
          var raw = typeof v === "string" ? v : (v === null || v === undefined ? "" : JSON.stringify(v));
          var match = "";
          f.choices.forEach(function (ch) {
            if (raw && ch.toLowerCase() === raw.trim().toLowerCase()) {
              match = ch;
            }
          });
          var opts = [];
          if (!has && (def === null || def === undefined)) {
            opts.push(["", st.required ? "Choose" : "Not set"]);
          }
          f.choices.forEach(function (ch) {
            opts.push([ch, capital(ch)]);
          });
          if (raw && !match) {
            opts.push([raw, raw]); // a value the effect does not have, as written
          }
          var k = JSON.stringify(opts);
          if (k !== optKey) {
            optKey = k;
            sel.replaceChildren.apply(sel, opts.map(function (o) {
              var opt = el("option", "", o[1]);
              opt.value = o[0];
              return opt;
            }));
          }
          setValue(sel, match || raw);
        };
      }

      if (f.type === "seconds") {
        var secs = el("input", "binput lnum");
        secs.type = "number";
        secs.id = id;
        secs.step = "0.1";
        if (f.min !== undefined) {
          secs.min = String(f.min);
          secs.max = String(f.max);
        }
        secs.addEventListener("input", function () {
          var raw = String(secs.value).trim();
          if (raw === "") {
            if (!st.required) {
              clearSetting(i, name);
            }
            return;
          }
          var v = parseFloat(raw);
          if (isFinite(v)) {
            setSetting(i, name, formatSeconds(v));
          }
        });
        add(ctl, secs, el("span", "muted", "seconds"));
        return function (layer, has) {
          var v = has ? value(layer) : def;
          var sec = parseDuration(v);
          if (has) {
            setValue(secs, isFinite(sec) ? String(Math.round(sec * 1000) / 1000) : "");
            secs.placeholder = isFinite(sec) ? "" : str(v);
          } else {
            setValue(secs, "");
            secs.placeholder = isFinite(sec) ? String(Math.round(sec * 1000) / 1000) : "";
          }
        };
      }

      if (f.type === "chord") {
        // As the key of a key state in the simple view: the keys, Record
        // key, and No key to leave it out again.
        var caps = el("div", "bcaps");
        var none = el("span", "muted", "None");
        var recBtn = smallBtn("Record key");
        recBtn.id = id;
        var noKey = smallBtn("No key");
        noKey.addEventListener("click", function () {
          if (rec && rec.index === i && rec.name === name) {
            stopRecording();
          }
          clearSetting(i, name);
        });
        var recText = el("p", "note", "Press the key or keys.");
        recText.hidden = true;
        recText.setAttribute("aria-live", "polite");
        recBtn.addEventListener("click", function () {
          if (rec && rec.index === i && rec.name === name) {
            stopRecording();
            return;
          }
          host.stopPicking();
          rec = { index: i, name: name, key: settingKey(i + 1, name) };
          recorder.start();
          host.redraw();
        });
        add(ctl, caps, none, recBtn, noKey, recText);
        return function (layer, has) {
          var recording = !!(rec && rec.index === i && rec.name === name);
          var v = has ? value(layer) : def;
          var held = recording ? recorder.chord() : (typeof v === "string" && v ? v.split("+") : []);
          if (caps.getAttribute("data-keys") !== held.join(" ")) {
            caps.setAttribute("data-keys", held.join(" "));
            K.caps(held, caps);
          }
          none.hidden = recording || held.length > 0;
          recText.hidden = !recording;
          setText(recBtn, recording ? "Cancel" : "Record key");
          recBtn.setAttribute("aria-pressed", recording ? "true" : "false");
          noKey.hidden = recording || !has || !!st.required;
        };
      }

      // text
      var t = el("input", "binput bwide");
      t.type = "text";
      t.id = id;
      t.autocomplete = "off";
      t.addEventListener("input", function () {
        var v = t.value;
        if (v === "") {
          clearSetting(i, name);
        } else {
          setSetting(i, name, v);
        }
      });
      ctl.appendChild(t);
      // A state's name can be a plugin's signal.
      var picker = st.kind === "name" ? signalPicker(el, label, host.plugins, function (v) {
        setSetting(i, name, v);
      }) : null;
      if (picker) {
        ctl.appendChild(picker.node);
      }
      return function (layer, has) {
        var v = has ? value(layer) : def;
        if (has) {
          setValue(t, typeof v === "string" ? v : JSON.stringify(v));
          t.placeholder = "";
        } else {
          setValue(t, "");
          t.placeholder = typeof v === "string" ? v : "";
        }
        if (picker) {
          picker.draw(typeof v === "string" ? v : "");
        }
      };
    }

    // A setting the effect does not have, as written, with Remove.
    function makeUnknown(i, name) {
      var box = el("div", "lfld");
      var head = el("div", "row lfld-head");
      var raw = el("code", "lraw");
      var rm = smallBtn("Remove");
      rm.setAttribute("aria-label", "Remove " + name);
      rm.addEventListener("click", function () {
        clearSetting(i, name);
      });
      add(head, el("span", "label-caps", settingLabel(name)), raw, rm);
      var note = el("p", "note", "This effect doesn't use this setting.");
      add(box, head, note);
      return {
        name: name,
        node: box,
        draw: function (layer) {
          setText(raw, JSON.stringify(layer.settings[name]));
        }
      };
    }

    // Where the layer shows, as in the simple view: "Select keys on the
    // picture", and under it the keys, or Everywhere. A layer on picked
    // keys goes back to everywhere with one click.
    function makeWhere(i, spec) {
      var key = settingKey(i + 1, "keys");
      var needs = !!(spec && spec.needsKeys);
      var box = el("div", "lfld");
      var lab = el("span", "label-caps", "Where it lights up");
      var row = el("div", "row");
      var pick = smallBtn("Select keys on the picture");
      var every = smallBtn("Everywhere");
      add(row, pick, every);
      every.addEventListener("click", function () {
        host.stopPicking();
        host.edit(key, function (light) {
          var l = layersOf(light)[i];
          if (l) {
            showEverywhere(l);
          }
        });
      });
      pick.addEventListener("click", function () {
        if (host.picking() === key) {
          host.stopPicking();
        } else {
          stopRecording();
          host.startPicking(key);
        }
      });
      var shownRow = el("div", "row lkeys");
      var caps = el("div", "bcaps");
      var none = el("span", "muted", needs ? "No keys yet" : "Everywhere");
      add(shownRow, caps, none);
      var head = el("div", "lwhere-head");
      var err = errLine();
      add(head, lab);
      if (needs) {
        add(head, window.CommanderTips.help({ key: "light:where", name: "About this setting", text: "This effect only lights the keys you select on the picture." }).node);
      }
      add(box, head, row, shownRow, err);
      return {
        name: "keys",
        node: box,
        draw: function (layer) {
          var keys = Array.isArray(layer.keys) ? layer.keys : [];
          setPressed(pick, host.picking() === key);
          every.hidden = needs || keys.length === 0;
          if (caps.getAttribute("data-keys") !== keys.join(" ")) {
            caps.setAttribute("data-keys", keys.join(" "));
            K.caps(keys, caps);
          }
          caps.hidden = keys.length === 0;
          none.hidden = keys.length > 0;
          showErr(err, errs(key));
        }
      };
    }

    function buildDetail(i, layer) {
      var spec = specOf(effects(), str(layer.effect));
      fields = [];
      if (spec) {
        settingsOf(spec).forEach(function (st) {
          fields.push(makeField(i, st, str(layer.effect)));
        });
      }
      detailBody.replaceChildren.apply(detailBody, fields.map(function (fl) {
        return fl.node;
      }));
      where = makeWhere(i, spec);
      whereSlot.replaceChildren(where.node);
      fields.unshift(where);
    }

    // Settings in the layer the effect does not have get a row each; they
    // come and go with the layer's settings.
    function drawUnknown(i, layer, spec) {
      var known = {};
      settingsOf(spec).forEach(function (st) {
        known[st.name] = true;
      });
      var names = Object.keys(layer.settings || {}).filter(function (k) {
        return !known[k] && given(layer.settings, k);
      }).sort();
      var have = fields.filter(function (fl) {
        return fl.unknown;
      }).map(function (fl) {
        return fl.name;
      });
      if (JSON.stringify(have) !== JSON.stringify(names)) {
        fields = fields.filter(function (fl) {
          if (fl.unknown) {
            detailBody.removeChild(fl.node);
          }
          return !fl.unknown;
        });
        names.forEach(function (k) {
          var u = makeUnknown(i, k);
          u.unknown = true;
          fields.push(u);
          detailBody.appendChild(u.node);
        });
      }
      return known;
    }

    function draw() {
      var all = layers();
      if (!host.light()) {
        return;
      }
      if (selected < 0 || selected >= all.length) {
        selected = all.length - 1;
      }
      var addMode = isAdding();

      if (rows.length !== all.length) {
        rows = displayOrder(all.length).map(function (fileIndex, pos) {
          return makeRow(pos);
        });
        list.replaceChildren.apply(list, rows.map(function (r) {
          return r.node;
        }));
      }
      rows.forEach(function (r) {
        r.draw();
      });

      var effs = effects();
      var wanted = effs.map(function (e) {
        return e.name;
      }).join(" ");
      if (wanted !== shownEffects) {
        shownEffects = wanted;
        buildTiles(effs);
      }
      addBtn.hidden = effs.length === 0;
      setPressed(addBtn, addMode);

      // The Effect card: the kinds for a new layer, or the kind of the
      // selected one.
      var layer = !addMode && selected >= 0 ? all[selected] : null;
      if (layer) {
        layer.settings = layer.settings || {};
      }
      var spec = layer ? specOf(effs, str(layer.effect)) : null;
      if (addMode) {
        tiles.removeAttribute("aria-labelledby");
        tiles.setAttribute("aria-label", "Effect of the new layer");
      } else {
        tiles.removeAttribute("aria-label");
        tiles.setAttribute("aria-labelledby", effHead.id);
      }
      tileList.forEach(function (t) {
        var chosen = !!layer && str(layer.effect) === t.spec.name;
        t.node.disabled = !addMode;
        t.node.classList.toggle("on", chosen);
        setPressed(t.node, chosen);
        tileBar(t.bar, t.spec.name, chosen ? colorsOf(layer, spec) : colorsOf(newLayer(t.spec), t.spec));
      });
      effSec.classList.toggle("lwide", addMode);
      whereSlot.hidden = !layer;
      detail.hidden = !layer;
      if (!layer) {
        return;
      }

      var key = selected + ":" + str(layer.effect) + ":" + stackGen + ":" + (spec ? "known" : "unknown");
      if (key !== detailKey) {
        if (rec) {
          stopRecording();
        }
        detailKey = key;
        buildDetail(selected, layer);
      }
      var name = effectName(str(layer.effect));
      setText(detailHead, name);
      detailRemove.setAttribute("aria-label", "Remove " + name);
      // The effect's own description is the heading's tooltip; a line
      // says when Commander does not know the effect.
      detailHead.title = spec ? str(spec.help) : "";
      var helpText = !spec && effs.length > 0 ? "Commander doesn't recognize this effect." : "";
      setText(detailHelp, helpText);
      detailHelp.hidden = !helpText;
      var known = drawUnknown(selected, layer, spec);
      fields.forEach(function (fl) {
        fl.draw(layer);
      });

      // Errors about the layer as a whole, or about a setting that has no
      // field here, show under its name.
      var n = selected + 1;
      var lines = errs(layerKey(n)).slice();
      var errors = host.errors() || {};
      Object.keys(errors).forEach(function (k) {
        var p = parseKey(k);
        if (p && p.layer === n && p.setting && p.setting !== "keys" && !known[p.setting]) {
          (errors[k] || []).forEach(function (m) {
            if (lines.indexOf(m) < 0) {
              lines.push(m);
            }
          });
        }
      });
      showErr(detailErr, lines);
    }

    // reset forgets the selection: a new draft starts at the top layer.
    function reset() {
      stopRecording();
      selected = -1;
      adding = false;
      stackGen += 1;
    }

    // showFirstError selects the top layer an error names.
    function showFirstError() {
      var bad = layersWithErrors(host.errors());
      if (bad.length > 0 && bad[bad.length - 1] <= layers().length) {
        if (selected !== bad[bad.length - 1] - 1) {
          stopRecording();
        }
        selected = bad[bad.length - 1] - 1;
        adding = false;
      }
    }

    // pickedSet is the LEDs the layer a picker key names lights, or null.
    function pickedSet(key) {
      var p = parseKey(key);
      var l = p ? layers()[p.layer - 1] : null;
      return l ? ledSet(l.leds) : null;
    }

    // togglePick adds the LED i to the keys of the layer key names, or takes
    // it out.
    function togglePick(key, i) {
      var p = parseKey(key);
      if (!p) {
        return;
      }
      var names = host.names();
      host.edit(key, function (light) {
        var l = layersOf(light)[p.layer - 1];
        if (l) {
          pickLed(l, i, names);
        }
      });
    }

    return {
      node: node,
      draw: draw,
      reset: reset,
      select: function (i) {
        selected = i;
      },
      showFirstError: showFirstError,
      pickedSet: pickedSet,
      togglePick: togglePick,
      stopRecording: stopRecording,
      isKey: function (key) {
        return !!parseKey(key);
      }
    };
  }

  // signalPicker lists the signals of the plugins for a state's name, under
  // a heading with each plugin's name (docs/design/plugins.md): picking one
  // names the state "<plugin>.<signal>", which then follows the plugin.
  // plugins() gives the plugins as the state lists them; onPick gets the
  // name. It hides while no plugin offers a signal.
  function signalPicker(el, label, plugins, onPick) {
    var sel = el("select", "binput lsignal");
    sel.setAttribute("aria-label", label);
    sel.hidden = true;
    var shape = "";
    sel.addEventListener("change", function () {
      var v = sel.value;
      if (v) {
        onPick(v);
      }
    });
    return {
      node: sel,
      draw: function (name) {
        var list = typeof plugins === "function" ? plugins() : [];
        var groups = (Array.isArray(list) ? list : []).filter(function (p) {
          return p && Array.isArray(p.signals) && p.signals.length > 0;
        });
        var k = JSON.stringify(groups.map(function (p) {
          return [p.id, p.name, p.signals];
        }));
        if (k !== shape) {
          shape = k;
          var first = el("option", "", "Choose");
          first.value = "";
          sel.replaceChildren.apply(sel, [first].concat(groups.map(function (p) {
            var g = el("optgroup");
            g.label = str(p.name) || str(p.id);
            p.signals.forEach(function (s) {
              var o = el("option", "", str(s.name) || str(s.id));
              o.value = str(p.id) + "." + str(s.id);
              g.appendChild(o);
            });
            return g;
          })));
        }
        sel.hidden = groups.length === 0;
        var v = "";
        Array.prototype.forEach.call(sel.options, function (o) {
          if (o.value && o.value === name) {
            v = o.value;
          }
        });
        if (sel.value !== v) {
          sel.value = v;
        }
      }
    };
  }

  window.CommanderLightAdvanced = { create: create, logic: logic, signalPicker: signalPicker };
})();
