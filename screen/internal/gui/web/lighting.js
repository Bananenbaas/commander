/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The Lighting tab of the KB7 page: a live preview drawn by Commander's
// lighting engine, which doubles as the key picker, the simple view of a
// profile's lighting, what the keyboard shows when Commander is not running,
// and the draft the user edits until Save. The page is the tools, the stage
// with the picture, and the dock of cards (docs/design/window-redesign.md).
// Built with createElement and textContent only.

(function () {
  var K = window.CommanderKeys; // key caps and the recorder (keys.js)
  var A = window.CommanderLightAdvanced; // the advanced view (lightadv.js)
  var NEW_COLOR = "#00AAFF";
  var WAVE_COLORS = ["#00AAFF", "#FF9A3D"];
  var RIPPLE_COLOR = "#FFFFFF";
  var HIGHLIGHT_COLOR = "#FF9A3D";
  var STATE_COLOR = "#FF4D6D";
  var SPEED_MIN = 0.05; // wave cycles per second, the slider's range
  var SPEED_MAX = 5;
  var PERIOD_SLOW = 10; // seconds per breath at the slow end of the slider
  var PERIOD_FAST = 1;
  var PREVIEW_PAUSE = 300; // ms after the last edit before new frames are asked for
  var FRAME_MS = 50;
  var STAGE_GIVES = 0.1;
  var STAGE_PAD = 2;

  var BASES = [
    ["static", "One color"],
    ["wave", "Wave"],
    ["breathing", "Breathing"],
    ["off", "Off"]
  ];

  // Draft logic: plain functions, no page involved.
  //
  // A draft is {kind, simple, light, stored}. kind is "none" (no [light]:
  // the keyboard shows its own), "simple" (simple holds the simple view) or
  // "light" (the advanced view: light holds the stack as Commander sent it,
  // with the user's edits). The keyed parts of the simple view, the highlighted
  // keys and each key state, hold {keys, orig, leds}: the names as written,
  // the LEDs those names light, and the LEDs picked now.

  function copy(v) {
    return JSON.parse(JSON.stringify(v));
  }

  // canonical writes a value with its object keys in order.
  function canonical(v) {
    if (Array.isArray(v)) {
      return "[" + v.map(canonical).join(",") + "]";
    }
    if (v && typeof v === "object") {
      return "{" + Object.keys(v).sort().map(function (k) {
        return JSON.stringify(k) + ":" + canonical(v[k]);
      }).join(",") + "}";
    }
    return JSON.stringify(v === undefined ? null : v);
  }

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  function num(v) {
    return typeof v === "number" && isFinite(v) ? v : 0;
  }

  function upper(c) {
    return str(c).trim().toUpperCase();
  }

  function colorList(v) {
    return Array.isArray(v) ? v.map(upper) : [];
  }

  // ledSet is a sorted list of distinct LED indices.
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
    return canonical(ledSet(a)) === canonical(ledSet(b));
  }

  // toggleLed adds the LED to the set or takes it out; a new set.
  function toggleLed(set, i) {
    var out = ledSet(set);
    var at = out.indexOf(i);
    if (at >= 0) {
      out.splice(at, 1);
    } else {
      out.push(i);
    }
    return ledSet(out);
  }

  // Color lists: each returns a new list.

  function addColor(list, c) {
    return list.concat([upper(c)]);
  }

  // removeColor takes out the color at i, unless the list would get
  // shorter than min.
  function removeColor(list, i, min) {
    if (list.length <= min || i < 0 || i >= list.length) {
      return list.slice();
    }
    return list.slice(0, i).concat(list.slice(i + 1));
  }

  function setColor(list, i, c) {
    var out = list.slice();
    if (i >= 0 && i < out.length) {
      out[i] = upper(c);
    }
    return out;
  }

  // Sliders: the wave's speed on a log scale from slow to fast, 0 to 100;
  // the breathing's speed from a 10 s breath to a 1 s breath, 0 to 90.

  function speedToSlider(speed) {
    var s = Math.min(SPEED_MAX, Math.max(SPEED_MIN, num(speed) || 0.5));
    return Math.round(100 * Math.log(s / SPEED_MIN) / Math.log(SPEED_MAX / SPEED_MIN));
  }

  function sliderToSpeed(p) {
    var s = SPEED_MIN * Math.pow(SPEED_MAX / SPEED_MIN, Math.min(100, Math.max(0, p)) / 100);
    return Math.round(s * 100) / 100;
  }

  function periodToSlider(period) {
    var p = Math.min(PERIOD_SLOW, Math.max(PERIOD_FAST, num(period) || 4));
    return Math.round((PERIOD_SLOW - p) * 10);
  }

  function sliderToPeriod(v) {
    var p = PERIOD_SLOW - Math.min(90, Math.max(0, v)) / 10;
    return Math.round(p * 10) / 10;
  }

  function keyed(keys, leds, color) {
    var set = ledSet(leds);
    return {
      keys: Array.isArray(keys) ? keys.filter(function (k) {
        return typeof k === "string";
      }) : [],
      orig: set, leds: set.slice(), color: upper(color)
    };
  }

  function layerLeds(layer) {
    return layer && Array.isArray(layer.leds) ? layer.leds : [];
  }

  // simpleFrom turns deviceLight's simple view into the draft's; layers is
  // the same stack, bottom first, for the LEDs the keys light.
  function simpleFrom(s, layers) {
    var out = {
      base: str(s.base), colors: colorList(s.colors), speed: num(s.speed), period: num(s.period),
      direction: str(s.direction), ripple: null, highlight: null, states: []
    };
    var at = out.base ? 1 : 0;
    if (s.ripple && typeof s.ripple === "object") {
      out.ripple = { colors: colorList(s.ripple.colors) };
      at += 1;
    }
    if (s.highlight && typeof s.highlight === "object") {
      out.highlight = keyed(s.highlight.keys, layerLeds(layers[at]), s.highlight.color);
      at += 1;
    }
    (Array.isArray(s.states) ? s.states : []).forEach(function (st) {
      var k = keyed(st.keys, layerLeds(layers[at]), st.color);
      k.name = str(st.name);
      k.toggle = str(st.toggle);
      out.states.push(k);
      at += 1;
    });
    return out;
  }

  function storedFrom(st) {
    st = st && typeof st === "object" ? st : {};
    return {
      mode: st.mode === "color" ? "color" : "still",
      color: upper(st.color) || NEW_COLOR,
      brightness: typeof st.brightness === "number" ? st.brightness : null
    };
  }

  // fromSaved is the draft for a deviceLight answer.
  function fromSaved(saved) {
    var d = { kind: "none", simple: null, light: null, stored: storedFrom(saved.stored) };
    if (!saved.light || typeof saved.light !== "object") {
      return d;
    }
    if (saved.simple && typeof saved.simple === "object") {
      d.kind = "simple";
      d.simple = simpleFrom(saved.simple, Array.isArray(saved.light.layers) ? saved.light.layers : []);
    } else {
      d.kind = "light";
      d.light = copy(saved.light);
    }
    return d;
  }

  // newSimple is what "Set lighting" starts with.
  function newSimple() {
    return {
      base: "static", colors: [NEW_COLOR], speed: 0, period: 0, direction: "",
      ripple: null, highlight: null, states: []
    };
  }

  // switchBase picks another base effect, keeping the colors that still
  // fit. defaults may hold the engine's defaults: {speed, direction, period}.
  function switchBase(s, base, defaults) {
    var d = defaults || {};
    var out = copy(s);
    var cols = s.colors.filter(Boolean);
    out.base = base;
    if (base === "static") {
      out.colors = [cols[0] || NEW_COLOR];
    } else if (base === "wave") {
      if (cols.length >= 2) {
        out.colors = cols;
      } else if (cols.length === 1) {
        out.colors = [cols[0], cols[0] === WAVE_COLORS[1] ? WAVE_COLORS[0] : WAVE_COLORS[1]];
      } else {
        out.colors = WAVE_COLORS.slice();
      }
      out.speed = s.speed > 0 ? s.speed : (d.speed || 0.5);
      out.direction = s.direction || d.direction || "right";
    } else if (base === "breathing") {
      out.colors = cols.length > 0 ? cols : [NEW_COLOR];
      out.period = s.period >= PERIOD_FAST && s.period <= PERIOD_SLOW ? s.period : (d.period || 4);
    }
    return out;
  }

  // newStateName is "Status light N" for the first N no status light has yet.
  function newStateName(states) {
    var names = states.map(function (s) {
      return s.name.trim().toLowerCase();
    });
    for (var n = 1; ; n++) {
      if (names.indexOf("status light " + n) < 0) {
        return "Status light " + n;
      }
    }
  }

  function newState(states) {
    var k = keyed([], [], STATE_COLOR);
    k.name = newStateName(states);
    k.toggle = "";
    return k;
  }

  // keysOf is what a keyed part is written with: its names as written while
  // the picked LEDs are the ones those light, else one name per LED. names
  // maps an LED index to its name.
  function keysOf(item, names) {
    if (sameSet(item.leds, item.orig)) {
      return item.keys.slice();
    }
    return item.leds.map(function (i) {
      return names[i] || String(i);
    });
  }

  // simplePayload is the simple view as saveDeviceLight and lightFrames take
  // it: only the values of the chosen base effect.
  function simplePayload(s, names) {
    var out = {
      base: s.base, colors: [], speed: 0, period: 0, direction: "",
      ripple: null, highlight: null, states: []
    };
    if (s.base === "static") {
      out.colors = s.colors.slice(0, 1).map(upper);
    } else if (s.base === "wave") {
      out.colors = s.colors.map(upper);
      out.speed = s.speed;
      out.direction = s.direction;
    } else if (s.base === "breathing") {
      out.colors = s.colors.map(upper);
      out.period = s.period;
    }
    if (s.ripple) {
      out.ripple = { colors: s.ripple.colors.map(upper) };
    }
    if (s.highlight) {
      out.highlight = { keys: keysOf(s.highlight, names), color: upper(s.highlight.color) };
    }
    out.states = s.states.map(function (st) {
      return { name: st.name.trim(), toggle: st.toggle, keys: keysOf(st, names), color: upper(st.color) };
    });
    return out;
  }

  // lightPayload is the lighting part of a call: exactly one of simple and
  // light, where a light of null is no lighting.
  function lightPayload(draft, names) {
    if (draft.kind === "simple" && draft.simple) {
      return { simple: simplePayload(draft.simple, names || {}) };
    }
    if (draft.kind === "light" && draft.light) {
      return { light: A.logic.payload(draft.light) };
    }
    return { light: null };
  }

  function storedPayload(st) {
    return {
      mode: st.mode === "color" ? "color" : "still",
      color: st.mode === "color" ? upper(st.color) : "",
      brightness: typeof st.brightness === "number" ? Math.round(st.brightness) : null
    };
  }

  function storedChanged(draft, base) {
    return canonical(storedPayload(draft.stored)) !== canonical(storedPayload(base.stored));
  }

  function differs(draft, base, names) {
    return canonical(lightPayload(draft, names)) !== canonical(lightPayload(base, names)) || storedChanged(draft, base);
  }

  // controlsOf names the simple view's control for each layer it writes,
  // bottom first as Commander writes them: the base effect, the ripple,
  // the highlighted keys, then each key state.
  function controlsOf(s) {
    var out = [];
    if (!s) {
      return out;
    }
    if (s.base) {
      out.push("base");
    }
    if (s.ripple) {
      out.push("ripple");
    }
    if (s.highlight) {
      out.push("highlight");
    }
    s.states.forEach(function (st, i) {
      out.push("state:" + i);
    });
    return out;
  }

  // errorsByControl files Commander's errors ({layer, setting, message},
  // layer 1 for the bottom one, 0 for the lighting as a whole) under the
  // control that writes the layer; "" holds the rest.
  function errorsByControl(list, s) {
    var controls = controlsOf(s);
    var out = {};
    (Array.isArray(list) ? list : []).forEach(function (e) {
      var layer = e && typeof e.layer === "number" ? e.layer : 0;
      var key = (layer >= 1 && controls[layer - 1]) || "";
      var text = str(e && e.message);
      if (!text) {
        return;
      }
      out[key] = out[key] || [];
      if (out[key].indexOf(text) < 0) {
        out[key].push(text);
      }
    });
    return out;
  }

  // pageChecks are the checks the page makes before it asks Commander to
  // save, as {control, message}.
  function pageChecks(draft, names) {
    var out = [];
    if (draft.kind !== "simple" || !draft.simple) {
      return out;
    }
    var s = draft.simple;
    if (s.base === "wave" && s.colors.length < 2) {
      out.push({ control: "base", message: "A wave needs at least 2 colors." });
    }
    if (s.highlight && keysOf(s.highlight, names || {}).length === 0) {
      out.push({ control: "highlight", message: "Select at least one key on the picture." });
    }
    s.states.forEach(function (st, i) {
      if (!st.name.trim()) {
        out.push({ control: "state:" + i, message: "Give the status light a name." });
      }
      if (keysOf(st, names || {}).length === 0) {
        out.push({ control: "state:" + i, message: "Select at least one key on the picture." });
      }
    });
    return out;
  }

  // saveNotes are the lines after a save that went through. While
  // Commander is not using the KB7 (rest) nothing is put on the keyboard,
  // and the window says so itself.
  // devNames are the window's naming functions (api.names), which create
  // takes: the texts name the KB7 by the name it has now.
  var devNames = null;

  function saveNotes(res, rest) {
    var lines = ["Saved."];
    if (res.change === "apply" && !rest) {
      lines.push("Saving to " + devNames.inSentence("kb7"));
    } else if (res.change === "reload") {
      lines.push("Your changes are in effect now.");
    }
    var backups = Array.isArray(res.backups) ? res.backups : [];
    if (backups.length > 0) {
      lines.push("Commander doesn't keep comments in the files it saves. " + (backups.length > 1 ? "Your originals are in " : "Your original is in ") + backups.join(", ") + ".");
    }
    if (res.migrated) {
      lines.push("Each program that was linked to a profile now has its own game profile in the sidebar.");
    }
    return lines;
  }

  // decodeFrame turns a base64 frame into its bytes: R, G, B per LED index.
  function decodeFrame(b64, atobFn) {
    var bin = atobFn(String(b64));
    var out = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) {
      out[i] = bin.charCodeAt(i) & 255;
    }
    return out;
  }

  // boardGeometry scales the LED positions (key units, centers) to a
  // picture width in pixels.
  function boardGeometry(leds, width, pad) {
    if (!leds.length || !(width > 0)) {
      return null;
    }
    var minX = Infinity;
    var maxX = -Infinity;
    var minY = Infinity;
    var maxY = -Infinity;
    leds.forEach(function (l) {
      minX = Math.min(minX, l.x);
      maxX = Math.max(maxX, l.x);
      minY = Math.min(minY, l.y);
      maxY = Math.max(maxY, l.y);
    });
    var unit = (width - 2 * pad) / (maxX - minX + 1);
    return {
      unit: unit,
      ox: pad + unit / 2 - minX * unit,
      oy: pad + unit / 2 - minY * unit,
      height: Math.ceil((maxY - minY + 1) * unit + 2 * pad)
    };
  }

  // ledAt is the LED whose square holds the point (pixels), or -1.
  function ledAt(leds, g, px, py) {
    if (!g) {
      return -1;
    }
    var x = (px - g.ox) / g.unit;
    var y = (py - g.oy) / g.unit;
    var best = -1;
    var bestD = Infinity;
    leds.forEach(function (l) {
      var dx = Math.abs(l.x - x);
      var dy = Math.abs(l.y - y);
      if (dx <= 0.5 && dy <= 0.5 && dx + dy < bestD) {
        bestD = dx + dy;
        best = l.index;
      }
    });
    return best;
  }

  var logic = {
    canonical: canonical, ledSet: ledSet, sameSet: sameSet, toggleLed: toggleLed,
    addColor: addColor, removeColor: removeColor, setColor: setColor,
    speedToSlider: speedToSlider, sliderToSpeed: sliderToSpeed,
    periodToSlider: periodToSlider, sliderToPeriod: sliderToPeriod,
    fromSaved: fromSaved, newSimple: newSimple, switchBase: switchBase, newState: newState,
    keysOf: keysOf, simplePayload: simplePayload, lightPayload: lightPayload,
    storedPayload: storedPayload, storedChanged: storedChanged, differs: differs,
    controlsOf: controlsOf, errorsByControl: errorsByControl, pageChecks: pageChecks,
    saveNotes: saveNotes, decodeFrame: decodeFrame, boardGeometry: boardGeometry, ledAt: ledAt
  };

  // The editor

  function create(api) {
    var el = api.el;
    devNames = api.names;

    // atRest: Commander leaves the keyboard alone now.
    function atRest() {
      return typeof api.atRest === "function" && !!api.atRest();
    }

    var ed = {
      profile: -1,
      saved: null, // the deviceLight answer the draft started from
      base: null, // the draft of what is saved
      draft: null,
      loadError: "",
      saving: null, // the Promise of a save that runs
      notes: [], // lines after a save
      barError: "",
      changed: false, // the lighting changed outside Commander since it was read
      errors: {}, // control -> [message], from the last save or the page's checks
      previewErrors: {}, // control -> [message], from the last lightFrames answer
      picking: "", // the control whose keys the picture picks, or ""
      fit: null, // {key, simple, light}: lightFrames' last answer, for the draft key
      toAdvanced: "", // the draft key waiting for its stack to open in Advanced
      reloading: false, // a save went through and its reload has not answered yet
      gen: 0, // counts profile loads, so an overtaken answer is ignored
      // What the page shows of the draft; none of it is saved.
      situation: "use", // "use", or "stored" for when Commander is not running
      part: "base", // the part of the simple view shown beside the list
      stateAt: 0, // the key state shown, while the part is "states"
      wasDirty: false
    };

    var reading = window.CommanderCommon.newest();
    var words = window.CommanderButtonWords.page;
    var info = null; // the lightingInfo answer
    var infoError = "";
    var infoAsked = false;
    var names = {}; // LED index -> the name that picks it alone
    var defaults = {}; // the engine's defaults for the simple view's controls
    var directions = ["right", "left", "up", "down"];

    // Nodes, made once and kept: a redraw only changes them.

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

    function setValue(input, v) {
      if (document.activeElement !== input && input.value !== v) {
        input.value = v;
      }
    }

    function smallBtn(text, cls) {
      var b = el("button", "bsmall" + (cls ? " " + cls : ""), text);
      b.type = "button";
      return b;
    }

    function bigBtn(text, cls) {
      var b = el("button", "btn" + (cls ? " " + cls : ""), text);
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

    function colorInput(label, onInput) {
      var input = el("input", "lcolor");
      input.type = "color";
      input.setAttribute("aria-label", label);
      input.addEventListener("input", function () {
        onInput(String(input.value).toUpperCase());
      });
      return input;
    }

    function setColorValue(input, c) {
      setValue(input, str(c).toLowerCase() || "#000000");
    }

    function checkbox(text) {
      var wrap = el("label", "bcheck");
      var box = el("input");
      box.type = "checkbox";
      var label = el("span", "", text);
      add(wrap, box, label);
      return { node: wrap, box: box, text: label };
    }

    var uid = 0;
    function nextId(prefix) {
      uid += 1;
      return prefix + uid;
    }

    function segBtn(text, onClick) {
      var b = el("button", "", text);
      b.type = "button";
      b.addEventListener("click", onClick);
      return b;
    }

    function setPressed(b, on) {
      b.setAttribute("aria-pressed", on ? "true" : "false");
    }

    // A switch, as the layers of the advanced view have one.
    function switchBtn(label) {
      var sw = el("button", "toggle lswitch");
      sw.type = "button";
      sw.setAttribute("role", "switch");
      sw.setAttribute("aria-label", label);
      var track = el("span", "track");
      track.appendChild(el("span", "knob"));
      sw.appendChild(track);
      return sw;
    }

    // A label over its control.
    function field(text, forId) {
      var box = el("div", "lfld");
      var lab = el(forId ? "label" : "span", "label-caps", text);
      if (forId) {
        lab.htmlFor = forId;
      }
      box.appendChild(lab);
      for (var i = 2; i < arguments.length; i++) {
        box.appendChild(arguments[i]);
      }
      return box;
    }

    function isColor(c) {
      return /^#[0-9A-F]{6}$/i.test(str(c));
    }

    // drawDots shows colors as a row of dots.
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

    // A card of the dock: its heading, then what it holds.
    function card(cls, title) {
      var box = el("div", "lsec" + (cls ? " " + cls : ""));
      var head = el("h2", "label-caps", title);
      box.appendChild(head);
      return { node: box, head: head };
    }

    var node = el("div", "ledit");

    // The bar with Save and Discard, as in the Buttons tab.
    var bar = el("div", "bbar");
    bar.hidden = true;
    var barText = el("p", "bbar-text");
    barText.setAttribute("aria-live", "polite");
    // Save and Discard are the window's own bar (app.js): one place for
    // every page.
    bar.appendChild(barText);

    var problem = el("p", "note error");
    problem.hidden = true;

    // The page from the tools down: the tools, the stage with the picture,
    // and the dock of cards.
    var work = el("div", "lwork");
    work.hidden = true;

    // The tools: the situation on the left, the view on the right, and
    // between them the hint while keys are picked on the picture.
    var tools = el("div", "ltools");
    var sitSeg = el("div", "seg");
    var sitUse = segBtn("Commander running", function () {
      setSituation("use");
    });
    var sitStored = segBtn("Commander closed", function () {
      setSituation("stored");
    });
    add(sitSeg, sitUse, sitStored);
    var pickNote = el("p", "note lhint lpickhint", "Select keys on the picture to add or remove them.");
    pickNote.hidden = true;
    var noSimple = el("p", "note lhint", "The simple view can't show this lighting.");
    noSimple.hidden = true;
    var viewSeg = el("div", "seg lviewseg");
    var simpleBtn = segBtn("Simple view", function () {
      backToSimple();
    });
    var advancedBtn = segBtn("Advanced view", function () {
      enterAdvanced();
    });
    add(viewSeg, simpleBtn, advancedBtn);
    add(tools, sitSeg, pickNote, noSimple, viewSeg);

    // The stage: the preview, which is also the key picker, and along its
    // lower edge the brightness, which holds in both situations.
    var stage = el("div", "lstage");
    var board = el("div", "lboard");
    var canvas = el("canvas", "lcanvas");
    canvas.setAttribute("role", "img");
    canvas.setAttribute("aria-label", "");
    board.appendChild(canvas);
    var strip = el("div", "lstrip");
    var brightHead = el("span", "label-caps", "Brightness");
    var brightRow = el("div", "lbright");
    var brightIn = el("input", "brange");
    brightIn.type = "range";
    brightIn.min = "0";
    brightIn.max = "100";
    brightIn.step = "1";
    brightIn.setAttribute("aria-label", "Brightness");
    brightIn.addEventListener("input", function () {
      var v = Math.round(parseFloat(brightIn.value));
      edit("stored", function (d) {
        d.stored.brightness = Math.min(100, Math.max(0, v));
      });
    });
    var brightVal = el("span", "lrange-val");
    add(brightRow, brightIn, brightVal);
    var keepBright = checkbox("");
    keepBright.box.addEventListener("change", function () {
      var keep = !!keepBright.box.checked;
      edit("stored", function (d) {
        d.stored.brightness = keep ? null : 100;
      });
    });
    var brightHelp = window.CommanderTips.help({ key: "light:about:brightness" });
    keepBright.box.setAttribute("aria-describedby", brightHelp.id);
    var keepRow = add(el("div", "lkeep"), keepBright.node, brightHelp.node);
    add(strip, brightHead, brightRow, keepRow);
    add(stage, board, strip);

    // The lines under the stage: about the preview, about the lighting as a
    // whole, and about what the keyboard shows without Commander.
    var previewNote = errLine();
    var wholeErr = errLine();
    var storedErr = errLine();

    // The dock.
    var dock = el("div", "ldock");

    // Not set
    var notSet = el("div", "lnotset");
    var setBtn = bigBtn("Set lighting", "primary");
    setBtn.addEventListener("click", function () {
      edit("", function (d) {
        d.kind = "simple";
        d.simple = newSimple();
        d.light = null;
      });
      draw();
    });
    var notSetText = el("p", "", "");
    add(notSet, notSetText, setBtn);

    // The simple view: the card of the four parts, and beside it the cards
    // of the part that is selected.
    var simpleBox = el("div", "lsimple");

    // The parts. An extra that is off has only its switch: there is nothing
    // of it to show beside the list.
    var partsCard = card("lparts", "Lighting");
    var partList = el("div", "lpartlist");
    var partRows = {};

    function makePart(id, name, flip) {
      var row = el("div", "lpart");
      var pick = el("button", "lpart-name");
      pick.type = "button";
      var sum = el("span", "lpart-sum");
      var dotsBox = el("span", "ldots");
      var text = el("span", "lpart-text");
      var caps = el("span", "bcaps");
      add(sum, dotsBox, text, caps);
      add(pick, el("span", "lpart-title", name), sum);
      pick.addEventListener("click", function () {
        selectPart(id);
      });
      row.appendChild(pick);
      var sw = null;
      if (flip) {
        sw = switchBtn(name);
        sw.addEventListener("click", flip);
        row.appendChild(sw);
      }
      partList.appendChild(row);
      partRows[id] = {
        pick: pick,
        // draw shows the part: whether it is on, its colors, and its
        // summary as a text or as key caps.
        draw: function (on, colors, words, keys, flagged) {
          var selected = ed.part === id;
          row.classList.toggle("on", selected);
          row.classList.toggle("off", !on);
          row.classList.toggle("flagged", !!flagged);
          pick.disabled = !on;
          setPressed(pick, selected);
          if (sw) {
            sw.setAttribute("aria-checked", on ? "true" : "false");
          }
          drawDots(dotsBox, on ? colors : []);
          setText(text, on ? words : "");
          text.title = text.textContent;
          text.hidden = !on || !words;
          var shown = on && keys ? keys : [];
          if (caps.getAttribute("data-keys") !== shown.join(" ")) {
            caps.setAttribute("data-keys", shown.join(" "));
            K.caps(shown, caps);
          }
          caps.hidden = shown.length === 0;
          caps.title = shown.join(", ");
        }
      };
    }

    makePart("base", "Base effect", null);
    makePart("ripple", "Ripple when a key is pressed", function () {
      var on = !(simple() && simple().ripple);
      edit("ripple", function (d) {
        d.simple.ripple = on ? { colors: [RIPPLE_COLOR] } : null;
      });
      if (on) {
        selectPart("ripple");
      }
    });
    makePart("highlight", "Highlight keys", function () {
      var on = !(simple() && simple().highlight);
      if (!on && ed.picking === "highlight") {
        stopPicking();
      }
      edit("highlight", function (d) {
        d.simple.highlight = on ? keyed([], [], HIGHLIGHT_COLOR) : null;
      });
      if (on) {
        selectPart("highlight");
        startPicking("highlight");
      }
    });
    makePart("states", "Status lights", function () {
      var on = !(simple() && simple().states.length > 0);
      stopRecording();
      if (!on && ed.picking.indexOf("state:") === 0) {
        stopPicking();
      }
      edit("", function (d) {
        d.simple.states = on ? [newState([])] : [];
      });
      if (on) {
        selectPart("states", 0);
      }
    });

    var removeBtn = smallBtn("Remove lighting", "danger");
    removeBtn.addEventListener("click", function () {
      stopPicking();
      stopRecording();
      edit("", function (d) {
        d.kind = "none";
        d.simple = null;
        d.light = null;
      });
    });
    var removeRow = el("div", "lremove");
    removeRow.appendChild(removeBtn);
    add(partsCard.node, partList, removeRow);

    // The base effect's choices, as tiles: the name and a bar in the
    // colors the choice would have.
    var effectCard = card("", "Effect");
    var cards = el("div", "ltiles");
    cards.setAttribute("role", "group");
    cards.setAttribute("aria-label", "Base effect");
    var cardBars = [];
    var cardBtns = BASES.map(function (b) {
      var c = el("button", "ltile");
      c.type = "button";
      var barNode = el("span", "ltile-bar");
      cardBars.push(barNode);
      var name = el("span", "ltile-name", b[1]);
      name.title = b[1];
      add(c, name, barNode);
      c.addEventListener("click", function () {
        if (!simple() || simple().base === b[0]) {
          return;
        }
        edit("base", function (d) {
          d.simple = switchBase(d.simple, b[0], defaults);
        });
      });
      cards.appendChild(c);
      return c;
    });
    effectCard.node.appendChild(cards);

    // The card of what is chosen, named after it: the base effect's
    // settings, the ripple's or those of the highlighted keys.
    var ownCard = card("", "");

    var baseCtl = el("div", "lctl");
    var oneColor = colorInput("Color", function (v) {
      edit("base", function (d) {
        d.simple.colors = [v];
      });
    });
    var oneRow = field("Color", "", oneColor);

    var baseColors = makeColorList("Color", "base", function (d) {
      return d.simple.colors;
    }, function (d, list) {
      d.simple.colors = list;
    });

    var speedId = nextId("l-speed-");
    var speedIn = el("input", "brange");
    speedIn.type = "range";
    speedIn.id = speedId;
    speedIn.min = "0";
    speedIn.step = "1";
    speedIn.addEventListener("input", function () {
      var v = parseFloat(speedIn.value);
      edit("base", function (d) {
        if (d.simple.base === "wave") {
          d.simple.speed = sliderToSpeed(v);
        } else if (d.simple.base === "breathing") {
          d.simple.period = sliderToPeriod(v);
        }
      });
    });
    var speedLine = el("div", "row lrange-row");
    add(speedLine, el("span", "muted", "Slow"), speedIn, el("span", "muted", "Fast"));
    var speedRow = field("Speed", speedId, speedLine);

    var dirId = nextId("l-dir-");
    var dirIn = el("select", "binput");
    dirIn.id = dirId;
    dirIn.addEventListener("change", function () {
      var v = dirIn.value;
      edit("base", function (d) {
        d.simple.direction = v;
      });
    });
    var dirRow = field("Direction", dirId, dirIn);
    dirRow.classList.add("lfld-head");
    var shownDirections = "";

    var offNote = el("p", "note", "Every key stays dark.");
    var baseErr = errLine();
    add(baseCtl, oneRow, baseColors.node, speedRow, dirRow, offNote, baseErr);

    // Ripple when a key is pressed
    var rippleCtl = el("div", "lctl");
    var rippleColors = makeColorList("Ripple color", "ripple", function (d) {
      return d.simple.ripple.colors;
    }, function (d, list) {
      d.simple.ripple.colors = list;
    });
    var rippleErr = errLine();
    add(rippleCtl, rippleColors.node, rippleErr);

    // Highlight keys
    var hlCtl = el("div", "lctl");
    var hl = makeKeysRow("highlight");
    var hlColor = colorInput("Color of the highlighted keys", function (v) {
      edit("highlight", function (d) {
        d.simple.highlight.color = v;
      });
    });
    var hlErr = errLine();
    add(hlCtl, field("Where it lights up", "", hl.node), field("Color", "", hlColor), hlErr);

    add(ownCard.node, baseCtl, rippleCtl, hlCtl);

    // Key states: the list of them, which scrolls inside its card, and
    // beside it the one that is selected.
    var statesCard = card("lstatelist", "Status lights");
    var stList = el("ol", "lstates");
    var stItems = [];
    var stRows = [];
    var addStateBtn = smallBtn("Add status light");
    addStateBtn.addEventListener("click", function () {
      if (!simple()) {
        return;
      }
      stopRecording();
      stopPicking();
      edit("", function (d) {
        d.simple.states.push(newState(d.simple.states));
      });
      ed.part = "states";
      ed.stateAt = simple().states.length - 1;
      draw();
      var last = stRows[stRows.length - 1];
      if (last) {
        showStateItem();
        last.name.focus();
      }
    });
    var addStateRow = el("div", "row ladd");
    addStateRow.appendChild(addStateBtn);
    add(statesCard.node, stList, addStateRow);

    var stateCard = el("div", "lsec");
    var stateHeadRow = el("div", "lsec-head");
    var stateHead = el("h2", "label-caps");
    var removeStateBtn = smallBtn("Remove", "danger");
    removeStateBtn.setAttribute("aria-label", "Remove this status light");
    removeStateBtn.title = "Remove this status light";
    removeStateBtn.addEventListener("click", function () {
      var i = ed.stateAt;
      if (!simple() || !simple().states[i]) {
        return;
      }
      stopRecording();
      if (ed.picking.indexOf("state:") === 0) {
        stopPicking();
      }
      edit("", function (d) {
        d.simple.states.splice(i, 1);
      });
      // The errors named the states by their place; those moved.
      ed.errors = {};
      draw();
      if (!simple() || simple().states.length === 0) {
        partRows.base.pick.focus();
      }
    });
    add(stateHeadRow, stateHead, removeStateBtn);
    var stateBody = el("div", "lstate-body");
    add(stateCard, stateHeadRow, stateBody);

    add(simpleBox, partsCard.node, effectCard.node, ownCard.node, statesCard.node, stateCard);

    // What the keyboard shows when Commander is not running.
    var storedCard = card("lshows", "Lighting");
    var storedSeg = el("div", "seg");
    storedSeg.setAttribute("role", "group");
    storedSeg.setAttribute("aria-label", "Lighting when Commander is closed");
    var stillBtn = segBtn("This lighting without animation", function () {
      edit("stored", function (d) {
        d.stored.mode = "still";
      });
    });
    var oneBtn = segBtn("One color", function () {
      edit("stored", function (d) {
        d.stored.mode = "color";
      });
    });
    add(storedSeg, stillBtn, oneBtn);
    var storedColor = colorInput("Color when Commander is closed", function (v) {
      edit("stored", function (d) {
        d.stored.color = v;
      });
    });
    var storedColorRow = field("Color", "", storedColor);
    add(storedCard.node, storedSeg, storedColorRow);

    // The advanced view (lightadv.js): its three cards stand in the dock in
    // the places of the simple view's. Why the lighting opened there is a
    // line under the stage.
    var advBox = el("div", "ladv");
    var advReason = el("p", "lreason");
    advReason.hidden = true;

    add(dock, notSet, simpleBox, advBox, storedCard.node);

    var advHost = {
      el: el,
      keys: K,
      plugins: api.plugins,
      info: function () {
        return info;
      },
      light: function () {
        return ed.draft && ed.draft.kind === "light" ? ed.draft.light : null;
      },
      names: function () {
        return names;
      },
      edit: function (key, fn) {
        if (ed.draft && ed.draft.kind === "light") {
          edit(key, function (d) {
            fn(d.light);
          });
        }
      },
      restack: function (fn) {
        if (!ed.draft || ed.draft.kind !== "light") {
          return;
        }
        fn(ed.draft.light);
        // The errors named the layers by their place; those moved.
        ed.errors = {};
        ed.previewErrors = {};
        changed();
      },
      clear: function () {
        edit("", function (d) {
          d.kind = "none";
          d.simple = null;
          d.light = null;
        });
      },
      errors: function () {
        var out = {};
        Object.keys(ed.errors).concat(Object.keys(ed.previewErrors)).forEach(function (k) {
          out[k] = errorsFor(k);
        });
        return out;
      },
      picking: function () {
        return ed.picking;
      },
      startPicking: startPicking,
      stopPicking: stopPicking,
      redraw: function () {
        draw();
        paint();
      }
    };
    var adv = A.create(advHost);
    var sizer = A.create(advHost);
    advBox.appendChild(adv.node);

    add(work, tools, stage, advReason, previewNote, wholeErr, storedErr, dock);
    add(node, bar, problem, work);

    // A list of color pickers with add and remove. get and set reach the
    // list in a draft; control names it for its errors.
    function makeColorList(label, control, get, set) {
      var box = el("div", "lcolors");
      var list = el("div", "lcolor-list");
      var addBtn = smallBtn("Add color");
      var rows = [];
      var min = 1;
      addBtn.addEventListener("click", function () {
        edit(control, function (d) {
          var cur = get(d);
          set(d, addColor(cur, cur.length > 0 ? cur[cur.length - 1] : NEW_COLOR));
        });
      });
      add(box, list, addBtn);

      function makeRow(i) {
        var row = el("div", "lcolor-row");
        var input = colorInput(label + " " + (i + 1), function (v) {
          edit(control, function (d) {
            set(d, setColor(get(d), i, v));
          });
        });
        var remove = smallBtn("Remove");
        remove.setAttribute("aria-label", "Remove " + label.toLowerCase() + " " + (i + 1));
        remove.addEventListener("click", function () {
          edit(control, function (d) {
            set(d, removeColor(get(d), i, min));
          });
        });
        add(row, input, remove);
        return { node: row, input: input, remove: remove };
      }

      return {
        node: box,
        draw: function (colors, atLeast) {
          min = atLeast;
          if (rows.length !== colors.length) {
            rows = colors.map(function (c, i) {
              return makeRow(i);
            });
            list.replaceChildren.apply(list, rows.map(function (r) {
              return r.node;
            }));
          }
          rows.forEach(function (r, i) {
            setColorValue(r.input, colors[i]);
            r.remove.disabled = colors.length <= min;
          });
        }
      };
    }

    // The keys a control lights: "Pick keys on the picture" and the keys
    // picked, as key caps.
    function makeKeysRow(control) {
      var row = el("div", "row lkeys");
      var pickBtn = smallBtn("Select keys on the picture");
      pickBtn.addEventListener("click", function () {
        if (ed.picking === control) {
          stopPicking();
        } else {
          startPicking(control);
        }
      });
      var capsBox = el("div", "bcaps");
      var none = el("span", "muted", "No keys yet");
      add(row, pickBtn, capsBox, none);
      return {
        node: row,
        pick: pickBtn,
        draw: function (item) {
          var on = ed.picking === control;
          pickBtn.setAttribute("aria-pressed", on ? "true" : "false");
          var shown = item ? keysOf(item, names) : [];
          if (capsBox.getAttribute("data-keys") !== shown.join(" ")) {
            capsBox.setAttribute("data-keys", shown.join(" "));
            K.caps(shown, capsBox);
          }
          none.hidden = shown.length > 0;
        }
      };
    }

    // A key state in the list: its color, its name, and the key that
    // flips it.
    function makeStateItem(i) {
      var li = el("li", "");
      var b = el("button", "lstate-item");
      b.type = "button";
      var dot = el("span", "ldots");
      var body = el("span", "lstate-text");
      var name = el("span", "lstate-name");
      var caps = el("span", "bcaps");
      var noKey = el("span", "lstate-none", "None. Only a screen button can turn it on or off.");
      add(body, name, caps, noKey);
      add(b, dot, body);
      li.appendChild(b);
      b.addEventListener("click", function () {
        selectPart("states", i);
      });
      return {
        node: li,
        draw: function (st, flagged) {
          var selected = ed.stateAt === i;
          b.classList.toggle("on", selected);
          b.classList.toggle("flagged", !!flagged);
          setPressed(b, selected);
          drawDots(dot, [st.color]);
          setText(name, st.name);
          var shown = st.toggle ? st.toggle.split("+") : [];
          if (caps.getAttribute("data-keys") !== shown.join(" ")) {
            caps.setAttribute("data-keys", shown.join(" "));
            K.caps(shown, caps);
          }
          caps.hidden = shown.length === 0;
          noKey.hidden = shown.length > 0;
        }
      };
    }

    // The selected key state's settings: name, the key that flips it, the
    // keys it lights, and its color.
    function makeStateRow(i) {
      var control = "state:" + i;
      var li = el("div", "lctl");
      var nameId = nextId("l-state-");
      var nameRow = el("div", "row");
      var name = el("input", "binput");
      name.type = "text";
      name.id = nameId;
      name.autocomplete = "off";
      name.addEventListener("input", function () {
        var v = name.value;
        edit(control, function (d) {
          d.simple.states[i].name = v;
        });
      });
      // The name can be a plugin's signal, which the state then follows.
      var signal = A.signalPicker(el, "Name", api.plugins, function (v) {
        edit(control, function (d) {
          d.simple.states[i].name = v;
        });
      });
      add(nameRow, name, signal.node);

      var toggleRow = el("div", "row");
      var toggleCaps = el("div", "bcaps");
      var noKey = el("span", "muted", "None. Only a screen button can turn it on or off.");
      var recordBtn = smallBtn("Record key");
      recordBtn.addEventListener("click", function () {
        if (rec && rec.target === i) {
          stopRecording();
        } else {
          startRecording(i);
        }
      });
      var clearBtn = smallBtn("No key");
      clearBtn.addEventListener("click", function () {
        stopRecording();
        edit(control, function (d) {
          d.simple.states[i].toggle = "";
        });
      });
      add(toggleRow, toggleCaps, noKey, recordBtn, clearBtn);
      var recText = el("p", "note", "Press the key or keys that should turn this status light on and off.");
      recText.hidden = true;
      recText.setAttribute("aria-live", "polite");

      var keys = makeKeysRow(control);
      var color = colorInput("Color while the status light is on", function (v) {
        edit(control, function (d) {
          d.simple.states[i].color = v;
        });
      });
      var err = errLine();
      add(li, field("Name", nameId, nameRow), field("Key", "", toggleRow, recText),
        field("Where it lights up", "", keys.node), field("Color", "", color), err);

      return {
        node: li, name: name,
        draw: function (st, errs) {
          setValue(name, st.name);
          signal.draw(st.name);
          var recording = !!(rec && rec.target === i);
          var held = recording ? toggleRec.chord() : [];
          var shown = recording ? held : (st.toggle ? st.toggle.split("+") : []);
          if (toggleCaps.getAttribute("data-keys") !== shown.join(" ")) {
            toggleCaps.setAttribute("data-keys", shown.join(" "));
            K.caps(shown, toggleCaps);
          }
          noKey.hidden = recording || !!st.toggle;
          recText.hidden = !recording;
          setText(recordBtn, recording ? "Cancel" : "Record key");
          recordBtn.setAttribute("aria-pressed", recording ? "true" : "false");
          clearBtn.hidden = recording || !st.toggle;
          keys.draw(st);
          setColorValue(color, st.color);
          showErr(err, errs);
        }
      };
    }

    // Recording a state's key: one chord, as a button's keys are recorded.
    var rec = null; // {target: the state's index}
    var toggleRec = K.recorder({
      oneChord: true,
      onDone: function (steps) {
        var target = rec ? rec.target : -1;
        var keys = steps[0] && Array.isArray(steps[0].keys) ? steps[0].keys : [];
        if (target < 0 || keys.length === 0 || !simple() || !simple().states[target]) {
          return;
        }
        edit("state:" + target, function (d) {
          d.simple.states[target].toggle = keys.join("+");
        });
      },
      onStop: function () {
        rec = null;
        draw();
      },
      onChange: function () {
        draw();
      }
    });

    function startRecording(i) {
      if (K.stopAll) {
        K.stopAll(); // a recording in another tab ends first
      }
      stopPicking();
      rec = { target: i };
      toggleRec.start();
      draw();
    }

    function stopRecording() {
      toggleRec.stop(false);
      adv.stopRecording();
    }

    // Picking keys on the picture.

    function startPicking(control) {
      ed.picking = control;
      draw();
      paint();
    }

    function stopPicking() {
      if (ed.picking) {
        ed.picking = "";
        draw();
        paint();
      }
    }

    function simple() {
      return ed.draft && ed.draft.kind === "simple" ? ed.draft.simple : null;
    }

    // What the page shows of the draft; none of it is saved.

    // pickerOf is the control whose keys the picture picks for a part of
    // the simple view, or "" when the part has no keys.
    function pickerOf(part, at) {
      if (part === "highlight") {
        return "highlight";
      }
      return part === "states" ? "state:" + at : "";
    }

    // selectPart shows a part of the simple view in the cards beside the
    // list; at is the key state for the part "states". A recording or a
    // pick that belongs to what was shown ends.
    function selectPart(part, at) {
      var to = typeof at === "number" ? at : ed.stateAt;
      if (part !== ed.part || to !== ed.stateAt) {
        ed.part = part;
        ed.stateAt = to;
        toggleRec.stop(false);
        if (ed.picking && ed.picking !== pickerOf(part, to)) {
          ed.picking = "";
        }
      }
      draw();
      paint();
    }

    // setSituation shows the lighting in use or what the keyboard shows
    // when Commander is not running.
    function setSituation(to) {
      if (ed.situation === to) {
        return;
      }
      ed.situation = to;
      stopRecording();
      if (ed.picking) {
        ed.picking = "";
      }
      draw();
      paint();
    }

    // showStateItem scrolls the list of status lights to the selected one.
    function showStateItem() {
      var item = stItems[ed.stateAt];
      if (item && item.node.scrollIntoView) {
        item.node.scrollIntoView({ block: "nearest" });
      }
    }

    // showFirstError selects the first part of the simple view an error
    // names, so the line shows.
    function showFirstError() {
      var s = simple();
      if (!s) {
        return;
      }
      var found = "";
      controlsOf(s).forEach(function (c) {
        if (!found && (ed.errors[c] || []).length > 0) {
          found = c;
        }
      });
      if (found.indexOf("state:") === 0) {
        ed.part = "states";
        ed.stateAt = Number(found.slice(6));
      } else if (found) {
        ed.part = found;
      }
    }

    // itemOf is the keyed part of the simple view a control edits.
    function itemOf(s, control) {
      if (!s) {
        return null;
      }
      if (control === "highlight") {
        return s.highlight;
      }
      if (control.indexOf("state:") === 0) {
        return s.states[Number(control.slice(6))] || null;
      }
      return null;
    }

    canvas.addEventListener("click", function (e) {
      if (!ed.picking || !geom) {
        return;
      }
      var r = canvas.getBoundingClientRect();
      var i = ledAt(ledList(), geom, e.clientX - r.left, e.clientY - r.top);
      if (i < 0) {
        return;
      }
      var control = ed.picking;
      if (adv.isKey(control)) {
        adv.togglePick(control, i);
        return;
      }
      edit(control, function (d) {
        var item = itemOf(d.simple, control);
        if (item) {
          item.leds = toggleLed(item.leds, i);
        }
      });
    });

    // pickedLeds is the set of LEDs the picture picks for now.
    function pickedLeds() {
      if (!ed.picking) {
        return [];
      }
      if (adv.isKey(ed.picking)) {
        return adv.pickedSet(ed.picking) || [];
      }
      var item = itemOf(simple(), ed.picking);
      return item ? item.leds : [];
    }

    // The preview: frames from Commander's lighting engine, looped.

    var frames = []; // Uint8Array per frame
    var frameAt = 0;
    var frameMs = FRAME_MS;
    var animTimer = null;
    var previewTimer = null;
    var frameGen = 0;
    var geom = null;
    var drawnWidth = 0;
    var fittedFor = "";
    // playingKey is the canonical payload whose frames play ("" for none);
    // framesWanted says frames were asked for while the tab was not shown.
    var playingKey = "";
    var framesWanted = false;

    // themeColor reads a color of the current theme from the page's CSS,
    // so the picture follows the theme; fallback when there is none.
    function themeColor(name, fallback) {
      var cs = window.getComputedStyle && document.documentElement ?
        window.getComputedStyle(document.documentElement) : null;
      var v = cs && cs.getPropertyValue ? String(cs.getPropertyValue(name) || "").trim() : "";
      return v || fallback;
    }

    function ledList() {
      return info && Array.isArray(info.leds) ? info.leds : [];
    }

    function fitCanvas() {
      var width = canvas.clientWidth || 0;
      if (!(width > 0)) {
        return false;
      }
      if (width !== drawnWidth || !geom) {
        drawnWidth = width;
        geom = boardGeometry(ledList(), width, STAGE_PAD);
        if (!geom) {
          return false;
        }
        var dpr = window.devicePixelRatio || 1;
        canvas.width = Math.round(width * dpr);
        canvas.height = Math.round(geom.height * dpr);
        canvas.style.height = geom.height + "px";
      }
      return true;
    }

    function tallestCard(probe) {
      return Array.prototype.reduce.call(probe.querySelectorAll(".lsec:not(.llist):not(.lstatelist)"), function (most, box) {
        return Math.max(most, Math.ceil(box.getBoundingClientRect().height));
      }, 0);
    }

    function cardHeights() {
      var probe = el("div", "ldock");
      probe.style.cssText = "position: fixed; visibility: hidden; width: " + dock.getBoundingClientRect().width + "px;";
      dock.parentNode.appendChild(probe);
      var heights = [];
      function shown(box) {
        var c = box.cloneNode(true);
        c.hidden = false;
        return c;
      }
      function measure(middle, own) {
        probe.replaceChildren(shown(partsCard.node), shown(middle), own);
        heights.push(tallestCard(probe));
      }
      var s = simple();
      if (s) {
        [["base", baseCtl], ["ripple", rippleCtl], ["highlight", hlCtl]].forEach(function (p) {
          if (p[0] !== "base" && !s[p[0]]) {
            return;
          }
          var own = shown(ownCard.node);
          own.classList.toggle("lwide", p[0] !== "base");
          own.replaceChildren(el("h2", "label-caps", ownTitle(p[0], s)), shown(p[1]));
          if (p[0] === "base") {
            measure(effectCard.node, own);
          } else {
            probe.replaceChildren(shown(partsCard.node), own);
            heights.push(tallestCard(probe));
          }
        });
        stRows.forEach(function (r, i) {
          var own = shown(stateCard);
          setText(own.querySelector("h2"), s.states[i].name);
          own.lastChild.replaceChildren(r.node.cloneNode(true));
          measure(statesCard.node, own);
        });
      } else {
        probe.appendChild(sizer.node);
        ed.draft.light.layers.forEach(function (l, i) {
          sizer.select(i);
          sizer.draw();
          heights.push(tallestCard(probe));
        });
      }
      probe.remove();
      return heights;
    }

    function heights(page) {
      var filled = dock.classList.contains("lfill");
      dock.classList.toggle("lfill", ed.draft.kind !== "none");
      if (window.getComputedStyle(partsCard.node).overflowY !== "auto") {
        dock.classList.toggle("lfill", filled);
        return { room: 0, tallest: 0 };
      }
      var scrolled = [page].concat(Array.prototype.slice.call(dock.querySelectorAll(".lsec, .llayers, .lstates"))).map(function (n) {
        return [n, n.scrollTop];
      });
      var saving = page.querySelector(".savebar");
      var bars = [bar, saving].filter(Boolean).map(function (b) {
        var was = b.hidden;
        b.hidden = true;
        return [b, was];
      });
      var room = Math.floor(dock.getBoundingClientRect().height) - (page.scrollHeight - page.clientHeight);
      bars.forEach(function (b) {
        b[0].hidden = b[1];
      });
      var tallest = Math.max.apply(null, [0].concat(cardHeights()));
      dock.classList.toggle("lfill", filled);
      scrolled.forEach(function (s) {
        if (s[0].scrollTop !== s[1]) {
          s[0].scrollTop = s[1];
        }
      });
      return { room: room, tallest: tallest };
    }

    function fitStage() {
      var page = canvas.isConnected ? node.closest(".main") : null;
      if (!info || !ed.draft || !page || !canvas.clientWidth) {
        return;
      }
      var place = [page.clientWidth, page.clientHeight, ed.gen, ed.draft.kind].join(" ");
      if (place === fittedFor && (isDirty() || rec || ed.picking || ed.notes.length > 0)) {
        return;
      }
      canvas.style.width = "";
      var width = canvas.clientWidth;
      var full = boardGeometry(ledList(), width, STAGE_PAD);
      if (!full) {
        return;
      }
      fittedFor = place;
      canvas.style.height = full.height + "px";
      var least = Math.min(width, parseFloat(window.getComputedStyle(canvas).getPropertyValue("--lcanvas-min")) || width);
      var now = heights(page);
      var give = Math.min(Math.max(0, now.tallest - now.room), full.height * STAGE_GIVES);
      var height = full.height;
      while (width > least && height > full.height - give) {
        var lower = boardGeometry(ledList(), width - 1, STAGE_PAD).height;
        if (lower < full.height * (1 - STAGE_GIVES)) {
          break;
        }
        width -= 1;
        height = lower;
      }
      dock.style.setProperty("--dock-rest", now.room + full.height - height + "px");
      if (width < canvas.clientWidth) {
        canvas.style.width = width + "px";
        canvas.style.height = height + "px";
      }
      if (width !== drawnWidth) {
        paint();
      }
    }

    function paint() {
      var ctx = canvas.getContext ? canvas.getContext("2d") : null;
      if (!ctx || !info || !fitCanvas()) {
        return;
      }
      var dpr = window.devicePixelRatio || 1;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, drawnWidth, geom.height);
      var frame = frames.length > 0 ? frames[frameAt % frames.length] : null;
      var pickedSet = pickedLeds();
      var pickedColor = themeColor("--accent", "#00aaff");
      var edgeColor = themeColor("--line", "#222c47");
      var size = geom.unit * 0.82;
      var radius = geom.unit * 0.16;
      ledList().forEach(function (l) {
        var x = geom.ox + l.x * geom.unit - size / 2;
        var y = geom.oy + l.y * geom.unit - size / 2;
        var r = 0;
        var g = 0;
        var b = 0;
        if (frame && frame.length >= l.index * 3 + 3) {
          r = frame[l.index * 3];
          g = frame[l.index * 3 + 1];
          b = frame[l.index * 3 + 2];
        }
        ctx.beginPath();
        if (ctx.roundRect) {
          ctx.roundRect(x, y, size, size, radius);
        } else {
          ctx.rect(x, y, size, size);
        }
        ctx.fillStyle = "rgb(" + r + "," + g + "," + b + ")";
        ctx.fill();
        var on = pickedSet.indexOf(l.index) >= 0;
        ctx.lineWidth = on ? 3 : 1;
        ctx.strokeStyle = on ? pickedColor : edgeColor;
        ctx.stroke();
      });
    }

    function animate() {
      animTimer = null;
      if (!canvas.isConnected) {
        return; // the tab is not shown; show() starts it again
      }
      paint();
      if (frames.length > 1) {
        frameAt = (frameAt + 1) % frames.length;
        animTimer = setTimeout(animate, frameMs);
      }
    }

    function startAnimation() {
      if (!animTimer) {
        animate();
      }
    }

    // askFrames asks for the frames of the draft as it is now; until the
    // answer comes, and when it names errors, the old frames keep playing.
    function askFrames() {
      clearTimeout(previewTimer);
      previewTimer = null;
      if (!ed.draft || !info) {
        return;
      }
      if (!canvas.isConnected) {
        // The tab is not shown: show() asks once it is.
        framesWanted = true;
        return;
      }
      framesWanted = false;
      frameGen += 1;
      var gen = frameGen;
      var profileGen = ed.gen;
      var forSimple = simple();
      var forLight = ed.draft.kind === "light" && ed.draft.light ? ed.draft.light.layers.length : -1;
      var sent = lightPayload(ed.draft, names);
      var sentKey = canonical(sent);
      api.call("lightFrames", sent).then(function (res) {
        if (gen !== frameGen || profileGen !== ed.gen) {
          return;
        }
        res = res && typeof res === "object" ? res : {};
        setText(previewNote, "");
        previewNote.hidden = true;
        if (Array.isArray(res.errors) && res.errors.length > 0) {
          ed.fit = null;
          ed.toAdvanced = ""; // the errors show in the simple view
          ed.previewErrors = forLight >= 0 ? A.logic.errorsByLayer(res.errors, forLight) : errorsByControl(res.errors, forSimple);
          draw();
          return;
        }
        ed.fit = {
          key: sentKey,
          simple: res.simple && typeof res.simple === "object" ? res.simple : null,
          light: res.light && typeof res.light === "object" ? res.light : null
        };
        if (ed.toAdvanced && ed.toAdvanced === sentKey) {
          ed.toAdvanced = "";
          openAdvanced(res.light && typeof res.light === "object" ? copy(res.light) : null);
        }
        ed.previewErrors = {};
        if (Array.isArray(res.frames)) {
          try {
            frames = res.frames.map(function (f) {
              return decodeFrame(f, window.atob);
            });
          } catch (err) {
            frames = [];
          }
          // The same lighting keeps playing where it is.
          if (sentKey !== playingKey) {
            frameAt = 0;
            clearTimeout(animTimer);
            animTimer = null;
          }
          playingKey = frames.length > 0 ? sentKey : "";
        }
        draw();
        startAnimation();
      }, function (err) {
        if (gen !== frameGen || profileGen !== ed.gen) {
          return;
        }
        ed.toAdvanced = "";
        showErr(previewNote, [api.plainError("Could not show the preview", err)]);
        draw();
      });
    }

    function previewSoon() {
      clearTimeout(previewTimer);
      previewTimer = setTimeout(askFrames, PREVIEW_PAUSE);
    }

    function loadInfo() {
      if (info || infoAsked) {
        return;
      }
      infoAsked = true;
      api.call("lightingInfo").then(function (res) {
        if (!res || typeof res !== "object" || !Array.isArray(res.leds)) {
          infoAsked = false;
          return;
        }
        info = res;
        infoError = "";
        names = {};
        res.leds.forEach(function (l) {
          names[l.index] = str(l.name);
        });
        if (typeof res.frameMs === "number" && res.frameMs > 0) {
          frameMs = res.frameMs;
        }
        (Array.isArray(res.effects) ? res.effects : []).forEach(function (e) {
          (Array.isArray(e.settings) ? e.settings : []).forEach(function (st) {
            if (e.name === "wave" && st.name === "speed" && typeof st.default === "number") {
              defaults.speed = st.default;
            } else if (e.name === "wave" && st.name === "direction") {
              defaults.direction = str(st.default);
              if (Array.isArray(st.choices) && st.choices.length > 0) {
                directions = st.choices.slice();
              }
            } else if (e.name === "breathing" && st.name === "period") {
              var p = parseFloat(str(st.default));
              if (p >= PERIOD_FAST && p <= PERIOD_SLOW) {
                defaults.period = p;
              }
            }
          });
        });
        geom = null;
        draw();
        askFrames();
      }, function (err) {
        infoAsked = false;
        infoError = api.plainError("Could not show the preview", err);
        draw();
      });
    }

    // Drawing

    function errorsFor(control) {
      var out = (ed.errors[control] || []).slice();
      (ed.previewErrors[control] || []).forEach(function (m) {
        if (out.indexOf(m) < 0) {
          out.push(m);
        }
      });
      return out;
    }

    function drawBar() {
      var dirty = isDirty();
      var lines = [];
      var cls = "bbar-text";
      if (ed.changed) {
        lines.push(ed.taken ? words.tookPlace(ed.taken.now, ed.taken.was, api.names.inSentence("kb7")) + " Select Save to replace all lighting in " +
          (ed.taken.now || "that game profile") + " with the lighting shown here, or Discard to throw your changes away." :
          "This profile's lighting was changed outside Commander since you opened it. Select Save to keep your version, or Discard to load the outside changes.");
        cls += " warm";
      } else if (!dirty) {
        lines = ed.notes.slice();
      }
      if (ed.barError) {
        lines.push(ed.barError);
        cls += " error";
      }
      setText(barText, lines.join("\n"));
      barText.className = cls;
      bar.hidden = lines.length === 0;
      bar.classList.toggle("dirty", !!ed.changed);
    }

    function baseName(base) {
      var name = "";
      BASES.forEach(function (b) {
        if (b[0] === base) {
          name = b[1];
        }
      });
      return name;
    }

    // baseColorsOf are the colors a base effect shows: one for one color,
    // the list for a wave or breathing, none for off.
    function baseColorsOf(s) {
      if (s.base === "static") {
        return s.colors.slice(0, 1);
      }
      return s.base === "wave" || s.base === "breathing" ? s.colors.slice() : [];
    }

    // tileBar paints the bar of a base effect's tile in the colors the
    // choice has, or would have when picked.
    function tileBar(barNode, base, s) {
      var cols = baseColorsOf(s.base === base ? s : switchBase(s, base, defaults)).filter(isColor);
      var look = "";
      if (cols.length === 1 && base === "breathing") {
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

    // everywhere says whether a keyed part lights every key there is.
    function everywhere(item) {
      var all = ledList();
      return all.length > 0 && ledSet(item.leds).length === all.length;
    }

    function anyErrors(controls) {
      return controls.some(function (c) {
        return errorsFor(c).length > 0;
      });
    }

    // drawParts shows the four parts in the first card, each with its
    // summary.
    function drawParts(s) {
      partRows.base.draw(true, baseColorsOf(s), baseName(s.base), null, anyErrors(["base"]));
      var n = s.ripple ? s.ripple.colors.length : 0;
      partRows.ripple.draw(!!s.ripple, s.ripple ? s.ripple.colors : [],
        n === 1 ? "1 color" : n + " colors", null, anyErrors(["ripple"]));
      var hlKeys = s.highlight ? keysOf(s.highlight, names) : [];
      var hlAll = !!s.highlight && everywhere(s.highlight);
      partRows.highlight.draw(!!s.highlight, s.highlight ? [s.highlight.color] : [],
        hlAll ? "Everywhere" : (hlKeys.length === 0 ? "No keys yet" : ""),
        hlAll ? null : hlKeys, anyErrors(["highlight"]));
      var stNames = s.states.map(function (st) {
        return st.name.trim();
      }).filter(Boolean);
      partRows.states.draw(s.states.length > 0, s.states.slice(0, 6).map(function (st) {
        return st.color;
      }), s.states.length > 3 ? s.states.length + " status lights" : stNames.join(", "), null,
      anyErrors(s.states.map(function (st, i) {
        return "state:" + i;
      })));
    }

    function ownTitle(part, s) {
      return part === "base" ? baseName(s.base) :
        (part === "ripple" ? "Ripple when a key is pressed" : "Highlight keys");
    }

    function drawSimple(s) {
      // The part shown beside the list is one that is on.
      if ((ed.part === "ripple" && !s.ripple) || (ed.part === "highlight" && !s.highlight) ||
        (ed.part === "states" && s.states.length === 0) || !partRows[ed.part]) {
        ed.part = "base";
      }
      ed.stateAt = Math.max(0, Math.min(ed.stateAt, s.states.length - 1));
      var part = ed.part;
      drawParts(s);

      effectCard.node.hidden = part !== "base";
      ownCard.node.hidden = part === "states" || (part === "base" && !s.base);
      ownCard.node.classList.toggle("lwide", part !== "base");
      setText(ownCard.head, ownTitle(part, s));
      statesCard.node.hidden = part !== "states";

      cardBtns.forEach(function (c, i) {
        var on = s.base === BASES[i][0];
        c.setAttribute("aria-pressed", on ? "true" : "false");
        c.classList.toggle("on", on);
        tileBar(cardBars[i], BASES[i][0], s);
      });
      baseCtl.hidden = part !== "base" || !s.base;
      oneRow.hidden = s.base !== "static";
      if (s.base === "static") {
        setColorValue(oneColor, s.colors[0]);
      }
      var list = s.base === "wave" || s.base === "breathing";
      baseColors.node.hidden = !list;
      if (list) {
        baseColors.draw(s.colors, s.base === "wave" ? 2 : 1);
      }
      speedRow.hidden = !list;
      if (s.base === "wave") {
        speedIn.max = "100";
        setValue(speedIn, String(speedToSlider(s.speed)));
        speedIn.setAttribute("aria-valuetext", s.speed + " waves per second");
      } else if (s.base === "breathing") {
        speedIn.max = "90";
        setValue(speedIn, String(periodToSlider(s.period)));
        speedIn.setAttribute("aria-valuetext", s.period === 1 ? "One breath every second" :
          "One breath every " + s.period + " seconds");
      }
      dirRow.hidden = s.base !== "wave";
      if (s.base === "wave") {
        var wanted = directions.join(" ");
        if (shownDirections !== wanted) {
          shownDirections = wanted;
          dirIn.replaceChildren.apply(dirIn, directions.map(function (d) {
            var o = el("option", "", d.charAt(0).toUpperCase() + d.slice(1));
            o.value = d;
            return o;
          }));
        }
        setValue(dirIn, s.direction);
      }
      offNote.hidden = s.base !== "off";
      showErr(baseErr, errorsFor("base"));

      rippleCtl.hidden = part !== "ripple";
      if (s.ripple) {
        rippleColors.draw(s.ripple.colors, 1);
      }
      showErr(rippleErr, errorsFor("ripple"));

      hlCtl.hidden = part !== "highlight";
      if (s.highlight) {
        hl.draw(s.highlight);
        setColorValue(hlColor, s.highlight.color);
      }
      showErr(hlErr, errorsFor("highlight"));

      if (stRows.length !== s.states.length) {
        stRows = s.states.map(function (st, i) {
          return makeStateRow(i);
        });
        stItems = s.states.map(function (st, i) {
          return makeStateItem(i);
        });
        stList.replaceChildren.apply(stList, stItems.map(function (r) {
          return r.node;
        }));
      }
      stRows.forEach(function (r, i) {
        r.draw(s.states[i], errorsFor("state:" + i));
        stItems[i].draw(s.states[i], errorsFor("state:" + i).length > 0);
      });
      var shown = part === "states" ? stRows[ed.stateAt] : null;
      stateCard.hidden = !shown;
      if (shown) {
        if (stateBody.firstChild !== shown.node) {
          stateBody.replaceChildren(shown.node);
        }
        setText(stateHead, s.states[ed.stateAt].name);
      }
    }

    function drawStored(st) {
      stillBtn.setAttribute("aria-pressed", st.mode === "still" ? "true" : "false");
      oneBtn.setAttribute("aria-pressed", st.mode === "color" ? "true" : "false");
      storedColorRow.hidden = st.mode !== "color";
      setColorValue(storedColor, st.color);
      var keep = typeof st.brightness !== "number";
      keepBright.box.checked = keep;
      brightRow.hidden = keep;
      if (!keep) {
        setValue(brightIn, String(st.brightness));
        setText(brightVal, st.brightness + "%");
      }
      showErr(storedErr, errorsFor("stored"));
    }

    function draw() {
      // The texts that name the KB7, by the name it has now.
      canvas.setAttribute("aria-label", "Preview of the lighting on " + devNames.inSentence("kb7"));
      setText(keepBright.text, "Use the brightness set on " + devNames.inSentence("kb7"));
      brightHelp.say("About this setting", devNames.atStart("kb7") + " has a brightness of its own, which you change with Fn+Up and Fn+Down. With this checked, Commander leaves that brightness as it is. With it unchecked, you set the brightness here, for this profile.");
      setText(notSetText, "Commander doesn't control this profile's lighting, so " + devNames.inSentence("kb7") + " uses its own.");
      var ready = !!(ed.saved && ed.draft);
      setText(problem, ed.loadError);
      problem.hidden = !ed.loadError;
      work.hidden = !ready;
      if (ready) {
        var d = ed.draft;
        var none = d.kind === "none";
        var advanced = d.kind === "light";
        var use = ed.situation !== "stored";
        setPressed(sitUse, use);
        setPressed(sitStored, !use);
        // The view switch: there is no view to choose while no lighting is
        // set.
        var fit = advanced ? currentFit() : null;
        viewSeg.hidden = none;
        setPressed(simpleBtn, !advanced);
        setPressed(advancedBtn, advanced);
        simpleBtn.disabled = advanced && (!fit || switching());
        advancedBtn.disabled = !advanced && (switching() || !!ed.toAdvanced);
        noSimple.hidden = !advanced || !!fit;

        // The dock holds the cards of the situation and the view.
        notSet.hidden = !(none && use);
        simpleBox.hidden = !(d.kind === "simple" && use);
        storedCard.node.hidden = use;
        dock.classList.toggle("lfill", (d.kind === "simple" || advanced) && use);
        advBox.hidden = !(advanced && use);
        if (d.kind === "simple") {
          drawSimple(d.simple);
        }
        // Why the saved stack opened in Advanced; empty when it fits the
        // simple view.
        var reason = advanced && use && !ed.saved.simple ? str(ed.saved.reason) : "";
        setText(advReason, reason);
        advReason.hidden = !reason;
        if (advanced) {
          adv.draw();
        }
        // Also without lighting: one color for when Commander is not
        // running is a setting of its own.
        drawStored(d.stored);
        pickNote.hidden = !ed.picking;
        canvas.classList.toggle("picking", !!ed.picking);
        if (infoError && !info) {
          showErr(previewNote, [infoError]);
        }
        showErr(wholeErr, errorsFor(""));
      }
      drawBar();
      var dirty = isDirty();
      if (dirty !== ed.wasDirty) {
        ed.wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
      fitStage();
    }

    // edit changes the draft: fn gets it and changes it in place. control
    // names the control the change came from; its errors from the last save
    // go, as the page shows the new value.
    function edit(control, fn) {
      if (!ed.draft) {
        return;
      }
      fn(ed.draft);
      ed.toAdvanced = ""; // a stack asked for the draft before is no longer it
      delete ed.errors[control];
      // What the keyboard shows without Commander is not in the preview.
      changed(control !== "stored");
    }

    // changed is called after every change to the draft; with preview the
    // preview asks for new frames shortly.
    function changed(preview) {
      ed.notes = [];
      ed.barError = "";
      draw();
      paint();
      if (preview !== false) {
        previewSoon();
      }
    }

    // Between the views. The advanced view edits a stack; the simple view
    // its own draft. Going to Advanced turns the simple draft into its
    // stack: the saved one as Commander sent it when nothing was changed,
    // else the one the simple view writes. Going back takes the simple view
    // Commander found in the stack.

    // lightBase is a saved draft as the advanced view compares with it: a
    // simple one as its stack, as saved.
    function lightBase(b) {
      if (b.kind !== "simple" || !ed.saved || !ed.saved.light) {
        return b;
      }
      return { kind: "light", simple: null, light: copy(ed.saved.light), stored: b.stored };
    }

    // switching is whether the views cannot be switched now: while a save
    // and its reload run, the saved stack is not the one on disk yet.
    function switching() {
      return !!ed.saving || ed.reloading;
    }

    // enterAdvanced opens the simple draft in the advanced view: unchanged,
    // as the saved stack; else as the stack Commander writes for it, from
    // the last lightFrames answer for the draft or from one asked for now.
    function enterAdvanced() {
      var d = ed.draft;
      if (!d || d.kind !== "simple" || switching()) {
        return;
      }
      stopPicking();
      stopRecording();
      var unchanged = ed.base && ed.base.kind === "simple" && ed.saved && ed.saved.light &&
        canonical(lightPayload(d, names)) === canonical(lightPayload(ed.base, names));
      if (unchanged) {
        openAdvanced(copy(ed.saved.light));
        return;
      }
      var fit = fitNow();
      if (fit) {
        openAdvanced(fit.light ? copy(fit.light) : null);
        return;
      }
      if (!info) {
        return; // lightFrames needs lightingInfo first
      }
      ed.toAdvanced = canonical(lightPayload(d, names));
      draw();
      askFrames();
    }

    // openAdvanced makes stack the draft; null is no lighting.
    function openAdvanced(stack) {
      var d = ed.draft;
      if (!d || d.kind !== "simple" || switching()) {
        return;
      }
      ed.base = lightBase(ed.base);
      d.kind = stack ? "light" : "none";
      d.light = stack;
      d.simple = null;
      ed.errors = {};
      ed.previewErrors = {};
      adv.reset();
      changed();
    }

    // fitNow is lightFrames' last answer when it was for the draft as it is
    // now; else null.
    function fitNow() {
      if (!ed.fit || !ed.draft) {
        return null;
      }
      return ed.fit.key === canonical(lightPayload(ed.draft, names)) ? ed.fit : null;
    }

    // currentFit is the simple view of the draft as it is now, when the
    // last lightFrames answer was for it and has one; else null.
    function currentFit() {
      var fit = fitNow();
      return fit ? fit.simple : null;
    }

    function backToSimple() {
      var fit = currentFit();
      if (!fit || ed.draft.kind !== "light" || switching()) {
        return;
      }
      stopPicking();
      stopRecording();
      if (ed.base && ed.base.kind === "light" && ed.saved && ed.saved.simple) {
        var b = fromSaved(ed.saved);
        b.stored = ed.base.stored;
        ed.base = b;
      }
      var layers = Array.isArray(ed.draft.light.layers) ? ed.draft.light.layers : [];
      ed.errors = {};
      ed.previewErrors = {};
      edit("", function (d) {
        d.kind = "simple";
        d.simple = simpleFrom(fit, layers);
        d.light = null;
      });
    }

    // Loading and saving

    function isDirty() {
      return !!(ed.saved && ed.draft && ed.base) && differs(ed.draft, ed.base, names);
    }

    function validAnswer(res) {
      return res && typeof res === "object" && typeof res.version === "string" &&
        Object.prototype.hasOwnProperty.call(res, "light") && res.stored && typeof res.stored === "object";
    }

    // load fetches the profile's lighting. A draft that differs from what
    // was saved when the answer arrives stays; otherwise the draft becomes
    // the file.
    function load() {
      var gen = ed.gen;
      var isNewest = reading();
      return api.call("deviceLight", { device: "kb7", profile: ed.profile }).then(function (res) {
        if (gen !== ed.gen || !isNewest()) {
          return;
        }
        ed.reloading = false;
        if (!validAnswer(res)) {
          draw();
          return;
        }
        var wasDirty = isDirty();
        var fresh = !ed.saved || ed.saved.version !== res.version;
        // A user in the advanced view stays there, unless the lighting
        // changed outside Commander and the draft follows it.
        var stay = !!ed.draft && ed.draft.kind === "light" && (wasDirty || !fresh);
        ed.loadError = "";
        ed.taken = wasDirty && window.CommanderButtonDraft.replaced(ed.saved, res) || ed.taken;
        ed.saved = res;
        ed.base = fromSaved(res);
        if (stay) {
          ed.base = lightBase(ed.base);
        }
        if (!wasDirty) {
          ed.draft = copy(ed.base);
          if (fresh) {
            ed.picking = "";
            adv.reset();
          }
          // A refresh that finds the same lighting leaves the preview as
          // it plays.
          if (fresh || canonical(lightPayload(ed.draft, names)) !== playingKey) {
            askFrames();
          }
        }
        draw();
        return true;
      }, function (err) {
        if (gen !== ed.gen || !isNewest()) {
          return;
        }
        ed.reloading = false;
        ed.loadError = api.plainError("Could not read this profile's lighting", err);
        draw();
      });
    }

    function show(profile) {
      // The panel is put in the page after this call: the preview starts
      // playing once it is there.
      Promise.resolve().then(function () {
        if (framesWanted && canvas.isConnected) {
          askFrames();
        }
        startAnimation();
      });
      if (!info) {
        loadInfo();
      }
      if (profile === ed.profile) {
        return;
      }
      stopRecording();
      ed.gen += 1;
      ed.profile = profile;
      ed.saved = null;
      ed.base = null;
      ed.draft = null;
      ed.loadError = "";
      ed.notes = [];
      ed.barError = "";
      ed.changed = false;
      ed.taken = null;
      ed.errors = {};
      ed.previewErrors = {};
      ed.picking = "";
      ed.fit = null;
      ed.toAdvanced = "";
      ed.reloading = false;
      ed.part = "base";
      ed.stateAt = 0;
      adv.reset();
      frames = [];
      frameAt = 0;
      playingKey = "";
      framesWanted = false;
      draw();
      if (profile >= 0) {
        load();
      }
    }

    // refresh reads the lighting again when nothing is being edited, so a
    // change made outside Commander shows.
    // outside looks whether the file was changed outside Commander while
    // the user has unsaved edits here: the edits stay, and the bar says
    // so. Save then replaces that change, Discard loads it.
    function outside() {
      var was = ed.saved ? ed.saved.version : "";
      var p = load();
      if (p && p.then) {
        p.then(function (read) {
          if (read && ed.saved && was && ed.saved.version !== was && isDirty() && !ed.saving) {
            ed.changed = true;
            draw();
          }
        });
      }
    }

    function refresh() {
      if (!info) {
        loadInfo();
      }
      if (ed.profile < 0 || ed.saving || ed.changed) {
        return;
      }
      if (isDirty()) {
        outside();
        return;
      }
      load();
    }

    function discard() {
      if (!ed.saved) {
        return;
      }
      stopRecording();
      ed.draft = copy(ed.base);
      ed.picking = "";
      adv.reset();
      ed.changed = false;
      ed.taken = null;
      ed.errors = {};
      ed.previewErrors = {};
      changed();
    }

    // showErrors keeps the errors of a save per control.
    function showErrors(byControl) {
      ed.errors = byControl;
      ed.notes = [];
      ed.barError = "Could not save. Fix the problem in the lighting first.";
      // The lines are about the lighting in use: that is what shows.
      ed.situation = "use";
      if (ed.draft && ed.draft.kind === "light") {
        adv.showFirstError();
      } else {
        showFirstError();
      }
      draw();
      showStateItem();
    }

    // save saves the whole draft. Its Promise says whether it went through.
    // The page's own checks come first; Commander is not asked when one
    // fails.
    function save() {
      if (ed.saving) {
        return ed.saving;
      }
      if (!ed.saved || !ed.draft) {
        return Promise.resolve(false);
      }
      stopRecording();
      var bad = pageChecks(ed.draft, names);
      if (bad.length > 0) {
        var by = {};
        bad.forEach(function (e) {
          (by[e.control] = by[e.control] || []).push(e.message);
        });
        showErrors(by);
        return Promise.resolve(false);
      }
      var gen = ed.gen;
      var sent = copy(ed.draft);
      var args = lightPayload(sent, names);
      args.device = "kb7";
      args.profile = ed.profile;
      args.version = ed.saved.version;
      if (storedChanged(sent, ed.base)) {
        args.stored = storedPayload(sent.stored);
        // Only the not-running choice changed: [light] stays as written.
        if (canonical(lightPayload(sent, names)) === canonical(lightPayload(ed.base, names))) {
          delete args.simple;
          delete args.light;
        }
      }
      ed.barError = "";
      ed.saving = api.call("saveDeviceLight", args).then(function (res) {
        ed.saving = null;
        if (gen !== ed.gen) {
          return false;
        }
        res = res && typeof res === "object" ? res : {};
        if (res.ok) {
          ed.errors = {};
          ed.changed = false;
          ed.taken = null;
          ed.saved.version = str(res.version);
          ed.base = copy(sent);
          ed.notes = saveNotes(res, atRest());
          // The lighting as written. Until it is read, the views stay as
          // they are: the saved stack is not the new one yet.
          ed.reloading = true;
          draw();
          load();
          return true;
        }
        if (res.changed) {
          ed.changed = true;
          draw();
          // The file's new version, for the next Save; Discard loads it.
          load();
          return false;
        }
        if (Array.isArray(res.errors) && res.errors.length > 0) {
          showErrors(sent.kind === "light" && sent.light ?
            A.logic.errorsByLayer(res.errors, sent.light.layers.length) :
            errorsByControl(res.errors, sent.kind === "simple" ? sent.simple : null));
          return false;
        }
        ed.barError = api.plainError("Could not save", str(res.error) || "The reason is unknown");
        draw();
        return false;
      }, function (err) {
        ed.saving = null;
        if (gen === ed.gen) {
          ed.barError = api.plainError("Could not save", err);
          draw();
        }
        return false;
      });
      draw();
      return ed.saving;
    }

    window.addEventListener("resize", function () {
      geom = null;
      fitStage();
      paint();
    });
    if (typeof window.ResizeObserver === "function") {
      new window.ResizeObserver(fitStage).observe(dock);
    }

    // A theme change redraws the picture in the new theme's colors.
    if (typeof window.MutationObserver === "function" && document.documentElement) {
      new window.MutationObserver(function () {
        paint();
      }).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    }

    draw();

    return {
      node: node,
      show: show,
      refresh: refresh,
      dirty: isDirty,
      save: save,
      discard: discard,
      // stopRecording ends a key recording, for when the tab is left.
      stopRecording: stopRecording
    };
  }

  window.CommanderLighting = { create: create, logic: logic };
})();
