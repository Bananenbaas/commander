/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The G703's page: its tabs Buttons, Lighting, Pointer and Defaults. The
// tabs are one editor: one draft of the profile the mouse holds, saved with
// one call. The page never talks to the mouse; it asks Commander with the calls
// mouse, saveMouse and restoreMouseDefaults, and hands back the profile as
// it read it, with the changes. The Lighting tab also shows the Windows
// service that can leave the lamps off: its state comes from the service
// call, and only its two buttons make the switchService call. Built with
// createElement and textContent only.

(function () {
  // The device's id: the name of its tab row, and its id in the calls.
  var DEVICE = "g703";

  // The texts of the page, as decided in docs/design/g703.md.
  var LEAD = "Logitech G703 LIGHTSPEED \u00b7 wireless mouse";
  var TABS = [
    { id: "buttons", label: "Buttons" },
    { id: "lighting", label: "Lighting" },
    { id: "pointer", label: "Pointer" },
    { id: "defaults", label: "Defaults" }
  ];
  // The buttons by their place in the mouse; the first five are also the
  // mouse buttons a button can be given, by their names in the calls.
  var BUTTON_NAMES = ["Left click", "Right click", "Wheel click", "Back", "Forward", "DPI button"];
  var MOUSE_BUTTONS = ["left", "right", "middle", "back", "forward"];
  var CHOICES = [
    { kind: "mouse", label: "Mouse button" },
    { kind: "key", label: "Key" },
    { kind: "dpi", label: "DPI function" },
    { kind: "none", label: "Nothing" }
  ];
  var DPI_FUNCTIONS = [
    { dpi: "next", label: "DPI up" },
    { dpi: "previous", label: "DPI down" },
    { dpi: "cycle", label: "Cycle DPI" }
  ];
  var RECORD = "Record";
  var STOP = "Stop";
  var PRESS = "Press the key or combination";
  var CHORD = "Choose one key, with Ctrl, Shift, Alt or Win if you like.";
  var NO_STORE = "This key cannot be stored in the mouse.";
  var OTHER = "Set in other software";
  var DPI_LEVELS = "DPI levels";
  var DEFAULT_DPI = "Default DPI";
  var REPORT_RATE = "Report rate";
  // The Lighting tab. A mode the mouse holds that Commander does not know
  // shows as set in other software.
  var ZONE_NAMES = ["Logo", "Scroll wheel"];
  var EFFECT = "Effect";
  var EFFECTS = [
    { effect: "off", label: "Off" },
    { effect: "color", label: "One color" },
    { effect: "cycle", label: "Color cycle" },
    { effect: "breathing", label: "Breathing" }
  ];
  var COLOR = "Color";
  var SPEED = "Speed";
  var SLOW = "Slow";
  var FAST = "Fast";
  var BRIGHTNESS = "Brightness";
  var SAME_AS_LOGO = "Same as the logo";
  // The two parts of the tab: the lighting in use, and the lighting while
  // the mouse lies still, as approved in docs/design/g703-lighting.md.
  var IN_USE = "In use";
  var STILL = "While lying still";
  var STILL_NOTE = "When the G703 lies still, it switches to this lighting. When you move it, the lighting in use comes back. The G703 keeps the times itself, so they also work without Commander.";
  var STILL_KINDS = [
    { kind: "dimmed", label: "Dimmed" },
    { kind: "own", label: "Lighting of its own" },
    { kind: "off", label: EFFECTS[0].label } // Off
  ];
  // The two times the mouse keeps for lying still, as approved in
  // docs/design/g703-lighting.md ("Idle times"): how long until it dims
  // the lighting, and how long after that until it switches the lighting
  // off. Only these four were tried on a mouse; a time the mouse holds
  // that is not among them is offered beside them, said by idleLine. The
  // two choices stand under the heading of the lighting while lying still.
  var IDLE_DIM = "Dim the lighting after";
  var IDLE_OFF = "Switch the lighting off after another";
  var IDLE_TIMES = [
    { seconds: 60, label: "1 minute" },
    { seconds: 120, label: "2 minutes" },
    { seconds: 300, label: "5 minutes" },
    { seconds: 600, label: "10 minutes" }
  ];
  // The third card of the Lighting tab, as approved in
  // docs/design/window-redesign.md: the two times and their explanation.
  var IDLE_HEAD = "Idle times";
  // The effects as tiles, in the order the KB7's Lighting tab has them:
  // One color first, Off last.
  var TILE_ORDER = ["color", "cycle", "breathing", "off"];
  var DYNAMIC_LIGHTING = "While Windows Dynamic Lighting is on, it controls the lighting of the G703 instead. It is in the Windows settings under Personalization.";
  // The Logitech LampArray Service, a Windows service that comes with
  // G HUB, as approved in docs/design/g703-lighting.md: the note with its
  // button while it runs, and in the same place a line with the way back
  // while it is switched off.
  var SERVICE_RUNNING = "The Logitech LampArray Service is running. It came with G HUB and can leave the lighting of the G703 off.";
  var SERVICE_OFF = "Switch the service off";
  var SERVICE_OFF_NOTE = "Windows asks for permission. The service stops and no longer starts with Windows. You need it only to control Logitech devices from Windows Dynamic Lighting.";
  var SERVICE_OFF_DONE = "The Logitech LampArray Service is off. The G703 controls its own lighting again.";
  var SERVICE_OFF_FAILED = "The service could not be switched off. Nothing was changed.";
  var SERVICE_IS_OFF = "The Logitech LampArray Service is switched off.";
  var SERVICE_ON = "Switch the service back on";
  var SERVICE_ON_DONE = "The Logitech LampArray Service is on again and starts with Windows.";
  var SERVICE_ON_FAILED = "The service could not be switched back on. Nothing was changed.";
  // The tooltip and the name of the "?" button in both states, which opens
  // the section about the service on the help page in the browser.
  var SERVICE_HELP = "About this service";
  var SERVICE_MORE = "{note} Click to read more.";
  var CYCLE_SLOW = 20; // seconds per color cycle at the slow end of the slider
  var CYCLE_FAST = 1;
  var BREATH_SLOW = 10; // seconds per breath at the slow end of the slider
  var BREATH_FAST = 1;
  var SAVED = "Saved to the G703. It works without Commander, also on another computer.";
  var GHUB = "G HUB is running and controls the G703. Close G HUB to change the G703 here.";
  var NOT_FOUND = "G703 not connected. Switch it on, or plug in its receiver.";
  var UNREADABLE = "Could not read the profile in the G703. Restore the default settings to use it here.";
  var CHANGED = "The G703 was changed outside Commander since you opened it. Its current settings are shown.";
  var READ_BACK = "Could not save. The G703 did not accept the changes. Nothing has been changed.";
  var NO_DEFAULTS = "Commander saves the default settings the first time it saves to the G703.";
  var DEFAULTS = "Default settings: the G703 as it was before using Commander.";
  var RESTORE = "Restore default settings";
  var ASK = "Restore the default settings of the G703? The buttons, lighting and pointer settings go back to how they were before using Commander.";
  var CANCEL = "Cancel";
  var RESTORED = "The G703 has been restored to its default settings.";

  // The leads of an error, as the other pages word them.
  var LEAD_READ = "Could not read the G703";
  var LEAD_SAVE = "Could not save";
  var LEAD_RESTORE = "Could not restore the default settings";

  var MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  var MAX_LEVELS = 5;

  // The modifier keys of a recorded chord, and the keys the mouse cannot
  // store: the media keys.
  var MODIFIERS = {
    LCtrl: "ctrl", RCtrl: "ctrl", LShift: "shift", RShift: "shift",
    LAlt: "alt", RAlt: "alt", LWin: "win", RWin: "win"
  };
  var MOD_CAPS = [["ctrl", "LCtrl"], ["shift", "LShift"], ["alt", "LAlt"], ["win", "LWin"]];
  var MEDIA = ["VolumeUp", "VolumeDown", "Mute", "PlayPause", "NextTrack", "PrevTrack", "StopMedia"];

  // Plain functions, no page involved.

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  function copy(v) {
    return v === undefined || v === null ? null : JSON.parse(JSON.stringify(v));
  }

  // leadLine is the line under the heading: the battery joins it when
  // Commander knows it.
  function leadLine(info) {
    if (info && info.found && typeof info.battery === "number") {
      return LEAD + " \u00b7 battery " + info.battery + "%";
    }
    return LEAD;
  }

  // splitChord takes a recorded chord apart: the one key, and Ctrl, Shift,
  // Alt and Win, either side. A chord the mouse cannot hold gives the
  // reason instead: {error}.
  function splitChord(names) {
    var out = { key: "", ctrl: false, shift: false, alt: false, win: false };
    var others = [];
    (Array.isArray(names) ? names : []).forEach(function (n) {
      if (Object.prototype.hasOwnProperty.call(MODIFIERS, n)) {
        out[MODIFIERS[n]] = true;
      } else if (others.indexOf(n) < 0) {
        others.push(n);
      }
    });
    if (others.length !== 1) {
      return { error: CHORD };
    }
    if (MEDIA.indexOf(others[0]) >= 0) {
      return { error: NO_STORE };
    }
    out.key = others[0];
    return out;
  }

  function label(list, field, value) {
    for (var i = 0; i < list.length; i++) {
      if (list[i][field] === value) {
        return list[i].label;
      }
    }
    return "";
  }

  // keyNames are the key caps of a key binding: the modifiers, then the key.
  function keyNames(b) {
    var names = [];
    MOD_CAPS.forEach(function (m) {
      if (b[m[0]]) {
        names.push(m[1]);
      }
    });
    if (str(b.key)) {
      names.push(b.key);
    }
    return names;
  }

  function keyWords(name) {
    var keys = window.CommanderKeys;
    return keys && keys.keyWords ? keys.keyWords(name).replace(/^Left /, "") : name;
  }

  // bindingLine says in words what a button does: "Key: Scroll Lock".
  function bindingLine(b) {
    b = b || {};
    var kind = str(b.kind);
    if (kind === "mouse") {
      var i = MOUSE_BUTTONS.indexOf(b.button);
      return i >= 0 ? label(CHOICES, "kind", "mouse") + ": " + BUTTON_NAMES[i] : OTHER;
    }
    if (kind === "key" && str(b.key)) {
      return label(CHOICES, "kind", "key") + ": " + keyNames(b).map(keyWords).join(" + ");
    }
    if (kind === "dpi" && label(DPI_FUNCTIONS, "dpi", b.dpi)) {
      return label(CHOICES, "kind", "dpi") + ": " + label(DPI_FUNCTIONS, "dpi", b.dpi);
    }
    if (kind === "none") {
      return label(CHOICES, "kind", "none");
    }
    return OTHER;
  }

  // sameBinding: two bindings do the same.
  function sameBinding(a, b) {
    a = a || {};
    b = b || {};
    if (a.kind !== b.kind) {
      return false;
    }
    switch (a.kind) {
      case "mouse":
        return a.button === b.button;
      case "key":
        return a.key === b.key && !!a.ctrl === !!b.ctrl && !!a.shift === !!b.shift &&
          !!a.alt === !!b.alt && !!a.win === !!b.win;
      case "dpi":
        return a.dpi === b.dpi;
    }
    return true;
  }

  // sameProfile: the two profiles hold the same settings.
  function sameProfile(a, b) {
    if (!a || !b) {
      return a === b;
    }
    var da = Array.isArray(a.dpi) ? a.dpi : [];
    var db = Array.isArray(b.dpi) ? b.dpi : [];
    var ba = Array.isArray(a.buttons) ? a.buttons : [];
    var bb = Array.isArray(b.buttons) ? b.buttons : [];
    if (a.reportRate !== b.reportRate || a.defaultStep !== b.defaultStep ||
      da.length !== db.length || ba.length !== bb.length) {
      return false;
    }
    for (var i = 0; i < da.length; i++) {
      if (da[i] !== db[i]) {
        return false;
      }
    }
    for (var j = 0; j < ba.length; j++) {
      if (!sameBinding(ba[j], bb[j])) {
        return false;
      }
    }
    if (!sameIdle(a.idle, b.idle)) {
      return false;
    }
    return sameLighting(a.lighting, b.lighting) && sameStill(a.still, b.still);
  }

  // sameIdle: two pairs of idle times are the same.
  function sameIdle(a, b) {
    if (!a || !b) {
      return !a === !b;
    }
    return a.dimAfter === b.dimAfter && a.offAfter === b.offAfter;
  }

  // idleLine says an idle time in seconds: one of the four as its choice
  // says it, any other as whole minutes ("4 minutes") when it is that, or
  // else in seconds ("90 seconds").
  function idleLine(seconds) {
    var known = label(IDLE_TIMES, "seconds", seconds);
    if (known) {
      return known;
    }
    var s = Number(seconds);
    if (s > 0 && s % 60 === 0) {
      return s / 60 + " minutes";
    }
    return s === 1 ? "1 second" : s + " seconds";
  }

  // idleChoices are the choices of an idle time as {value, label}, the
  // shortest first: the four, and each time given that is not among them
  // (the one the mouse holds, the one the draft holds), so that opening and
  // saving the page never changes a time by itself.
  function idleChoices() {
    var all = IDLE_TIMES.map(function (t) {
      return t.seconds;
    });
    for (var i = 0; i < arguments.length; i++) {
      var s = arguments[i];
      if (typeof s === "number" && isFinite(s) && all.indexOf(s) < 0) {
        all.push(s);
      }
    }
    all.sort(function (a, b) {
      return a - b;
    });
    return all.map(function (s) {
      return { value: s, label: idleLine(s) };
    });
  }

  // sameStill: two settings of the lighting while still light the same:
  // Dimmed by its brightness, a lighting of its own by its zones.
  function sameStill(a, b) {
    if (!a || !b) {
      return !a === !b;
    }
    if (a.kind !== b.kind) {
      return false;
    }
    switch (a.kind) {
      case "dimmed":
        return a.brightness === b.brightness;
      case "own":
        return sameLighting(a.zones, b.zones);
    }
    return true;
  }

  // sameZone: two zones of the lighting light the same: the fields of
  // their effect.
  function sameZone(a, b) {
    a = a || {};
    b = b || {};
    if (a.effect !== b.effect) {
      return false;
    }
    switch (a.effect) {
      case "color":
        return str(a.color).toUpperCase() === str(b.color).toUpperCase() && a.brightness === b.brightness;
      case "cycle":
        return a.periodMs === b.periodMs && a.brightness === b.brightness;
      case "breathing":
        return str(a.color).toUpperCase() === str(b.color).toUpperCase() && a.periodMs === b.periodMs && a.brightness === b.brightness;
    }
    return true;
  }

  function sameLighting(a, b) {
    a = Array.isArray(a) ? a : [];
    b = Array.isArray(b) ? b : [];
    if (a.length !== b.length) {
      return false;
    }
    for (var i = 0; i < a.length; i++) {
      if (!sameZone(a[i], b[i])) {
        return false;
      }
    }
    return true;
  }

  // wheelLikeLogo: the scroll wheel lights as the logo does, with an effect
  // the page can set.
  function wheelLikeLogo(lighting) {
    return Array.isArray(lighting) && lighting.length === 2 && !!lighting[0] &&
      lighting[0].effect !== "other" && sameZone(lighting[0], lighting[1]);
  }

  // cycleLine says the speed of a color cycle: "One cycle every 8 seconds",
  // "One cycle every second" for 1. A speed set in other software is said as
  // it is.
  function cycleLine(periodMs) {
    var s = Math.round(Number(periodMs) / 100) / 10;
    return s === 1 ? "One cycle every second" : "One cycle every " + s + " seconds";
  }

  // breathLine says the speed of a breathing: "One breath every 4 seconds",
  // "One breath every second" for 1.
  function breathLine(periodMs) {
    var s = Math.round(Number(periodMs) / 100) / 10;
    return s === 1 ? "One breath every second" : "One breath every " + s + " seconds";
  }

  // speedLine says the speed of a zone's effect.
  function speedLine(effect, periodMs) {
    return effect === "breathing" ? breathLine(periodMs) : cycleLine(periodMs);
  }

  // speedEnds are the ends of an effect's speed slider in seconds: a
  // color cycle 20 to 1, a breathing 10 to 1; null for an effect without
  // a speed.
  function speedEnds(effect) {
    switch (effect) {
      case "cycle":
        return { slow: CYCLE_SLOW, fast: CYCLE_FAST };
      case "breathing":
        return { slow: BREATH_SLOW, fast: BREATH_FAST };
    }
    return null;
  }

  // The speed slider: whole seconds, the slow end at Slow (0) to the fast
  // end at Fast; for a color cycle 20 s at 0 to 1 s at 19. A speed outside
  // the range sits at the nearest end. ends is a color cycle's when
  // left out.
  function periodToSlider(periodMs, ends) {
    ends = ends || speedEnds("cycle");
    var s = Math.round(Number(periodMs) / 1000);
    if (!isFinite(s)) {
      s = ends.slow;
    }
    return ends.slow - Math.min(ends.slow, Math.max(ends.fast, s));
  }

  function sliderToPeriod(v, ends) {
    ends = ends || speedEnds("cycle");
    var n = Math.round(Number(v));
    if (!isFinite(n)) {
      n = 0;
    }
    return (ends.slow - Math.min(ends.slow - ends.fast, Math.max(0, n))) * 1000;
  }

  // fitPeriod is the speed a zone takes when its effect changes to effect:
  // the speed it has when the effect's slider offers it, or when the zone
  // held that effect at that speed in the mouse (held); otherwise the
  // nearest speed the slider offers.
  function fitPeriod(effect, periodMs, held) {
    var ends = speedEnds(effect);
    if (!ends) {
      return periodMs;
    }
    var s = Number(periodMs) / 1000;
    if (s === Math.round(s) && s >= ends.fast && s <= ends.slow) {
      return periodMs;
    }
    if (held && held.effect === effect && held.periodMs === periodMs) {
      return periodMs;
    }
    return sliderToPeriod(periodToSlider(periodMs, ends), ends);
  }

  function brightnessLine(n) {
    return n + " %";
  }

  // refusalLine is the line for a call Commander refused, by its code.
  // Commander's own sentence is used for a code the page has none for;
  // lead is the start of the line when that is empty too.
  function refusalLine(code, error, lead) {
    switch (code) {
      case "notFound":
        return NOT_FOUND;
      case "ghub":
        return GHUB;
      case "changed":
        return CHANGED;
      case "unreadable":
        return UNREADABLE;
      case "noDefaults":
        return NO_DEFAULTS;
      case "readBack":
        if (lead === LEAD_SAVE || !lead) {
          return READ_BACK;
        }
    }
    return str(error) || (lead || LEAD_SAVE) + ".";
  }

  // dateLine turns "2026-11-30" into "30 Nov 2026"; anything else gives "".
  function dateLine(taken) {
    var m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(str(taken));
    if (!m) {
      return "";
    }
    var month = MONTHS[Number(m[2]) - 1];
    if (!month) {
      return "";
    }
    return Number(m[3]) + " " + month + " " + m[1];
  }

  // savedLine is the line about the default settings.
  function savedLine(info) {
    var d = info && info.defaults;
    if (!d || !d.exists) {
      return NO_DEFAULTS;
    }
    var date = dateLine(d.taken);
    return date ? "Saved " + date : "";
  }

  // snap brings a DPI value onto what the mouse offers as a range.
  function snap(v, c) {
    var n = Math.round(Number(v));
    if (!isFinite(n)) {
      return c.min;
    }
    n = Math.min(Math.max(n, c.min), c.max);
    n = c.min + Math.round((n - c.min) / c.step) * c.step;
    return Math.min(n, c.max);
  }

  // choicesOf is what the mouse offers for the DPI levels, or null when it
  // is not known: {values} or {min, max, step}.
  function choicesOf(info) {
    var c = info && info.dpiChoices;
    if (!c || typeof c !== "object") {
      return null;
    }
    if (Array.isArray(c.values) && c.values.length > 0) {
      return { values: c.values.slice() };
    }
    if (typeof c.min === "number" && typeof c.max === "number" && typeof c.step === "number" && c.step > 0 && c.max > c.min) {
      return { min: c.min, max: c.max, step: c.step };
    }
    return null;
  }

  var logic = {
    leadLine: leadLine,
    splitChord: splitChord,
    bindingLine: bindingLine,
    sameProfile: sameProfile,
    sameZone: sameZone,
    sameStill: sameStill,
    sameIdle: sameIdle,
    idleLine: idleLine,
    idleChoices: idleChoices,
    wheelLikeLogo: wheelLikeLogo,
    cycleLine: cycleLine,
    breathLine: breathLine,
    speedEnds: speedEnds,
    periodToSlider: periodToSlider,
    sliderToPeriod: sliderToPeriod,
    fitPeriod: fitPeriod,
    refusalLine: refusalLine,
    dateLine: dateLine,
    savedLine: savedLine,
    snap: snap
  };

  // The page. api: call, el, str, plainError, onDirtyChange, tabBar,
  // setWork and keys (keys.js). refresh reads the mouse again; the window
  // calls it when the page is opened, when the window gets the focus while
  // the page shows, and when Commander has just found the mouse.

  function createMouse(api) {
    var el = api.el;
    var keys = api.keys || null;

    var pg = {
      info: null, // the answer of the mouse call
      draft: null, // the profile with the user's changes
      tab: "buttons",
      loadError: "",
      running: "", // the call that runs: "mouse", "save" or "restore"
      gen: 0, // counts reads, so an overtaken answer is ignored
      note: "", // the line after a save or a restore
      error: "", // why the last save or restore did not go through
      asking: false, // the question before restoring shows
      view: {}, // button: the choice shown while it has no binding of that kind yet
      rec: -1, // the button a key is recorded for
      recError: {}, // button: why the last recorded chord cannot be used
      same: false, // the scroll wheel follows the logo
      stillSame: false, // the same, in the lighting of its own while still
      service: "none", // the service as Commander read it: "running", "off" or "none"
      serviceGen: 0, // counts reads of the service, as gen does for the mouse
      switching: false, // a switch of the service runs
      wasDirty: false,
      // What the Buttons and Lighting tabs show, kept in the page only: the
      // selected button (-1: the first that can be changed), the
      // situation ("use" or "still") and the selected zone.
      button: -1,
      sit: "use",
      zone: 0,
      stage: null // the stage on the page now, so it can be let go
    };

    // The nodes that stay, so what they say is announced once.
    var node = el("div", "mpedit");
    var banner = el("div", "banner");
    banner.setAttribute("role", "alert");
    var bannerText = el("p", "");
    banner.appendChild(bannerText);
    var absent = el("p", "pline", NOT_FOUND);
    var status = el("p", "note");
    status.setAttribute("aria-live", "polite");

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

    function btn(cls, text, key, onClick) {
      var b = el("button", cls, text);
      b.type = "button";
      b.setAttribute("data-key", key);
      b.addEventListener("click", function () {
        if (!b.disabled && b.getAttribute("aria-disabled") !== "true") {
          onClick();
        }
      });
      return b;
    }

    // inside says whether n is in the page.
    function inside(n) {
      while (n) {
        if (n === node) {
          return true;
        }
        n = n.parentNode;
      }
      return false;
    }

    // What the mouse is now

    function found() {
      return !!(pg.info && pg.info.found);
    }

    function ghub() {
      return found() && pg.info.inCharge === "ghub";
    }

    function profile() {
      return found() && pg.info.profile && typeof pg.info.profile === "object" ? pg.info.profile : null;
    }

    // writing: a call that writes to the mouse runs.
    function writing() {
      return pg.running === "save" || pg.running === "restore";
    }

    // locked: nothing can be changed now. A read that runs locks nothing:
    // its answer keeps a draft with changes.
    function locked() {
      return ghub() || writing() || !profile();
    }

    function isDirty() {
      return !!profile() && !!pg.draft && !sameProfile(pg.draft, profile());
    }

    function fixedButton(i, b) {
      return i === 0 || i === 1 || !!(b && b.fixed);
    }

    // Changes

    // tell lets the window know whether there are changes, and has it draw
    // the heading's line again.
    function tell() {
      var dirty = isDirty();
      pg.wasDirty = dirty;
      if (api.onDirtyChange) {
        api.onDirtyChange(dirty);
      }
    }

    // changed is called after every change to the draft.
    function changed() {
      pg.note = "";
      pg.error = "";
      draw();
      if (isDirty() !== pg.wasDirty) {
        tell();
      }
    }

    function setButton(i, b) {
      if (locked() || !pg.draft || fixedButton(i, pg.draft.buttons[i])) {
        return;
      }
      pg.draft.buttons[i] = b;
      delete pg.view[i];
      delete pg.recError[i];
      changed();
    }

    // choose takes a choice of what button i does. Key keeps what the
    // button does until a key is recorded.
    function choose(i, kind) {
      var b = pg.draft && pg.draft.buttons[i];
      if (locked() || !b || (b.kind === kind && !pg.view[i])) {
        return;
      }
      var held = profile().buttons[i];
      if (kind === "mouse") {
        // The button's own function, else Wheel click.
        setButton(i, { kind: "mouse", button: held.kind === "mouse" ? held.button : MOUSE_BUTTONS[i <= 4 ? i : 2] });
      } else if (kind === "dpi") {
        setButton(i, { kind: "dpi", dpi: held.kind === "dpi" ? held.dpi : "cycle" });
      } else if (kind === "none") {
        setButton(i, { kind: "none" });
      } else if (kind === "key") {
        if (held.kind === "key") {
          setButton(i, copy(held));
          return;
        }
        // Back to what the mouse holds, until a key is recorded.
        pg.draft.buttons[i] = copy(held);
        pg.view[i] = "key";
        delete pg.recError[i];
        changed();
      }
    }

    // Recording a key

    var recorder = keys && keys.recorder ? keys.recorder({
      oneChord: true,
      onDone: function (steps) {
        var i = pg.rec;
        var chord = steps && steps[0] && Array.isArray(steps[0].keys) ? steps[0].keys : [];
        if (i < 0 || chord.length === 0) {
          return;
        }
        var got = splitChord(chord);
        if (got.error) {
          pg.recError[i] = got.error;
          return;
        }
        setButton(i, { kind: "key", key: got.key, ctrl: got.ctrl, shift: got.shift, alt: got.alt, win: got.win });
      },
      onStop: function () {
        pg.rec = -1;
        draw();
      },
      onChange: function () {
        draw();
      }
    }) : null;

    function startRecording(i) {
      if (!recorder || locked()) {
        return;
      }
      stopRecording();
      pg.rec = i;
      delete pg.recError[i];
      recorder.start();
      draw();
    }

    // stopRecording drops a recording that runs, for when the page is left.
    function stopRecording() {
      if (recorder && recorder.running()) {
        recorder.stop(false);
      }
      if (pg.rec >= 0) {
        pg.rec = -1;
        draw();
      }
    }

    // The stage of the Buttons and Lighting tabs: the picture of the mouse
    // (mousepic.js) with a summary per part. A summary is a row as a part of
    // the KB7's Lighting tab has: the part's name over what it does. One
    // that can be selected is a button; key is "b" and the button's number,
    // or "l" and the zone's.

    var PIC = window.CommanderMousePic || null;
    var MODEL = PIC ? PIC.MODELS[DEVICE] : null;

    function partRow(key, title, sum, on, onPick, cls) {
      var row = el("div", "lpart" + (on ? " on" : "") + (cls ? " " + cls : ""));
      var pick = el(onPick ? "button" : "div", "lpart-name");
      if (onPick) {
        pick.type = "button";
        pick.setAttribute("data-key", "mp:part:" + key);
        pick.setAttribute("aria-pressed", on ? "true" : "false");
        pick.addEventListener("click", onPick);
      }
      var name = el("span", "lpart-title", title);
      name.id = "mp-part-" + key;
      var line = el("span", "lpart-sum");
      sum.forEach(function (n) {
        line.appendChild(n);
      });
      add(pick, name, line);
      row.appendChild(pick);
      return row;
    }

    // dot is a color dot of a summary; a color cycle shows its colors.
    function dot(color, cycle) {
      var d = el("span", "ldot");
      if (cycle && PIC) {
        d.style.background = PIC.cycleLook();
      } else {
        d.style.backgroundColor = /^#[0-9A-F]{6}$/i.test(str(color)) ? color : "transparent";
      }
      var box = el("span", "ldots");
      box.appendChild(d);
      return box;
    }

    // picStage makes the stage. items: [{key, node}]; selected: the key of
    // the selected part; pickable: the keys a click on the picture selects.
    function picStage(items, selected, pickable, onPick) {
      var card = el("div", "lstage mpstagecard");
      if (!PIC || !MODEL) {
        var list = el("div", "lpartlist mpnopic");
        items.forEach(function (it) {
          list.appendChild(it.node);
        });
        card.appendChild(list);
        return card;
      }
      var st = PIC.stage(MODEL, { items: items, lit: litLamps(), selected: selected, pickable: pickable, onPick: onPick });
      pg.stage = st;
      card.appendChild(st.node);
      return card;
    }

    // The Buttons tab: the mouse with each button and what it does, and
    // under it the card of the selected button.

    function buttonCount() {
      return Math.min(BUTTON_NAMES.length, pg.draft.buttons.length);
    }

    // selectedButton is the selected button; at first the first one that
    // can be changed.
    function selectedButton() {
      var n = buttonCount();
      if (pg.button >= 0 && pg.button < n) {
        return pg.button;
      }
      for (var i = 0; i < n; i++) {
        if (!fixedButton(i, pg.draft.buttons[i])) {
          return i;
        }
      }
      return 0;
    }

    // selectButton selects button i. A recording for another button ends,
    // as its Stop is no longer in view.
    function selectButton(i) {
      if (i === selectedButton()) {
        return;
      }
      pg.button = i;
      if (pg.rec >= 0 && pg.rec !== i) {
        stopRecording();
      }
      draw();
    }

    // buttonRow is the card of button i: its name, the choice of what it
    // does, and what the choice needs.
    function buttonRow(i) {
      var b = pg.draft.buttons[i] || {};
      var row = el("div", "lsec mpbtncard");
      var name = el("h3", "label-caps", BUTTON_NAMES[i]);
      name.id = "mp-name-" + i;
      var body = el("div", "mpbody");
      add(row, name, body);
      // Left click and Right click keep their function: no control is made for them.
      if (fixedButton(i, b)) {
        body.appendChild(el("p", "mpfixed", bindingLine(b)));
        return row;
      }
      var off = locked();
      var shown = pg.view[i] || (bindingLine(b) === OTHER ? "" : b.kind);
      var seg = el("div", "seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-labelledby", name.id);
      CHOICES.forEach(function (c) {
        var s = btn("", c.label, "mp:choice:" + i + ":" + c.kind, function () {
          choose(i, c.kind);
        });
        s.setAttribute("aria-pressed", shown === c.kind ? "true" : "false");
        s.disabled = off;
        seg.appendChild(s);
      });
      body.appendChild(seg);
      var detail = el("div", "mpdetail");
      if (shown === "") {
        detail.appendChild(el("span", "mpother", OTHER));
      } else if (shown === "mouse") {
        detail.appendChild(pick("mp:button:" + i, BUTTON_NAMES[i], BUTTON_NAMES.slice(0, 5).map(function (n, j) {
          return { value: MOUSE_BUTTONS[j], label: n };
        }), b.button, off, function (v) {
          setButton(i, { kind: "mouse", button: v });
        }));
      } else if (shown === "dpi") {
        detail.appendChild(pick("mp:dpi:" + i, BUTTON_NAMES[i], DPI_FUNCTIONS.map(function (f) {
          return { value: f.dpi, label: f.label };
        }), b.dpi, off, function (v) {
          setButton(i, { kind: "dpi", dpi: v });
        }));
      } else if (shown === "key") {
        var recording = pg.rec === i && recorder && recorder.running();
        var capsBox = el("span", "bcaps");
        var names = recording ? recorder.chord() : (b.kind === "key" ? keyNames(b) : []);
        if (keys && keys.caps) {
          keys.caps(names, capsBox);
        }
        if (names.length > 0) {
          detail.appendChild(capsBox);
        }
        if (recorder) {
          var rec = btn("bsmall", recording ? STOP : RECORD, "mp:record:" + i, function () {
            if (pg.rec === i && recorder.running()) {
              recorder.stop(true);
            } else {
              startRecording(i);
            }
          });
          rec.setAttribute("aria-pressed", recording ? "true" : "false");
          rec.setAttribute("aria-describedby", name.id);
          rec.disabled = off;
          detail.appendChild(rec);
        }
        if (recording) {
          var press = el("span", "mppress", PRESS);
          detail.appendChild(press);
        }
      }
      if (detail.childNodes.length > 0) {
        body.appendChild(detail);
      }
      if (pg.recError[i]) {
        body.appendChild(el("p", "note error", pg.recError[i]));
      }
      return row;
    }

    // pick makes a select of options {value, label}; a value that is not
    // among them is shown as what it is.
    function pick(key, name, options, value, off, onPick) {
      var s = el("select", "binput");
      s.setAttribute("data-key", key);
      s.setAttribute("aria-label", name);
      var has = false;
      options.forEach(function (o) {
        var opt = el("option", "", o.label);
        opt.value = String(o.value);
        if (o.value === value) {
          has = true;
        }
        s.appendChild(opt);
      });
      if (!has && value !== undefined && value !== null && value !== "") {
        var extra = el("option", "", String(value));
        extra.value = String(value);
        s.insertBefore(extra, s.firstChild);
      }
      s.value = String(value);
      s.disabled = off;
      s.addEventListener("change", function () {
        var v = s.value;
        var o = options.filter(function (x) {
          return String(x.value) === v;
        })[0];
        if (o) {
          onPick(o.value);
        }
      });
      return s;
    }

    function buttonsTab() {
      var sel = selectedButton();
      var items = [];
      var keys = [];
      for (var i = 0; i < buttonCount(); i++) {
        (function (i) {
          var b = pg.draft.buttons[i] || {};
          // A button that keeps its function says so as the page did: in
          // muted words, on a row with a dashed edge.
          var row = partRow("b" + i, BUTTON_NAMES[i], [el("span", "lpart-text", bindingLine(b))], i === sel, function () {
            selectButton(i);
          }, fixedButton(i, b) ? "mpfixedpart" : "");
          items.push({ key: "b" + i, node: row });
          keys.push("b" + i);
        })(i);
      }
      var work = el("div", "mpwork");
      var dock = el("div", "ldock mpdock mpbtndock");
      dock.appendChild(buttonRow(sel));
      add(work, picStage(items, "b" + sel, keys, function (key) {
        selectButton(Number(key.slice(1)));
      }), dock);
      return [work];
    }

    // The Lighting tab: the logo and the scroll wheel in use, and while the
    // mouse lies still. The draft holds both zones of each part (part "use"
    // or "still"); while the scroll wheel follows the logo it is a copy of
    // it.

    function zonesOf(z) {
      return Array.isArray(z) && z.length === 2 && z[0] && z[1] ? z : null;
    }

    function zones(part) {
      if (part === "still") {
        return zonesOf(pg.draft && pg.draft.still && pg.draft.still.zones);
      }
      return zonesOf(pg.draft && pg.draft.lighting);
    }

    // heldZone is zone i of a part as the mouse holds it.
    function heldZone(part, i) {
      var p = profile();
      var z = part === "still" ? zonesOf(p && p.still && p.still.zones) : zonesOf(p && p.lighting);
      return z ? z[i] : null;
    }

    function following(part) {
      return part === "still" ? pg.stillSame : pg.same;
    }

    // follow sets whether the scroll wheel follows the logo in each part,
    // from the draft as it is.
    function follow() {
      pg.same = wheelLikeLogo(zones("use"));
      pg.stillSame = wheelLikeLogo(zones("still"));
    }

    function setZone(part, i, f) {
      var z = zones(part);
      if (locked() || !z) {
        return;
      }
      f(z[i]);
      if (following(part) && i === 0) {
        z[1] = copy(z[0]);
      }
      changed();
    }

    function setSame(part, on) {
      var z = zones(part);
      if (locked() || !z) {
        return;
      }
      if (part === "still") {
        pg.stillSame = on;
      } else {
        pg.same = on;
      }
      if (on) {
        z[1] = copy(z[0]);
      }
      changed();
    }

    function setStill(f) {
      var st = pg.draft && pg.draft.still;
      if (locked() || !st) {
        return;
      }
      f(st);
      changed();
    }

    // stillOf is the lighting while the mouse lies still, when the profile
    // has it.
    function stillOf() {
      var st = pg.draft && pg.draft.still;
      return st && typeof st === "object" ? st : null;
    }

    // situation is the situation the tab shows: "use", or "still" while
    // that is chosen and the profile has it.
    function situation() {
      return pg.sit === "still" && stillOf() ? "still" : "use";
    }

    // zonePart is the part whose zones the stage selects and the dock
    // sets: "use", "still" for a lighting of its own while still, or ""
    // while still is Dimmed or Off, which have no zone to set.
    function zonePart() {
      if (situation() === "use") {
        return zones("use") ? "use" : "";
      }
      return stillOf().kind === "own" && zones("still") ? "still" : "";
    }

    function setSituation(to) {
      if (pg.sit !== to) {
        pg.sit = to;
        draw();
      }
    }

    function selectZone(i) {
      if (pg.zone !== i) {
        pg.zone = i;
        draw();
      }
    }

    // lampOf is zone i as the mouse shows it in the situation on the tab,
    // with the brightness it lights at: {zone, level}. Dimmed is the
    // lighting in use at its brightness scaled by Dimmed's; Off is dark.
    // Null when the profile has no such zone.
    function lampOf(i) {
      var level = function (z, scale) {
        return Math.max(1, Math.round(Number(z.brightness) * scale / 100));
      };
      if (situation() === "still") {
        var st = stillOf();
        if (st.kind === "own") {
          var own = zones("still");
          return own ? { zone: own[i], level: level(own[i], 100) } : null;
        }
        if (st.kind === "dimmed") {
          var use = zones("use");
          return use ? { zone: use[i], level: level(use[i], Number(st.brightness)) } : null;
        }
        return { zone: { effect: "off" }, level: 0 };
      }
      var z = zones("use");
      return z ? { zone: z[i], level: level(z[i], 100) } : null;
    }

    // litLamps are the lamps that light in the situation on the Lighting
    // tab, and in use on the other tabs, for the picture.
    function litLamps() {
      var out = {};
      var still = pg.tab === "lighting" && situation() === "still";
      for (var i = 0; i < ZONE_NAMES.length; i++) {
        var l = still ? lampOf(i) : (zones("use") ? { zone: zones("use")[i], level: Number(zones("use")[i].brightness) } : null);
        var e = l ? l.zone.effect : "";
        if (e === "color" || e === "cycle" || e === "breathing") {
          out["l" + i] = { color: str(l.zone.color) || "#FFFFFF", cycle: e === "cycle", level: l.level };
        }
      }
      return out;
    }

    // lampSummary is the text beside lamp i: the effect, its speed in
    // words and the brightness.
    function lampSummary(i) {
      var l = lampOf(i);
      if (!l) {
        return [];
      }
      var z = l.zone;
      var part = zonePart();
      if (i === 1 && part && following(part)) {
        return [dot(z.color, z.effect === "cycle"), el("span", "lpart-text", SAME_AS_LOGO)];
      }
      if (z.effect === "off") {
        return [el("span", "lpart-text", label(EFFECTS, "effect", "off"))];
      }
      var name = label(EFFECTS, "effect", z.effect);
      if (!name) {
        return [el("span", "lpart-text", OTHER)];
      }
      // A list, one line each with its sign in front: the effect with its
      // color, the speed with a gauge, the brightness with a bulb.
      var list = el("span", "mplist");
      list.appendChild(sumLine(dot(z.color, z.effect === "cycle"), name));
      if (speedEnds(z.effect)) {
        list.appendChild(sumLine(sign("speed"), speedLine(z.effect, z.periodMs)));
      }
      list.appendChild(sumLine(sign("brightness"), brightnessLine(l.level)));
      return [list];
    }

    function sign(kind) {
      var box = el("span", "ldots");
      if (PIC) {
        box.appendChild(PIC.icon(kind));
      }
      return box;
    }

    function sumLine(mark, text) {
      var row = el("span", "mprow");
      row.appendChild(mark);
      row.appendChild(el("span", "lpart-text", text));
      return row;
    }

    // slider makes a range input with its value beside it. The value is
    // said while it moves; the draft changes when it is let go, so the
    // page is not drawn anew under the pointer.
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
        setText(shown, say(input.value));
        input.setAttribute("aria-valuetext", say(input.value));
      });
      input.addEventListener("change", function () {
        onSet(Number(input.value));
      });
      return { input: input, value: shown };
    }

    // card is a card of the dock with its heading.
    function card(cls, title) {
      var box = el("div", "lsec" + (cls ? " " + cls : ""));
      box.appendChild(el("h3", "label-caps", title));
      return box;
    }

    // fieldOf is a label over its control.
    function fieldOf(lab) {
      var box = el("div", "lfld");
      for (var i = 0; i < arguments.length; i++) {
        box.appendChild(arguments[i]);
      }
      return box;
    }

    // effectCard is the Effect card of zone i of a part: "Same as the logo"
    // for the scroll wheel, and the effects as tiles, each with a bar in
    // the colors it shows. The keys and ids of the part in use are
    // "mp:..." and "mp-...", those while still "mp:still:..." and
    // "mp-still-...".
    function effectCard(part, i) {
      var z = zones(part);
      var zone = z[i];
      var off = locked();
      var pre = part === "still" ? "mp:still:" : "mp:";
      var idp = part === "still" ? "mp-still-" : "mp-";
      var same = following(part);
      var box = card("mpeffect", EFFECT);
      box.firstChild.id = idp + "effect-" + i;

      if (i === 1) {
        var wrap = el("label", "bcheck");
        var check = el("input");
        check.type = "checkbox";
        check.checked = same;
        // The logo set in other software cannot be copied.
        check.disabled = off || (!same && z[0].effect === "other");
        check.setAttribute("data-key", pre + "same");
        check.addEventListener("change", function () {
          setSame(part, !!check.checked);
        });
        add(wrap, check, el("span", "", SAME_AS_LOGO));
        box.appendChild(wrap);
        if (same) {
          return box;
        }
      }

      var tiles = el("div", "ltiles");
      tiles.setAttribute("role", "group");
      tiles.setAttribute("aria-labelledby", "mp-part-l" + i + " " + box.firstChild.id);
      TILE_ORDER.forEach(function (effect) {
        var on = zone.effect === effect;
        var t = el("button", "ltile" + (on ? " on" : ""));
        t.type = "button";
        t.setAttribute("data-key", pre + "effect:" + i + ":" + effect);
        t.setAttribute("aria-pressed", on ? "true" : "false");
        t.disabled = off;
        var bar = el("span", "ltile-bar");
        if (effect === "cycle" && PIC) {
          bar.style.background = PIC.cycleLook();
        } else if (effect === "color") {
          bar.style.background = str(zone.color) || "";
        } else if (effect === "breathing") {
          bar.style.background = "linear-gradient(90deg, transparent, " + (str(zone.color) || "#FFFFFF") + ")";
        }
        add(t, el("span", "ltile-name", label(EFFECTS, "effect", effect)), bar);
        t.addEventListener("click", function () {
          if (zone.effect !== effect) {
            var held = heldZone(part, i);
            setZone(part, i, function (zz) {
              zz.effect = effect;
              zz.periodMs = fitPeriod(effect, zz.periodMs, held);
            });
          }
        });
        tiles.appendChild(t);
      });
      box.appendChild(tiles);
      if (zone.effect === "other") {
        box.appendChild(el("p", "mpother", OTHER));
      }
      return box;
    }

    // ownCard is the card of the effect of zone i, named after it: its
    // color, speed and brightness. None for Off, for an effect set in
    // other software, and for the scroll wheel while it follows the logo.
    function ownCard(part, i) {
      var z = zones(part);
      var zone = z[i];
      var name = label(EFFECTS, "effect", zone.effect);
      if (zone.effect === "off" || !name || (i === 1 && following(part))) {
        return null;
      }
      var off = locked();
      var pre = part === "still" ? "mp:still:" : "mp:";
      var idp = part === "still" ? "mp-still-" : "mp-";
      var box = card("mpown", name);
      var ctl = el("div", "lctl");

      if (zone.effect === "color" || zone.effect === "breathing") {
        var col = el("input", "lcolor");
        col.type = "color";
        col.id = idp + "color-" + i;
        col.value = str(zone.color).toLowerCase() || "#ffffff";
        col.disabled = off;
        col.setAttribute("data-key", pre + "color:" + i);
        col.addEventListener("change", function () {
          var v = String(col.value).toUpperCase();
          setZone(part, i, function (zz) {
            zz.color = v;
          });
        });
        var colLabel = el("label", "label-caps", COLOR);
        colLabel.htmlFor = col.id;
        ctl.appendChild(fieldOf(colLabel, col));
      }
      var ends = speedEnds(zone.effect);
      if (ends) {
        var speedLabel = el("label", "label-caps", SPEED);
        speedLabel.id = idp + "speed-label-" + i;
        var speed = slider(pre + "speed:" + i, speedLabel.id, 0, ends.slow - ends.fast, periodToSlider(zone.periodMs, ends), function (v) {
          return speedLine(zone.effect, v === null ? zone.periodMs : sliderToPeriod(v, ends));
        }, off, function (v) {
          setZone(part, i, function (zz) {
            zz.periodMs = sliderToPeriod(v, ends);
          });
        });
        speedLabel.htmlFor = speed.input.id;
        var speedRow = el("div", "row lrange-row");
        add(speedRow, el("span", "muted", SLOW), speed.input, el("span", "muted", FAST));
        var said = el("p", "note");
        said.appendChild(speed.value);
        ctl.appendChild(fieldOf(speedLabel, speedRow, said));
      }
      var brightLabel = el("label", "label-caps", BRIGHTNESS);
      brightLabel.id = idp + "bright-label-" + i;
      var bright = slider(pre + "bright:" + i, brightLabel.id, 1, 100, zone.brightness, function (v) {
        return brightnessLine(v === null ? zone.brightness : Math.round(Number(v)));
      }, off, function (v) {
        setZone(part, i, function (zz) {
          zz.brightness = Math.min(100, Math.max(1, Math.round(v)));
        });
      });
      brightLabel.htmlFor = bright.input.id;
      var brightRow = el("div", "row lrange-row");
      add(brightRow, bright.input, bright.value);
      ctl.appendChild(fieldOf(brightLabel, brightRow));
      box.appendChild(ctl);
      return box;
    }

    // stillKinds is the choice of the lighting while the mouse lies still:
    // Dimmed, a lighting of its own or Off. It stands in the tools, beside
    // the situation.
    function stillKinds() {
      var st = stillOf();
      var off = locked();
      var seg = el("div", "seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", STILL);
      STILL_KINDS.forEach(function (k) {
        var s = btn("", k.label, "mp:still:" + k.kind, function () {
          if (st.kind !== k.kind) {
            setStill(function (d) {
              d.kind = k.kind;
            });
          }
        });
        s.setAttribute("aria-pressed", st.kind === k.kind ? "true" : "false");
        s.disabled = off;
        seg.appendChild(s);
      });
      return seg;
    }

    // dimmedCard is the card of Dimmed: its brightness.
    function dimmedCard() {
      var st = stillOf();
      var off = locked();
      var box = card("mpdimmed lwide", label(STILL_KINDS, "kind", "dimmed"));
      var lab = el("label", "label-caps", BRIGHTNESS);
      lab.id = "mp-still-dim-label";
      var dim = slider("mp:still:dim", lab.id, 1, 100, st.brightness, function (v) {
        return brightnessLine(v === null ? st.brightness : Math.round(Number(v)));
      }, off, function (v) {
        setStill(function (d) {
          d.brightness = Math.min(100, Math.max(1, Math.round(v)));
        });
      });
      lab.htmlFor = dim.input.id;
      var row = el("div", "row lrange-row");
      add(row, dim.input, dim.value);
      var ctl = el("div", "lctl");
      ctl.appendChild(fieldOf(lab, row));
      box.appendChild(ctl);
      return box;
    }

    // idleCard is the two times the mouse keeps for lying still: after how
    // long it dims the lighting, and after how long more it switches the
    // lighting off, then what they do. A time is a choice of the four, and
    // of the time the mouse holds when that is another.
    function idleCard() {
      var times = pg.draft.idle;
      var held = (profile() && profile().idle) || {};
      var off = locked();
      var box = card("mpidle", IDLE_HEAD);
      var ctl = el("div", "lctl");
      [
        { field: "dimAfter", text: IDLE_DIM, key: "mp:idle:dim" },
        { field: "offAfter", text: IDLE_OFF, key: "mp:idle:off" }
      ].forEach(function (c) {
        var s = pick(c.key, c.text, idleChoices(held[c.field], times[c.field]), times[c.field], off, function (v) {
          if (locked() || !pg.draft || !pg.draft.idle) {
            return;
          }
          pg.draft.idle[c.field] = v;
          changed();
        });
        s.id = c.key.replace(/:/g, "-");
        var lab = el("label", "label-caps", c.text);
        lab.htmlFor = s.id;
        ctl.appendChild(fieldOf(lab, s));
      });
      ctl.appendChild(el("p", "note", STILL_NOTE));
      box.appendChild(ctl);
      return box;
    }

    // serviceState takes the state of the service from an answer; anything
    // the page does not know shows nothing.
    function serviceState(v) {
      return v === "running" || v === "off" ? v : "none";
    }

    // serviceButton is one of the two buttons that switch the service.
    // While a switch runs neither takes a click.
    function serviceButton(cls, text, key, on) {
      var b = btn(cls, text, key, function () {
        switchService(on);
      });
      if (pg.switching) {
        b.setAttribute("aria-disabled", "true");
        b.setAttribute("aria-busy", "true");
      }
      return b;
    }

    // serviceNote is the note at the top of the tab while the service
    // runs: what it is, the button, and what the button does.
    function serviceNote() {
      var box = el("div", "card mpservice");
      var row = el("div", "row");
      add(row, helpButton(SERVICE_OFF_NOTE), serviceButton("bsmall", SERVICE_OFF, "mp:service:off", false));
      add(box, el("p", "pline", SERVICE_RUNNING), row);
      return box;
    }

    // serviceOffLine stands in the place of the note while the service is
    // switched off: one slim line that says so, with the way back beside
    // it. The service has one place on the tab in both states.
    function serviceOffLine() {
      var box = el("div", "card mpservice mpserviceoff");
      var row = el("div", "row");
      add(row, helpButton(), serviceButton("bsmall", SERVICE_ON, "mp:service:on", true));
      add(box, el("p", "pline", SERVICE_IS_OFF), row);
      return box;
    }

    // helpButton is the small square "?" of the notice, after its text and
    // before the switch: the section about the service on the help page
    // opens in the browser. Commander picks the address from its table;
    // the page names the device only.
    function helpButton(note) {
      var b = btn("bsmall bicon", "?", "mp:service:help", function () {
        api.call("serviceHelp", { device: "g703" }).then(null, function () {});
      });
      // On hover it says what the switch does; a click opens the help page.
      b.title = note ? SERVICE_MORE.split("{note}").join(note) : SERVICE_HELP;
      b.setAttribute("aria-label", SERVICE_HELP);
      return b;
    }

    // lightingTab is the tab from top to bottom: the notice about the
    // service, the tools, the stage, the dock and the line about Windows
    // Dynamic Lighting.
    function lightingTab() {
      var out = [];
      if (pg.service === "running") {
        out.push(serviceNote());
      } else if (pg.service === "off") {
        out.push(serviceOffLine());
      }

      // The tools: the situation, and beside it, while lying still is
      // chosen, what the mouse then shows.
      if (stillOf()) {
        var tools = el("div", "ltools");
        var sit = el("div", "seg");
        sit.setAttribute("role", "group");
        [{ id: "use", text: IN_USE }, { id: "still", text: STILL }].forEach(function (s) {
          var b = btn("", s.text, "mp:sit:" + s.id, function () {
            setSituation(s.id);
          });
          b.setAttribute("aria-pressed", situation() === s.id ? "true" : "false");
          sit.appendChild(b);
        });
        tools.appendChild(sit);
        if (situation() === "still") {
          tools.appendChild(stillKinds());
        }
        out.push(tools);
      }

      // The stage: a summary per lamp. While still is Dimmed or Off there
      // is no zone to set, and a summary only says what the lamp shows.
      var part = zonePart();
      var i = pg.zone === 1 ? 1 : 0;
      var items = [];
      var keys = [];
      if (zones("use")) {
        ZONE_NAMES.forEach(function (name, n) {
          items.push({
            key: "l" + n,
            node: partRow("l" + n, name, lampSummary(n), !!part && n === i, part ? function () {
              selectZone(n);
            } : null)
          });
          if (part) {
            keys.push("l" + n);
          }
        });
      }
      out.push(picStage(items, part ? "l" + i : "", keys, function (key) {
        selectZone(Number(key.slice(1)));
      }));

      // The dock: Effect, the effect's own card, and Idle times. While
      // still is Dimmed, Dimmed's card; while it is Off, the times alone.
      var dock = el("div", "ldock mpdock");
      if (part) {
        dock.classList.add("lfill");
        var own = ownCard(part, i);
        var eff = effectCard(part, i);
        if (!own) {
          eff.classList.add("lwide");
        }
        add(dock, eff);
        if (own) {
          dock.appendChild(own);
        }
      } else if (situation() === "still" && stillOf().kind === "dimmed") {
        dock.appendChild(dimmedCard());
      }
      if (pg.draft.idle && typeof pg.draft.idle === "object") {
        dock.appendChild(idleCard());
      }
      out.push(dock);
      out.push(el("p", "note", DYNAMIC_LIGHTING));

      var work = el("div", "mpwork");
      out.forEach(function (n) {
        work.appendChild(n);
      });
      return [work];
    }

    // The Pointer tab

    function setPointer(f) {
      if (locked() || !pg.draft) {
        return;
      }
      f(pg.draft);
      changed();
    }

    // section is a card of the Pointer tab with its heading.
    function section(title) {
      var sec = el("section", "section");
      sec.appendChild(el("h2", "", title));
      return sec;
    }

    function pointerTab() {
      var d = pg.draft;
      var off = locked();
      var choices = choicesOf(pg.info);
      var out = [];

      var levels = section(DPI_LEVELS);
      var list = el("ol", "mplevels");
      d.dpi.forEach(function (v, n) {
        var li = el("li", "mplevel");
        var what = "DPI level " + (n + 1);
        if (!choices) {
          li.appendChild(el("span", "", v + " DPI"));
        } else if (choices.values) {
          li.appendChild(pick("mp:level:" + n, what, choices.values.map(function (x) {
            return { value: x, label: x + " DPI" };
          }), v, off, function (x) {
            setPointer(function (p) {
              p.dpi[n] = x;
            });
          }));
        } else {
          var input = el("input", "binput mpnum");
          input.type = "number";
          input.min = String(choices.min);
          input.max = String(choices.max);
          input.step = String(choices.step);
          input.value = String(v);
          input.disabled = off;
          input.setAttribute("data-key", "mp:level:" + n);
          input.setAttribute("aria-label", what);
          input.addEventListener("change", function () {
            var x = snap(input.value, choices);
            input.value = String(x);
            setPointer(function (p) {
              p.dpi[n] = x;
            });
          });
          add(li, input, el("span", "mpunit", "DPI"));
        }
        if (choices && d.dpi.length > 1) {
          var rm = btn("bsmall danger", "Remove", "mp:remove:" + n, function () {
            setPointer(function (p) {
              p.dpi.splice(n, 1);
              if (p.defaultStep > n || p.defaultStep >= p.dpi.length) {
                p.defaultStep = Math.max(0, p.defaultStep - 1);
              }
            });
          });
          rm.setAttribute("aria-label", "Remove " + what);
          rm.disabled = off;
          li.appendChild(rm);
        }
        list.appendChild(li);
      });
      levels.appendChild(list);
      if (choices && d.dpi.length < MAX_LEVELS) {
        var addBtn = btn("bsmall", "Add DPI level", "mp:add", function () {
          setPointer(function (p) {
            p.dpi.push(p.dpi[p.dpi.length - 1]);
          });
        });
        addBtn.disabled = off;
        var addRow = el("div", "row");
        addRow.appendChild(addBtn);
        levels.appendChild(addRow);
      }
      out.push(levels);

      var def = section(DEFAULT_DPI);
      var seg = el("div", "seg");
      seg.setAttribute("role", "group");
      seg.setAttribute("aria-label", DEFAULT_DPI);
      d.dpi.forEach(function (v, n) {
        var s = btn("", v + " DPI", "mp:default:" + n, function () {
          setPointer(function (p) {
            p.defaultStep = n;
          });
        });
        s.setAttribute("aria-pressed", d.defaultStep === n ? "true" : "false");
        s.disabled = off;
        seg.appendChild(s);
      });
      def.appendChild(seg);
      out.push(def);

      var rate = section(REPORT_RATE);
      var rates = Array.isArray(pg.info.rates) && pg.info.rates.length > 0 ? pg.info.rates : null;
      if (!rates) {
        rate.appendChild(el("p", "mpfixed", d.reportRate + " Hz"));
      } else {
        rate.appendChild(pick("mp:rate", REPORT_RATE, rates.map(function (hz) {
          return { value: hz, label: hz + " Hz" };
        }), d.reportRate, off, function (hz) {
          setPointer(function (p) {
            p.reportRate = hz;
          });
        }));
      }
      out.push(rate);
      return out;
    }

    // The Defaults tab

    function defaultsTab() {
      var box = el("div", "sedit");
      var sec = el("section", "section");
      sec.appendChild(el("h2", "", label(TABS, "id", "defaults")));
      var card = el("div", "card");
      add(card, el("p", "pline", DEFAULTS), el("p", "pline", savedLine(pg.info)));
      sec.appendChild(card);
      box.appendChild(sec);

      var has = !!(pg.info && pg.info.defaults && pg.info.defaults.exists);
      var off = !has || ghub() || !found() || writing();
      var row = el("div", "row sact");
      var go = btn("btn", RESTORE, "mp:restore", function () {
        if (!off) {
          pg.asking = true;
          draw();
          focusKey("mp:ask:cancel");
        }
      });
      if (off) {
        go.setAttribute("aria-disabled", "true");
      }
      if (pg.running === "restore") {
        go.setAttribute("aria-busy", "true");
      }
      row.appendChild(go);
      // The button and its question stand in the card, under its lines.
      card.appendChild(row);

      if (pg.asking) {
        var ask = el("div", "banner ask");
        ask.setAttribute("role", "group");
        ask.setAttribute("aria-label", RESTORE);
        var text = el("p", "", ASK);
        text.setAttribute("role", "alert");
        var acts = el("div", "row");
        var yes = btn("btn", RESTORE, "mp:ask:go", function () {
          restore();
        });
        var no = btn("btn", CANCEL, "mp:ask:cancel", function () {
          if (!writing()) {
            pg.asking = false;
            draw();
            focusKey("mp:restore");
          }
        });
        if (writing()) {
          yes.setAttribute("aria-disabled", "true");
          no.setAttribute("aria-disabled", "true");
        }
        add(acts, yes, no);
        add(ask, text, acts);
        card.appendChild(ask);
      }
      return [box];
    }

    // Drawing

    function focusKey(key) {
      var n = node.querySelector('[data-key="' + key + '"]');
      if (n) {
        n.focus();
      }
    }

    function selectTab(id) {
      pg.tab = id;
      draw();
    }

    // draw makes the page anew from what is known. The control that had
    // the focus has it again afterward.
    function draw() {
      var active = document.activeElement;
      var key = active && inside(active) && active.getAttribute ? active.getAttribute("data-key") : null;
      var kids = [];
      if (pg.loadError) {
        kids.push(el("p", "note error", pg.loadError));
      }
      if (pg.info && !found()) {
        kids.push(absent);
      } else if (pg.info) {
        var p = profile();
        if (ghub() || !p) {
          setText(bannerText, ghub() ? GHUB : UNREADABLE);
          kids.push(banner);
        }
        if (!p) {
          pg.draft = null;
        } else if (!pg.draft) {
          pg.draft = copy(p);
          follow();
        }
        if (!TABS.some(function (t) {
          return t.id === pg.tab;
        })) {
          pg.tab = TABS[0].id;
        }
        kids.push(api.tabBar(DEVICE, TABS, pg.tab, selectTab));
        var panel = el("div", "tabpanel mppanel");
        panel.id = "tabpanel-" + DEVICE;
        panel.setAttribute("role", "tabpanel");
        panel.setAttribute("aria-labelledby", "tab-" + DEVICE + "-" + pg.tab);
        var parts = [];
        // The stage drawn before goes; the tab makes its own.
        if (pg.stage) {
          pg.stage.dispose();
          pg.stage = null;
        }
        if (pg.tab === "defaults") {
          parts = defaultsTab();
        } else if (pg.draft) {
          parts = pg.tab === "pointer" ? pointerTab() : pg.tab === "lighting" ? lightingTab() : buttonsTab();
        }
        // Buttons and Lighting are a stage with cards of their own; Pointer
        // and Defaults are cards without a stage.
        panel.classList.toggle("mpstaged", pg.tab === "buttons" || pg.tab === "lighting");
        parts.forEach(function (n) {
          panel.appendChild(n);
        });
        kids.push(panel);
        var line = pg.error || pg.note;
        status.classList.toggle("error", !!pg.error);
        setText(status, line);
        kids.push(status);
      }
      node.replaceChildren.apply(node, kids);
      if (key) {
        focusKey(key.replace(/["\\]/g, ""));
      }
    }

    // Reading

    // take makes an answer of Commander's the page's: a reading of the
    // mouse. keep: the draft stays (a refusal that wrote nothing).
    function take(info, keep) {
      if (!info || typeof info !== "object") {
        return;
      }
      pg.info = info;
      if (!keep || !profile()) {
        pg.draft = copy(profile());
        pg.view = {};
        pg.recError = {};
        follow();
      }
      if (!found() || ghub()) {
        stopRecording();
        pg.asking = false;
      }
    }

    function load() {
      pg.gen += 1;
      var gen = pg.gen;
      pg.running = "mouse";
      api.call("mouse", { device: "g703" }).then(function (res) {
        if (gen !== pg.gen) {
          return;
        }
        pg.running = "";
        res = res && typeof res === "object" ? res : {};
        if (res.ok === false) {
          pg.loadError = api.plainError(LEAD_READ, str(res.error) || "no answer");
        } else {
          pg.loadError = "";
          // A change made while the mouse was read stays.
          take(res, isDirty());
        }
        draw();
        tell();
      }, function (err) {
        if (gen !== pg.gen) {
          return;
        }
        pg.running = "";
        pg.loadError = api.plainError(LEAD_READ, err);
        draw();
        tell();
      });
    }

    // The Windows service

    // loadService reads the state of the service. It asks nothing of the
    // mouse and changes nothing; a read that fails shows nothing.
    function loadService() {
      if (pg.switching) {
        return;
      }
      pg.serviceGen += 1;
      var gen = pg.serviceGen;
      api.call("service", { device: "g703" }).then(function (res) {
        if (gen !== pg.serviceGen) {
          return;
        }
        var next = serviceState(res && typeof res === "object" && res.ok ? res.state : "none");
        if (next !== pg.service) {
          pg.service = next;
          draw();
        }
      }, function () {
        if (gen === pg.serviceGen && pg.service !== "none") {
          pg.service = "none";
          draw();
        }
      });
    }

    // switchService is what the two buttons do, and nothing else calls
    // it: Commander asks Windows for permission and switches the service
    // off (on false) or back on. The answer carries the state read anew.
    function switchService(on) {
      if (pg.switching) {
        return;
      }
      pg.switching = true;
      pg.serviceGen += 1;
      pg.note = "";
      pg.error = "";
      draw();
      var end = function (ok, state) {
        pg.switching = false;
        if (state !== undefined) {
          pg.service = serviceState(state);
        }
        if (ok) {
          pg.note = on ? SERVICE_ON_DONE : SERVICE_OFF_DONE;
        } else {
          pg.error = on ? SERVICE_ON_FAILED : SERVICE_OFF_FAILED;
        }
        draw();
        if (state === undefined) {
          loadService();
        }
      };
      api.call("switchService", { device: "g703", on: on }).then(function (res) {
        res = res && typeof res === "object" ? res : {};
        end(!!res.ok, res.state);
      }, function () {
        end(false);
      });
    }

    // refresh reads the mouse again, unless the draft has changes or a
    // call runs. The service is read again either way.
    function refresh() {
      loadService();
      if (pg.running || isDirty()) {
        return;
      }
      load();
    }

    // Saving and restoring

    // refused takes the answer of a save or a restore that did not go
    // through: the answer's reading of the mouse, and the line to show.
    function refused(res, lead) {
      var code = str(res.refused);
      // A refusal that wrote nothing keeps the draft, unless the mouse is
      // not what the draft was made from or cannot be changed now.
      var drop = code === "changed" || code === "notFound" || code === "ghub" || lead === LEAD_RESTORE;
      take(res.mouse, !drop);
      var line = code ? refusalLine(code, res.error, lead) : api.plainError(lead, str(res.error) || "no answer");
      // What the page shows says it already.
      if ((code === "notFound" && !found()) || (code === "ghub" && ghub())) {
        line = "";
      }
      pg.error = line;
    }

    function save() {
      if (writing()) {
        return Promise.resolve(false);
      }
      if (!isDirty()) {
        return Promise.resolve(true);
      }
      if (locked()) {
        return Promise.resolve(false);
      }
      stopRecording();
      var saved = SAVED;
      pg.gen += 1;
      pg.running = "save";
      pg.note = "";
      pg.error = "";
      draw();
      api.setWork(true);
      return api.call("saveMouse", { device: "g703", profile: copy(pg.draft) }).then(function (res) {
        api.setWork(false);
        pg.running = "";
        res = res && typeof res === "object" ? res : {};
        var ok = !!res.ok;
        if (ok && res.mouse) {
          take(res.mouse, false);
          pg.note = saved;
        } else if (ok) {
          // Saved, but Commander could not read the mouse afterward: what
          // was saved is what it holds, and it is read again.
          pg.info.profile = copy(pg.draft);
          pg.note = saved;
          Promise.resolve().then(load);
        } else {
          refused(res, LEAD_SAVE);
        }
        draw();
        tell();
        return ok;
      }, function (err) {
        api.setWork(false);
        pg.running = "";
        pg.error = api.plainError(LEAD_SAVE, err);
        draw();
        tell();
        return false;
      });
    }

    function restore() {
      if (writing()) {
        return;
      }
      stopRecording();
      pg.gen += 1;
      pg.running = "restore";
      pg.note = "";
      pg.error = "";
      draw();
      api.setWork(true);
      var end = function () {
        api.setWork(false);
        pg.running = "";
        pg.asking = false;
        draw();
        tell();
        focusKey("mp:restore");
      };
      api.call("restoreMouseDefaults", { device: "g703" }).then(function (res) {
        res = res && typeof res === "object" ? res : {};
        if (res.ok) {
          // Restoring drops a draft.
          take(res.mouse, false);
          pg.note = RESTORED;
        } else {
          refused(res, LEAD_RESTORE);
        }
        end();
      }, function (err) {
        pg.error = api.plainError(LEAD_RESTORE, err);
        end();
      });
    }

    function discard() {
      if (writing()) {
        return;
      }
      stopRecording();
      pg.draft = copy(profile());
      pg.view = {};
      pg.recError = {};
      follow();
      changed();
    }

    draw();

    return {
      node: node,
      lead: function () {
        return leadLine(pg.info);
      },
      refresh: refresh,
      dirty: isDirty,
      save: save,
      discard: discard,
      stopRecording: stopRecording
    };
  }

  window.CommanderMouse = { create: createMouse, logic: logic };
})();
