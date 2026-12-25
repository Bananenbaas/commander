/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The Buttons tab of the KB7 page: the grid of one KB7 profile's buttons,
// drawn by Commander's own renderer, and the draft the user edits until
// Save. Built with createElement and textContent only.

(function () {
  var COLUMNS = 3;
  var PLACES = 12; // three columns, four rows, counted row by row from 0
  var PAGES = [1, 2, 3];
  var NEW_COLOR = "#00AAFF";
  var K = window.CommanderKeys; // key names, key caps and the recorder (keys.js)
  var WAIT_MAX = K.WAIT_MAX;

  // Draft logic: plain functions over lists of buttons, no page involved.

  function copy(v) {
    return JSON.parse(JSON.stringify(v));
  }

  // hasPlace tells whether a page shows this position (page 3 has no 11).
  function hasPlace(page, position) {
    return position >= 0 && position < PLACES && !(page === 3 && position === PLACES - 1);
  }

  function find(buttons, page, position) {
    for (var i = 0; i < buttons.length; i++) {
      if (buttons[i].page === page && buttons[i].position === position) {
        return buttons[i];
      }
    }
    return null;
  }

  // newButton is an empty button; at is where a new button of the device
  // has its title ({x, y}, fractions of the picture), or null for the band
  // at the bottom.
  function newButton(page, position, at) {
    return {
      page: page, position: position, title: "",
      titleX: at ? at.x : null, titleY: at ? at.y : null, titleSize: "", font: "",
      label: "", color: NEW_COLOR,
      symbol: "", picture: "", pictureZoom: null, pictureX: null, pictureY: null,
      steps: [], hold: false, confirmMs: 0, state: "",
      plugin: "", pluginValue: "", pluginText: ""
    };
  }

  // The fonts built into Commander, the default first (picture.Fonts).
  var FONTS = ["Barlow Condensed SemiBold", "Orbitron", "Rajdhani SemiBold", "Share Tech Mono"];
  var SIZES = [["small", "Small"], ["medium", "Medium"], ["large", "Large"]];
  var FONT_FAILED = "Could not use this font file.";
  // The picture Commander draws, and where the title of a button without a
  // place of its own is: the middle of the band at the bottom.
  var PIC_W = 142;
  var PIC_H = 148;
  var BAND_TITLE = { x: 0.5, y: 130 / 148 };

  // titlePlace is where the title of b is, as fractions of the picture.
  function titlePlace(b) {
    if (typeof b.titleX === "number" && typeof b.titleY === "number") {
      return { x: b.titleX, y: b.titleY };
    }
    return { x: BAND_TITLE.x, y: BAND_TITLE.y };
  }

  // fraction keeps v within 0 and 1, to three places.
  function fraction(v) {
    v = Math.min(1, Math.max(0, Number(v) || 0));
    return Math.round(v * 1000) / 1000;
  }

  // pictureBox is where the picture is on the preview, w x h: all of it on
  // the KB7; on a key of side side, fitted into the part inside margin as
  // Commander fits it (picture.FitInto).
  function pictureBox(side, margin) {
    if (!side) {
      return { w: PIC_W, h: PIC_H, x: 0, y: 0, pw: PIC_W, ph: PIC_H };
    }
    var inner = side - 2 * margin;
    var nw = inner;
    var nh = inner;
    if (PIC_W * inner > PIC_H * inner) {
      nh = Math.floor((PIC_H * inner + PIC_W / 2) / PIC_W);
    } else {
      nw = Math.floor((PIC_W * inner + PIC_H / 2) / PIC_H);
    }
    return {
      w: side, h: side,
      x: margin + Math.floor((inner - nw) / 2), y: margin + Math.floor((inner - nh) / 2),
      pw: nw, ph: nh
    };
  }

  // The part of an own picture that shows (picture.Crop). A frame is what
  // Commander says of a picture in its space: {w, h, spaceW, spaceH, fill,
  // max}, its size, the space's, the zoom at which it just covers the space
  // and the largest zoom drawn. The zoom runs from 1 (Fit) to max; the
  // slider moves along it in equal steps of the zoom's logarithm.
  var ZOOM_STEPS = 1000;

  function validFrame(f) {
    return !!f && f.w > 0 && f.h > 0 && f.spaceW > 0 && f.spaceH > 0 && f.fill >= 1 && f.max >= 1;
  }

  // cropZoom is the zoom drawn for a stored zoom: 1 when there is none.
  function cropZoom(f, zoom) {
    var z = typeof zoom === "number" && zoom > 1 ? zoom : 1;
    return validFrame(f) ? Math.min(z, f.max) : z;
  }

  // cropSize is the picture's size in pixels of its space at zoom.
  function cropSize(f, zoom) {
    var s = Math.min(f.spaceW / f.w, f.spaceH / f.h) * cropZoom(f, zoom);
    return { w: f.w * s, h: f.h * s };
  }

  // clampCenter keeps the point shown at the center where the picture
  // leaves no empty edge Fit would not leave (picture.ClampCenter).
  function clampCenter(at, size, space) {
    if (size <= space || size <= 0) {
      return 0.5;
    }
    var half = space / 2 / size;
    return Math.max(half, Math.min(1 - half, at));
  }

  // cropCenter is the point of the picture shown at the center, as drawn.
  function cropCenter(f, zoom, x, y) {
    var size = cropSize(f, zoom);
    return {
      x: clampCenter(typeof x === "number" ? x : 0.5, size.w, f.spaceW),
      y: clampCenter(typeof y === "number" ? y : 0.5, size.h, f.spaceH)
    };
  }

  // cropMove is the center after the picture moved dx, dy pixels of its
  // space, from the center from.
  function cropMove(f, zoom, from, dx, dy) {
    var size = cropSize(f, zoom);
    return {
      x: fraction(clampCenter(from.x - dx / size.w, size.w, f.spaceW)),
      y: fraction(clampCenter(from.y - dy / size.h, size.h, f.spaceH))
    };
  }

  // zoomOfStep and stepOfZoom turn a step of the slider into a zoom and
  // back; a zoom is kept to three places, never below 1.
  function zoomOfStep(f, step) {
    var z = Math.pow(f.max, Math.min(ZOOM_STEPS, Math.max(0, step)) / ZOOM_STEPS);
    return Math.max(1, Math.round(z * 1000) / 1000);
  }

  function stepOfZoom(f, zoom) {
    var z = cropZoom(f, zoom);
    return f.max > 1 ? Math.round(Math.log(z) / Math.log(f.max) * ZOOM_STEPS) : 0;
  }

  // fillZoom is the zoom of Fill, rounded up so the space stays covered.
  function fillZoom(f) {
    return Math.min(f.max, Math.ceil(f.fill * 1000) / 1000);
  }

  // The texts of choosing what part of a picture shows, as approved in
  // docs/design/picture-crop.md; the DisplayPad's lock
  // picture uses them too.
  var CROP_TEXTS = {
    drag: "Drag the picture to choose what shows.",
    zoom: "Zoom",
    fit: "Fit",
    fill: "Fill",
    reset: "Reset picture"
  };

  // dragSignal tells the window that a drag with the pointer on a preview
  // starts (on) or ends: its redraws wait meanwhile, as they do for a
  // dragged button, since a redraw moves the preview and ends the drag.
  function dragSignal(on) {
    document.dispatchEvent(new CustomEvent(on ? "previewdragstart" : "previewdragend"));
  }

  // holdRedraws makes the window's redraws wait while the pointer drags
  // node, such as a slider, until the pointer is let go anywhere.
  function holdRedraws(node) {
    node.addEventListener("pointerdown", function () {
      dragSignal(true);
      function up() {
        document.removeEventListener("pointerup", up, true);
        document.removeEventListener("pointercancel", up, true);
        dragSignal(false);
      }
      document.addEventListener("pointerup", up, true);
      document.addEventListener("pointercancel", up, true);
    });
  }

  // move puts the button at from onto to: an empty place takes it, another
  // button swaps places with it. It returns a new list; nothing to move or
  // a place the page does not show leaves the list as it was.
  function move(buttons, from, to) {
    var out = copy(buttons);
    if (!hasPlace(to.page, to.position) || (from.page === to.page && from.position === to.position)) {
      return out;
    }
    var a = find(out, from.page, from.position);
    if (!a) {
      return out;
    }
    var b = find(out, to.page, to.position);
    if (b) {
      b.page = from.page;
      b.position = from.position;
    }
    a.page = to.page;
    a.position = to.position;
    return out;
  }

  function sorted(buttons) {
    return buttons.slice().sort(function (x, y) {
      return x.page - y.page || x.position - y.position;
    });
  }

  // canonical writes a value with its object keys in order, so two buttons
  // that hold the same compare equal whatever order their keys came in.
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

  function same(a, b) {
    return canonical(sorted(a)) === canonical(sorted(b));
  }

  // lookKey is what the drawing of a button depends on.
  function lookKey(b) {
    return canonical([b.title, b.titleX, b.titleY, b.titleSize, b.font, b.label, b.color, b.symbol, b.picture, str(b.plugin), str(b.pluginValue), str(b.pluginText), numOrNull(b.pictureZoom), numOrNull(b.pictureX), numOrNull(b.pictureY)]);
  }

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // numOrNull is v when it is a number, else null (a field left out).
  function numOrNull(v) {
    return typeof v === "number" && isFinite(v) ? v : null;
  }

  // VALUE is what a plugin value's text holds where the value goes.
  var VALUE = "{value}";

  // saveNotes are the lines after a save that went through. While
  // Commander is not using the KB7 (rest) nothing is put on the keyboard,
  // and the window says so itself.
  // names are the window's naming functions (api.names), which create
  // takes: the texts name each device by the name it has now.
  var names = null;

  function saveNotes(res, rest) {
    var lines = ["Saved."];
    if (res.change === "apply" && !rest) {
      lines.push("Saving to " + names.inSentence("kb7"));
    } else if (res.change === "reload") {
      lines.push("Commander uses the new steps now.");
    }
    var backups = Array.isArray(res.backups) ? res.backups : [];
    if (backups.length > 0) {
      lines.push("Commander doesn't keep comments, so it copied your original file to " + backups.join(", ") + " first.");
    }
    if (res.migrated) {
      lines.push("Programs that switch profiles are now game profiles in the sidebar.");
    }
    return lines;
  }

  // Steps

  function stepKind(s) {
    if (Array.isArray(s.keys)) {
      return "keys";
    }
    if (s.waitMs !== undefined && s.waitMs !== null) {
      return "wait";
    }
    if (typeof s.run === "string") {
      return "run";
    }
    if (typeof s.open === "string") {
      return "open";
    }
    if (typeof s.plugin === "string") {
      return "plugin";
    }
    if (typeof s.game === "string") {
      return "game";
    }
    return "";
  }

  // splitArgs reads the arguments field: words split by spaces, a quoted
  // part is one word.
  function splitArgs(text) {
    var out = [];
    var cur = "";
    var quoted = false;
    var has = false;
    for (var i = 0; i < text.length; i++) {
      var ch = text.charAt(i);
      if (ch === "\"") {
        quoted = !quoted;
        has = true;
      } else if (!quoted && /\s/.test(ch)) {
        if (has) {
          out.push(cur);
          cur = "";
          has = false;
        }
      } else {
        cur += ch;
        has = true;
      }
    }
    if (has) {
      out.push(cur);
    }
    return out;
  }

  function joinArgs(args) {
    return (Array.isArray(args) ? args : []).map(function (a) {
      a = String(a);
      return a === "" || /[\s"]/.test(a) ? "\"" + a.replace(/"/g, "") + "\"" : a;
    }).join(" ");
  }

  // holdAllowed: Hold while pressed needs exactly one Press keys step.
  function holdAllowed(b) {
    return b.steps.length === 1 && stepKind(b.steps[0]) === "keys";
  }

  // tidy drops the options the steps no longer allow.
  function tidy(b) {
    if (b.hold && !holdAllowed(b)) {
      b.hold = false;
    }
    if (b.steps.length === 0) {
      b.confirmMs = 0;
    }
  }

  // pageChecks are the checks the page makes before it asks Commander to
  // save, in the shape of Commander's own field errors.
  function pageChecks(buttons) {
    var out = [];
    sorted(buttons).forEach(function (b) {
      function bad(field, step, message) {
        out.push({ page: b.page, position: b.position, field: field, step: step, message: message });
      }
      var steps = Array.isArray(b.steps) ? b.steps : [];
      // A button that shows a plugin value may only tell the plugin.
      if (steps.length === 0 && !b.state && !b.plugin) {
        bad("action", -1, "Add at least one step, or pick a status light.");
      }
      steps.forEach(function (s, i) {
        var kind = stepKind(s);
        if (kind === "keys" && s.keys.length === 0) {
          bad("action", i, "Pick the keys for this step.");
        } else if (kind === "wait" && !(s.waitMs >= 1 && s.waitMs <= WAIT_MAX && Math.floor(s.waitMs) === s.waitMs)) {
          bad("action", i, "A wait is 1 to 60000 ms.");
        } else if (kind === "run" && !s.run.trim()) {
          bad("action", i, "Type the program to start.");
        } else if (kind === "open" && !s.open.trim()) {
          bad("action", i, "Type the website, file or folder to open.");
        }
      });
    });
    return out;
  }

  var logic = {
    hasPlace: hasPlace, find: find, newButton: newButton, move: move,
    same: same, sorted: sorted, saveNotes: saveNotes,
    FONTS: FONTS, titlePlace: titlePlace, fraction: fraction, pictureBox: pictureBox,
    validFrame: validFrame, cropZoom: cropZoom, cropCenter: cropCenter, cropMove: cropMove,
    zoomOfStep: zoomOfStep, stepOfZoom: stepOfZoom, fillZoom: fillZoom, ZOOM_STEPS: ZOOM_STEPS,
    CROP_TEXTS: CROP_TEXTS, dragSignal: dragSignal, holdRedraws: holdRedraws,
    KEY_CODES: K.KEY_CODES, KEY_LIST: K.KEY_LIST, keyCap: K.keyCap, keyWords: K.keyWords,
    newRecording: K.newRecording, recordDown: K.recordDown, recordUp: K.recordUp, recordEnd: K.recordEnd,
    stepKind: stepKind, splitArgs: splitArgs, joinArgs: joinArgs, holdAllowed: holdAllowed,
    tidy: tidy, pageChecks: pageChecks
  };

  // A device's buttons: the KB7's three pages of twelve places in three
  // columns, unless the page that makes the editor gives another device
  // (api.device: id, columns, places, its one page, a grid class, notes
  // for the lines after a save and line(saved, profile), a note under the
  // grid about the profile as saved, frame: {side, margin} of a key the
  // picture is fitted into, newTitle: {x, y} where a new button has its
  // title, pluginValues: true when its buttons may show a plugin value).
  // The KB7 shows no plugin values: decided on 2026-12-02 to keep live
  // values off it for now (docs/design/plugins.md).
  var KB7 = {
    id: "kb7", columns: COLUMNS, places: PLACES, pages: PAGES, hasPlace: hasPlace, gridClass: "", pictures: true, notes: null, line: null,
    box: pictureBox(0, 0), rim: 0, newTitle: null, pluginValues: false
  };

  function deviceOf(d) {
    if (!d || typeof d !== "object") {
      return KB7;
    }
    var pages = Array.isArray(d.pages) && d.pages.length > 0 ? d.pages : [1];
    return {
      id: String(d.id),
      columns: d.columns,
      places: d.places,
      pages: pages,
      hasPlace: function (page, position) {
        return position >= 0 && position < d.places && pages.indexOf(page) >= 0;
      },
      gridClass: d.gridClass || "",
      pictures: false,
      notes: typeof d.notes === "function" ? d.notes : null,
      line: typeof d.line === "function" ? d.line : null,
      box: d.frame ? pictureBox(d.frame.side, d.frame.margin) : pictureBox(0, 0),
      // The part of a key its rim hides, as a fraction of its side.
      rim: d.frame && d.frame.side > 0 ? d.frame.margin / d.frame.side : 0,
      newTitle: d.newTitle && typeof d.newTitle.x === "number" ? { x: d.newTitle.x, y: d.newTitle.y } : null,
      pluginValues: d.pluginValues === true
    };
  }

  // shows: p names a profile to show (a KB7 slot, a game profile's id).
  function shows(p) {
    return p !== -1 && p !== null && p !== undefined && p !== "";
  }

  // The texts of moving and copying a button, as approved in
  // docs/design/move-and-copy-buttons.md. The two errors of a game profile
  // without a free place come from Commander.
  var MOVE_HINT = "Drag a button to another place, or onto a game profile to move it there. Hold Ctrl to copy.";
  function labelLeft() {
    return names.possessiveAtStart("kb7") + " label is not shown on " + names.inSentence("displaypad") + ".";
  }
  var COPY_TO = "Copy to...";
  var MOVE_TO = "Move to...";

  // The toggle that folds the button settings away, as approved on
  // 2026-12-02, and where the window keeps the choice.
  var HIDE_SETTINGS = "Hide button settings";
  var SHOW_SETTINGS = "Show button settings";
  var FOLDED_KEY = "commander.buttonSettingsCollapsed";

  // readFolded is whether the button settings were folded away last; false
  // when the window keeps nothing.
  function readFolded() {
    try {
      return window.localStorage.getItem(FOLDED_KEY) === "1";
    } catch (e) {
      return false;
    }
  }

  function writeFolded(folded) {
    try {
      if (folded) {
        window.localStorage.setItem(FOLDED_KEY, "1");
      } else {
        window.localStorage.removeItem(FOLDED_KEY);
      }
    } catch (e) {
      // Not kept: the choice holds until the window closes.
    }
  }

  // settingsFolded holds for every editor of the window, the KB7's and the
  // DisplayPad's alike.
  var settingsFolded = readFolded();

  var PALETTE =["#00AAFF", "#FF9A3D", "#3DDC84", "#FF4D6D", "#B388FF", "#FFD23F", "#E8EDF7", "#10172A"];
  var LOOK_PAUSE = 150; // ms after typing stops before the grid draws again

  // The editor

  function create(api) {
    var el = api.el;
    names = api.names;
    var str = api.str;
    var dev = deviceOf(api.device);

    // atRest: Commander leaves the keyboard alone now.
    function atRest() {
      return typeof api.atRest === "function" && !!api.atRest();
    }

    var ed = {
      profile: -1,
      saved: null, // the deviceProfile answer the draft started from
      draft: [],
      page: 1,
      selected: -1, // position on ed.page, or -1
      loadError: "",
      saving: null, // the Promise of a save that runs
      notes: [], // lines after a save
      savedAs: null,
      barError: "",
      changed: false, // the file changed outside Commander since it was read
      errors: {}, // "page:position" -> [{field, step, message}]
      gen: 0, // counts profile loads, so an overtaken answer is ignored
      wasDirty: false,
      // The game profiles a move or a copy changed besides this one, saved
      // with it: [{device, profile, version, states, buttons}].
      others: [],
      held: null, // the waiting changes of the profile shown, until it is loaded
      placing: null, // a move or a copy is being worked out
      picking: null,
      flash: "" // the line after a move or a copy, until the next change
    };

    var reading = window.CommanderCommon.newest();
    var pngs = {}; // lookKey -> {src} or {error}
    var frames = {}; // own picture -> its frame (validFrame), once drawn
    var drawing = {}; // lookKey -> true while renderButton runs
    var dragFrom = -1;
    var landed = null; // {page, position, timer}: where a moved or copied button landed
    var LANDED_MS = 1200;

    // Nodes, made once and kept: a redraw only changes them, so focus and
    // a drag in progress survive.

    // The page is built as stage and dock (docs/design/window-redesign.md):
    // the tools, the stage with the grid and the selected button's preview,
    // and the dock of cards with its settings. The stage takes the device's
    // shape: a tall grid (the KB7's) has the cards beside it, a wide one
    // (the DisplayPad's) has them under it.
    var tall = dev.places / dev.columns > dev.columns;
    var node = el("div", "bedit " + (tall ? "bdev-tall" : "bdev-wide"));

    var bar = el("div", "bbar");
    bar.hidden = true;
    var barText = el("p", "bbar-text");
    barText.setAttribute("aria-live", "polite");
    // Save and Discard are the window's own bar (app.js): one place for
    // every page.
    bar.appendChild(barText);

    var problem = el("p", "note error");
    problem.hidden = true;

    var work = el("div", "bwork");
    // The tools: the hint about moving a button and the device's note on
    // the left, the toggle of the button settings on the right.
    var tools = el("div", "btools");
    var toolsText = el("div", "btools-text");
    var body = el("div", "bbody");
    // The stage: the page choice and the pictures count over the grid, and
    // the selected button's preview with what can be done with it.
    var stage = el("div", "bstage");
    var stageTop = el("div", "bstage-top");
    var stageMain = el("div", "bstage-main");
    var pageLabel = el("span", "label-caps bpage-label", "Page");
    // The group names itself ("Pages"); the label is for the eye.
    pageLabel.setAttribute("aria-hidden", "true");

    var pageChips = el("div", "chips pages");
    pageChips.setAttribute("role", "group");
    pageChips.setAttribute("aria-label", "Pages");
    var pageBtns = dev.pages.map(function (p) {
      var b = el("button", "chip", String(p));
      b.type = "button";
      b.setAttribute("aria-label", "Page " + p);
      b.addEventListener("click", function () {
        showPage(p);
      });
      pageChips.appendChild(b);
      return b;
    });
    // A device with one page has no page to choose.
    pageChips.hidden = dev.pages.length < 2;

    var grid = el("div", "bgrid" + (dev.gridClass ? " " + dev.gridClass : ""));
    grid.setAttribute("role", "group");
    var places = [];
    for (var i = 0; i < dev.places; i++) {
      places.push(makePlace(i));
      grid.appendChild(places[i].node);
    }

    // The KB7 holds 15 pictures; the count is the KB7's alone.
    var pictures = el("p", "note bpictures");
    pictures.hidden = !dev.pictures;
    // The device's own note about the profile, when it has one.
    var devLine = el("p", "note");
    devLine.hidden = true;

    var moveHint = el("p", "note", MOVE_HINT);

    toolsText.appendChild(moveHint);
    toolsText.appendChild(devLine);
    tools.appendChild(toolsText);
    stageTop.appendChild(pageLabel);
    stageTop.appendChild(pageChips);
    stageTop.appendChild(pictures);
    // Neither a page to choose nor a pictures count: no row over the grid.
    stageTop.hidden = pageChips.hidden && pictures.hidden;
    stageMain.appendChild(grid);
    stage.appendChild(stageTop);
    stage.appendChild(stageMain);

    // The dock: the cards of the selected button, beside the stage or under
    // it. panelShow is the one place that hears of a change of the
    // selected button.
    var panel = el("div", "bdock");

    body.appendChild(stage);
    body.appendChild(panel);
    work.appendChild(tools);
    work.appendChild(body);
    node.appendChild(bar);
    node.appendChild(problem);
    node.appendChild(work);

    function makePlace(position) {
      var b = el("button", "bplace");
      b.type = "button";
      var img = el("img");
      img.alt = "";
      img.draggable = false;
      var plus = el("span", "bplus", "+");
      plus.setAttribute("aria-hidden", "true");
      var mark = el("span", "bmark");
      b.appendChild(img);
      b.appendChild(plus);
      b.appendChild(mark);
      b.addEventListener("click", function () {
        pick(position, false);
      });
      b.addEventListener("keydown", function (e) {
        onPlaceKey(e, position);
      });
      b.addEventListener("dragstart", function (e) {
        if (!current(position)) {
          e.preventDefault();
          return;
        }
        dragFrom = position;
        // Onto a game profile's tab with Ctrl held, a copy (dropOn).
        e.dataTransfer.effectAllowed = "copyMove";
        e.dataTransfer.setData("text/plain", String(position));
        b.classList.add("dragging");
      });
      b.addEventListener("dragend", function () {
        dragFrom = -1;
        b.classList.remove("dragging");
        places.forEach(function (p) {
          p.node.classList.remove("drop");
        });
      });
      b.addEventListener("dragover", function (e) {
        if (dragFrom < 0) {
          return;
        }
        e.preventDefault();
        e.dataTransfer.dropEffect = "move";
        b.classList.toggle("drop", dragFrom !== position);
      });
      b.addEventListener("dragleave", function () {
        b.classList.remove("drop");
      });
      b.addEventListener("drop", function (e) {
        e.preventDefault();
        b.classList.remove("drop");
        if (dragFrom < 0 || dragFrom === position) {
          return;
        }
        var from = dragFrom;
        dragFrom = -1;
        ed.draft = move(ed.draft, { page: ed.page, position: from }, { page: ed.page, position: position });
        // The selection stays with the button it was on, wherever that
        // went; the dragged button is not opened, as opening it made the
        // page jump (decided on 2026-12-02).
        var went = function (p) {
          return p === from ? position : p === position ? from : p;
        };
        ed.selected = went(ed.selected);
        [ed.placing, ed.picking].forEach(function (at) {
          if (at && at.page === ed.page) {
            at.position = went(at.position);
            at.moved = true;
          }
        });
        // The problems of the last save named places; those moved.
        ed.errors = {};
        markLanded(ed.page, position);
        changed();
      });
      return { node: b, img: img, mark: mark };
    }

    // markLanded marks the place a moved or copied button landed on for
    // LANDED_MS, without selecting it.
    function markLanded(page, position) {
      if (landed) {
        clearTimeout(landed.timer);
      }
      landed = {
        page: page, position: position,
        timer: setTimeout(function () {
          landed = null;
          drawGrid();
        }, LANDED_MS)
      };
    }

    function current(position) {
      return find(ed.draft, ed.page, position);
    }

    function selectedButton() {
      return ed.selected >= 0 ? current(ed.selected) : null;
    }

    // pick selects a place; an empty place gets a new button. With open,
    // the edit panel takes the focus.
    function pick(position, open) {
      if (!ed.saved || !dev.hasPlace(ed.page, position)) {
        return;
      }
      if (!current(position)) {
        ed.draft.push(newButton(ed.page, position, dev.newTitle));
        ed.selected = position;
        changed();
      } else if (ed.selected !== position) {
        ed.selected = position;
        draw();
      }
      if (open) {
        panelOpen();
      }
    }

    function onPlaceKey(e, position) {
      var row = Math.floor(position / dev.columns);
      var col = position % dev.columns;
      var to = -1;
      if (e.key === "ArrowLeft" && col > 0) {
        to = position - 1;
      } else if (e.key === "ArrowRight" && col < dev.columns - 1) {
        to = position + 1;
      } else if (e.key === "ArrowUp" && row > 0) {
        to = position - dev.columns;
      } else if (e.key === "ArrowDown" && position + dev.columns < dev.places) {
        to = position + dev.columns;
      } else if (e.key === "Enter") {
        e.preventDefault();
        pick(position, true);
        return;
      } else if (e.key.indexOf("Arrow") !== 0) {
        return;
      }
      e.preventDefault();
      if (to >= 0 && dev.hasPlace(ed.page, to)) {
        ed.selected = to;
        draw();
        places[to].node.focus();
      }
    }

    function showPage(p) {
      if (ed.page === p) {
        return;
      }
      ed.page = p;
      ed.selected = -1;
      draw();
    }

    // Drawing

    function render(b) {
      var key = lookKey(b);
      if (pngs[key] || drawing[key]) {
        return;
      }
      drawing[key] = true;
      var look = newButton(b.page, b.position, null);
      look.title = b.title;
      look.titleX = typeof b.titleX === "number" ? b.titleX : null;
      look.titleY = typeof b.titleY === "number" ? b.titleY : null;
      look.titleSize = str(b.titleSize);
      look.font = str(b.font);
      look.label = b.label;
      look.color = b.color;
      look.symbol = b.symbol;
      look.picture = b.picture;
      look.pictureZoom = numOrNull(b.pictureZoom);
      look.pictureX = numOrNull(b.pictureX);
      look.pictureY = numOrNull(b.pictureY);
      look.plugin = str(b.plugin);
      look.pluginValue = str(b.pluginValue);
      look.pluginText = str(b.pluginText);
      api.call("renderButton", dev.id === "kb7" ? { button: look } : { button: look, device: dev.id }).then(function (res) {
        delete drawing[key];
        pngs[key] = { src: res && typeof res.png === "string" ? res.png : "" };
        // What Commander says of an own picture in its space, for its crop.
        if (look.picture && res && validFrame(res.picture)) {
          frames[look.picture] = res.picture;
        }
        drawGrid();
        drawPreview();
      }, function (err) {
        delete drawing[key];
        pngs[key] = { error: api.plainError("Could not draw this button", err) };
        drawGrid();
        drawPreview();
      });
    }

    // placeName names a place by its row and its place in the row.
    function placeName(position) {
      var row = Math.floor(position / dev.columns) + 1;
      var col = (position % dev.columns) + 1;
      return "Row " + row + ", place " + col;
    }

    function drawGrid() {
      grid.setAttribute("aria-label", dev.pages.length > 1 ? "Buttons on page " + ed.page : "Buttons");
      var focusAt = ed.selected >= 0 ? ed.selected : 0;
      places.forEach(function (p, position) {
        var n = p.node;
        var shown = dev.hasPlace(ed.page, position);
        n.hidden = !shown;
        var b = shown ? current(position) : null;
        var where = placeName(position);
        // While the user types, the place keeps the look it had.
        var held = b && lookHold && lookHold.page === b.page && lookHold.position === b.position;
        var drawn = b ? pngs[held ? lookHold.key : lookKey(b)] : null;
        if (b && !held) {
          render(b);
        }
        n.classList.toggle("empty", !b);
        n.classList.toggle("broken", !!(drawn && drawn.error));
        n.classList.toggle("flagged", !!(b && ed.errors[b.page + ":" + b.position]));
        n.classList.toggle("landed", !!(landed && shown && landed.page === ed.page && landed.position === position));
        n.draggable = !!b;
        n.setAttribute("aria-pressed", ed.selected === position ? "true" : "false");
        n.tabIndex = position === focusAt ? 0 : -1;
        var src = drawn && drawn.src ? drawn.src : "";
        if (p.img.getAttribute("src") !== src) {
          if (src) {
            p.img.src = src;
          } else {
            p.img.removeAttribute("src");
          }
        }
        p.img.hidden = !src;
        var mark = "";
        if (b && drawn && drawn.error) {
          mark = "!";
        } else if (b && !drawn) {
          mark = str(b.title);
        }
        if (p.mark.textContent !== mark) {
          p.mark.textContent = mark;
        }
        var label = b ? where + ": " + (str(b.title) || "button without a title") : where + ": empty, add a button";
        n.setAttribute("aria-label", label);
        n.title = drawn && drawn.error ? drawn.error : "";
      });
      pageBtns.forEach(function (b, i) {
        b.setAttribute("aria-pressed", dev.pages[i] === ed.page ? "true" : "false");
      });
    }

    function drawBar() {
      var dirty = isDirty();
      var lines = [];
      var cls = "bbar-text";
      if (ed.changed) {
        lines.push("This profile was changed outside Commander since you opened it. Save to replace that change, or Discard to load it.");
        cls += " warm";
      } else if (!dirty) {
        if (dev.notes && ed.notes.length > 0) {
          ed.notes = dev.notes(ed.savedAs);
        }
        lines = ed.notes.slice();
      }
      if (ed.flash) {
        lines.push(ed.flash);
      }
      if (ed.barError) {
        lines.push(ed.barError);
        cls += " error";
      }
      var text = lines.join("\n");
      if (barText.textContent !== text) {
        barText.textContent = text;
      }
      barText.className = cls;
      bar.hidden = lines.length === 0;
      bar.classList.toggle("dirty", !!ed.changed);
    }

    function draw() {
      var ready = !!ed.saved;
      problem.hidden = !ed.loadError;
      problem.textContent = ed.loadError;
      work.hidden = !ready;
      if (ready) {
        drawGrid();
        var used = typeof ed.saved.picturesUsed === "number" ? ed.saved.picturesUsed : 0;
        var slots = typeof ed.saved.pictureSlots === "number" ? ed.saved.pictureSlots : 15;
        var text = "Pictures: " + used + " of " + slots + " used";
        if (pictures.textContent !== text) {
          pictures.textContent = text;
        }
      }
      var line = ready && dev.line ? str(dev.line(ed.saved, ed.profile)) : "";
      if (devLine.textContent !== line) {
        devLine.textContent = line;
      }
      devLine.hidden = !line;
      drawBar();
      var b = selectedButton();
      panelShow(b, b ? ed.errors[b.page + ":" + b.position] || [] : []);
      var dirty = isDirty();
      if (dirty !== ed.wasDirty) {
        ed.wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
    }

    // changed is called after every change to the draft.
    function changed() {
      ed.notes = [];
      ed.barError = "";
      ed.flash = "";
      draw();
    }

    // The edit panel. Its controls are made once; panelShow only updates
    // them, so a field being typed in keeps its focus and caret.

    var shownPlace = ""; // profile:page:position of the button shown
    var lookMode = "style"; // "style" (Commander style) or "picture" (own picture)
    var pickBusy = ""; // "symbol", "picture", "font" or "step" while a dialog is open
    var pickError = { symbol: "", picture: "", font: "" };
    // stepPick is the step whose dialog is open, with its call; a dialog
    // that failed tells it under that step.
    var stepPick = null;
    var stepPickError = null;
    var drag = null; // {at, timer} while the title is dragged on the preview
    var rec = null; // the recording that runs: {mode, target}
    var recNoteText = "";
    var stepShape = null;
    var stepRows = [];
    var stepSel = -1; // the selected step, which shows Up, Down and Remove
    var stateShape = null;
    var lookHold = null; // {page, position, key}: the look a place keeps while typing
    var lookTimer = null;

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

    // setValue changes a field the user is not typing in.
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

    function showErr(p, text) {
      setText(p, text);
      p.hidden = !text;
    }

    function section(title, forId) {
      var sec = el("div", "bsec");
      var head = el(forId ? "label" : "h3", "label-caps bhead", title);
      if (forId) {
        head.htmlFor = forId;
      }
      sec.appendChild(head);
      return sec;
    }

    // card makes a card of the dock with its heading; its head row can
    // take more beside the heading.
    function card(title, cls) {
      var box = el("div", "bcard" + (cls ? " " + cls : ""));
      var head = el("div", "bcard-head");
      var h = el("h3", "", title);
      head.appendChild(h);
      box.appendChild(head);
      return { node: box, head: head, title: h };
    }

    function checkbox(id, text) {
      var wrap = el("label", "bcheck");
      var box = el("input");
      box.type = "checkbox";
      box.id = id;
      add(wrap, box, el("span", "", text));
      return { node: wrap, box: box };
    }

    // With no button selected the dock holds one card with the hint.
    var pnone = el("p", "muted");
    var noneCard = el("div", "bcard bnone");
    noneCard.appendChild(pnone);
    var form = el("div", "bform");
    var otherErr = errLine(); // errors for fields the panel has no control for

    // The panel's settings fold away with the toggle in the tools, and stay
    // folded for every button picked until opened again; the window
    // remembers the choice across restarts.
    var panelBody = panel;
    panelBody.id = "bp-settings-" + dev.id;
    var panelToggle = el("button", "linkbtn bpanel-toggle");
    panelToggle.type = "button";
    panelToggle.setAttribute("aria-controls", panelBody.id);
    panelToggle.addEventListener("click", function () {
      settingsFolded = !settingsFolded;
      writeFolded(settingsFolded);
      drawFold();
    });

    function drawFold() {
      setText(panelToggle, settingsFolded ? SHOW_SETTINGS : HIDE_SETTINGS);
      panelToggle.setAttribute("aria-expanded", settingsFolded ? "false" : "true");
      panelBody.hidden = settingsFolded;
    }

    // Title
    var titleSec = section("Title", "bp-title");
    var titleIn = el("input", "binput");
    titleIn.type = "text";
    titleIn.id = "bp-title";
    titleIn.autocomplete = "off";
    titleIn.addEventListener("input", function () {
      var v = titleIn.value;
      holdLook();
      edit("title", function (b) {
        b.title = v;
      });
    });
    var titleErr = errLine();
    titleSec.firstChild.id = "bp-title-head";
    // The card holds its settings as rows, a label beside its control:
    // frow makes one, with the controls in its second column.
    function frow(head) {
      var r = el("div", "bfrow");
      var ctl = el("div", "bfctl");
      for (var i = 1; i < arguments.length; i++) {
        ctl.appendChild(arguments[i]);
      }
      add(r, head, ctl);
      return r;
    }
    var titleRow = frow(titleSec.firstChild, titleIn, titleErr);

    // What the button shows: its title, or a value of a plugin, drawn with
    // the button's color, title place, size and font. The texts are those
    // of docs/design/plugins.md.
    function plugins() {
      var list = typeof api.plugins === "function" ? api.plugins() : [];
      return Array.isArray(list) ? list : [];
    }

    function pluginOf(id) {
      var list = plugins();
      for (var i = 0; i < list.length; i++) {
        if (list[i] && list[i].id === id) {
          return list[i];
        }
      }
      return null;
    }

    function offers(p, what) {
      return p && Array.isArray(p[what]) ? p[what] : [];
    }

    // firstOffering is the first plugin that offers what ("values",
    // "actions"), or null.
    function firstOffering(what) {
      var list = plugins();
      for (var i = 0; i < list.length; i++) {
        if (offers(list[i], what).length > 0) {
          return list[i];
        }
      }
      return null;
    }

    // fillSelect gives a list the options [value, text], and the one it
    // holds now when that is not among them, and selects value.
    function fillSelect(select, opts, value) {
      if (value && !opts.some(function (o) {
        return o[0] === value;
      })) {
        opts = opts.concat([[value, value]]);
      }
      var shape = canonical(opts);
      if (select.getAttribute("data-shape") !== shape) {
        select.setAttribute("data-shape", shape);
        select.replaceChildren.apply(select, opts.map(function (o) {
          var n = el("option", "", o[1]);
          n.value = o[0];
          return n;
        }));
      }
      if (select.value !== value) {
        select.value = value;
      }
    }

    function namedOptions(list) {
      return list.map(function (n) {
        return [str(n.id), str(n.name) || str(n.id)];
      });
    }

    var showsBox = el("div", "bfrow bshows");
    var showsSeg = el("div", "seg");
    showsSeg.setAttribute("role", "group");
    showsSeg.setAttribute("aria-label", "Shows");
    var showsTitle = el("button", "", "Title");
    showsTitle.type = "button";
    var showsValue = el("button", "", "Plugin value");
    showsValue.type = "button";
    showsTitle.addEventListener("click", function () {
      edit("plugin", function (b) {
        b.plugin = "";
        b.pluginValue = "";
        b.pluginText = "";
      });
    });
    showsValue.addEventListener("click", function () {
      edit("plugin", function (b) {
        if (b.plugin) {
          return;
        }
        var p = firstOffering("values");
        if (!p) {
          return;
        }
        b.plugin = str(p.id);
        b.pluginValue = str(p.values[0].id);
        b.pluginText = VALUE;
      });
    });
    add(showsSeg, showsTitle, showsValue);
    add(showsBox, el("h3", "label-caps bhead", "Shows"), add(el("div", "bfctl"), showsSeg));

    var valueBox = el("div", "bvalue");
    var pluginLabel = el("label", "label-caps bhead", "Plugin");
    pluginLabel.htmlFor = "bp-plugin";
    var pluginIn = el("select", "binput");
    pluginIn.id = "bp-plugin";
    pluginIn.addEventListener("change", function () {
      var v = pluginIn.value;
      edit("plugin", function (b) {
        b.plugin = v;
        var p = pluginOf(v);
        b.pluginValue = offers(p, "values").length > 0 ? str(p.values[0].id) : "";
      });
    });
    var valueLabel = el("label", "label-caps bhead", "Value");
    valueLabel.htmlFor = "bp-value";
    var valueIn = el("select", "binput");
    valueIn.id = "bp-value";
    valueIn.addEventListener("change", function () {
      var v = valueIn.value;
      edit("plugin", function (b) {
        b.pluginValue = v;
      });
    });
    var textLabel = el("label", "label-caps bhead", "Text");
    textLabel.htmlFor = "bp-ptext";
    var textIn = el("input", "binput");
    textIn.type = "text";
    textIn.id = "bp-ptext";
    textIn.autocomplete = "off";
    textIn.setAttribute("aria-describedby", "bp-ptext-hint");
    textIn.addEventListener("input", function () {
      var v = textIn.value;
      holdLook();
      edit("plugin", function (b) {
        b.pluginText = v;
      });
    });
    var textHint = el("p", "note", "{value} is replaced by the plugin's value.");
    textHint.id = "bp-ptext-hint";
    var pluginErr = errLine();
    add(valueBox, frow(pluginLabel, pluginIn), frow(valueLabel, valueIn), frow(textLabel, textIn, textHint, pluginErr));

    // drawShows shows the choice and the plugin value's fields of b; only
    // on a device whose buttons may show a plugin value (not the KB7).
    function drawShows(b) {
      var on = dev.pluginValues && !!str(b.plugin);
      showsBox.hidden = !dev.pluginValues || (!on && plugins().length === 0);
      showsTitle.setAttribute("aria-pressed", on ? "false" : "true");
      showsValue.setAttribute("aria-pressed", on ? "true" : "false");
      // Only a plugin that runs has said which values it has.
      showsValue.disabled = !on && !firstOffering("values");
      titleRow.hidden = on;
      valueBox.hidden = !on;
      if (!on) {
        return;
      }
      fillSelect(pluginIn, namedOptions(plugins()), str(b.plugin));
      fillSelect(valueIn, namedOptions(offers(pluginOf(b.plugin), "values")), str(b.pluginValue));
      setValue(textIn, str(b.pluginText));
    }

    // Where the title is, its size and its font: the preview shows the
    // button as the device does (on the DisplayPad with the rim that hides
    // its outer pixels), and the title is dragged on it.
    var titleLook = el("div", "btitlelook");
    var preview = el("div", "bpreview" + (dev.gridClass ? " " + dev.gridClass : ""));
    preview.tabIndex = 0;
    preview.setAttribute("role", "img");
    preview.setAttribute("aria-labelledby", "bp-title-head");
    preview.setAttribute("aria-describedby", "bp-drag-note");
    var previewImg = el("img");
    previewImg.alt = "";
    previewImg.draggable = false;
    var previewMark = el("span", "bpreview-mark");
    previewMark.setAttribute("aria-hidden", "true");
    add(preview, previewImg, previewMark);
    var dragNote = el("p", "note", "Drag the title to place it.");
    dragNote.id = "bp-drag-note";

    // placeAt is the title's place for a point of the preview (client
    // coordinates), as fractions of the picture.
    function placeAt(cx, cy) {
      var r = preview.getBoundingClientRect();
      var w = preview.clientWidth;
      var h = preview.clientHeight;
      var box = dev.box;
      if (!w || !h) {
        return null;
      }
      var px = (cx - r.left - preview.clientLeft) / w * box.w;
      var py = (cy - r.top - preview.clientTop) / h * box.h;
      return { x: fraction((px - box.x) / box.pw), y: fraction((py - box.y) / box.ph) };
    }

    function placeTitle(at) {
      edit("title", function (b) {
        b.titleX = at.x;
        b.titleY = at.y;
      });
    }

    function dragTo(e) {
      var at = placeAt(e.clientX, e.clientY);
      if (!at || !drag) {
        return;
      }
      drag.at = at;
      showMark(at);
      // The picture is drawn again at most every LOOK_PAUSE while dragging.
      if (!drag.timer) {
        drag.timer = setTimeout(function () {
          if (drag) {
            drag.timer = null;
            placeTitle(drag.at);
          }
        }, LOOK_PAUSE);
      }
    }

    function dragEnd() {
      if (!drag) {
        return;
      }
      var d = drag;
      drag = null;
      if (d.timer) {
        clearTimeout(d.timer);
      }
      dragSignal(false);
      if (d.at) {
        placeTitle(d.at);
      }
    }

    preview.addEventListener("pointerdown", function (e) {
      if (e.button !== 0 || !selectedButton() || lookMode !== "style") {
        return;
      }
      e.preventDefault();
      preview.focus();
      if (preview.setPointerCapture) {
        preview.setPointerCapture(e.pointerId);
      }
      if (drag) {
        return;
      }
      drag = { at: null, timer: null };
      dragSignal(true);
      dragTo(e);
    });
    preview.addEventListener("pointermove", function (e) {
      if (drag) {
        dragTo(e);
      }
    });
    preview.addEventListener("pointerup", dragEnd);
    preview.addEventListener("pointercancel", dragEnd);
    preview.addEventListener("lostpointercapture", dragEnd);
    // The keyboard moves the title by a pixel of the picture, by ten with
    // Shift.
    preview.addEventListener("keydown", function (e) {
      var b = selectedButton();
      var dx = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0;
      var dy = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
      if (!b || (!dx && !dy)) {
        return;
      }
      e.preventDefault();
      var step = e.shiftKey ? 10 : 1;
      var at = titlePlace(b);
      placeTitle({ x: fraction(at.x + dx * step / PIC_W), y: fraction(at.y + dy * step / PIC_H) });
    });

    // showMark puts the mark of the title's center on the preview.
    function showMark(at) {
      var box = dev.box;
      previewMark.style.left = ((box.x + at.x * box.pw) / box.w * 100) + "%";
      previewMark.style.top = ((box.y + at.y * box.ph) / box.h * 100) + "%";
    }

    var sizeHead = el("h3", "label-caps bhead", "Title size");
    var sizeSeg = el("div", "seg");
    sizeSeg.setAttribute("role", "group");
    sizeSeg.setAttribute("aria-label", "Title size");
    var sizeBtns = SIZES.map(function (s) {
      var b = el("button", "", s[1]);
      b.type = "button";
      b.addEventListener("click", function () {
        edit("title", function (x) {
          x.titleSize = s[0] === "medium" ? "" : s[0];
        });
      });
      sizeSeg.appendChild(b);
      return b;
    });
    var resetRow = el("div", "row");
    var resetTitle = smallBtn("Reset title position");
    resetTitle.addEventListener("click", function () {
      var at = dev.newTitle;
      edit("title", function (b) {
        b.titleX = at ? at.x : null;
        b.titleY = at ? at.y : null;
      });
    });
    resetRow.appendChild(resetTitle);

    var fontHead = el("label", "label-caps bhead", "Font");
    fontHead.htmlFor = "bp-font";
    var fontIn = el("select", "binput");
    fontIn.id = "bp-font";
    fontIn.addEventListener("change", function () {
      var v = fontIn.value;
      edit("font", function (b) {
        b.font = v;
      });
    });
    var fontShape = null;
    var fontRow = el("div", "row");
    var chooseFontBtn = smallBtn("Choose font");
    chooseFontBtn.addEventListener("click", chooseFont);
    var defaultFont = smallBtn("Default font");
    defaultFont.addEventListener("click", function () {
      pickError.font = "";
      edit("font", function (b) {
        b.font = "";
      });
    });
    add(fontRow, fontIn, chooseFontBtn, defaultFont);
    var fontErr = errLine();

    // The preview, its note and Reset title position stand on the stage;
    // the size and the font are rows of the card.
    add(titleLook, frow(sizeHead, sizeSeg), frow(fontHead, fontRow, fontErr));

    // drawFonts fills the font list: the built-in fonts, the default as
    // "", and the button's own font file when it has one.
    function drawFonts(b) {
      var own = b.font && FONTS.indexOf(b.font) < 0 ? b.font : "";
      var shape = canonical([own]);
      if (shape !== fontShape) {
        fontShape = shape;
        var opts = FONTS.map(function (name, i) {
          var o = el("option", "", name);
          o.value = i === 0 ? "" : name;
          return o;
        });
        if (own) {
          var o = el("option", "", fontWords(own));
          o.value = own;
          opts.push(o);
        }
        fontIn.replaceChildren.apply(fontIn, opts);
      }
      var v = b.font === FONTS[0] ? "" : str(b.font);
      if (fontIn.value !== v) {
        fontIn.value = v;
      }
    }

    // drawPreview shows the selected button's picture on the preview, and
    // the mark where its title is. A picture still being drawn leaves the
    // one before.
    function drawPreview() {
      var b = selectedButton();
      if (!b) {
        return;
      }
      var drawn = pngs[lookKey(b)];
      var src = drawn && drawn.src ? drawn.src : "";
      if (src && previewImg.getAttribute("src") !== src) {
        previewImg.src = src;
      }
      if (drawn && drawn.error) {
        previewImg.removeAttribute("src");
        cropImg.removeAttribute("src");
      }
      previewImg.hidden = !previewImg.getAttribute("src");
      drawCrop(b, src);
      if (!drag) {
        showMark(titlePlace(b));
      }
    }

    // Look
    var lookSec = section("Look");
    var lookSeg = el("div", "seg");
    lookSeg.setAttribute("role", "group");
    lookSeg.setAttribute("aria-label", "Look");
    var styleChoice = el("button", "", "Commander style");
    styleChoice.type = "button";
    var pictureChoice = el("button", "", "Custom picture");
    pictureChoice.type = "button";
    styleChoice.addEventListener("click", function () {
      lookMode = "style";
      var b = selectedButton();
      if (b && b.picture) {
        edit("picture", function (x) {
          x.picture = "";
          noCrop(x);
        });
      } else {
        draw();
      }
    });
    pictureChoice.addEventListener("click", function () {
      lookMode = "picture";
      draw();
    });
    add(lookSeg, styleChoice, pictureChoice);

    var styleBox = el("div", "blook");
    var swatches = el("div", "bswatches");
    swatches.setAttribute("role", "group");
    swatches.setAttribute("aria-label", "Color");
    var swatchBtns = PALETTE.map(function (c) {
      var s = el("button", "bswatch");
      s.type = "button";
      s.style.backgroundColor = c;
      s.setAttribute("aria-label", "Color " + c);
      s.title = c;
      s.addEventListener("click", function () {
        edit("color", function (b) {
          b.color = c;
        });
      });
      swatches.appendChild(s);
      return s;
    });
    var anyWrap = el("label", "bany");
    var anyIn = el("input");
    anyIn.type = "color";
    anyIn.addEventListener("input", function () {
      var v = String(anyIn.value).toUpperCase();
      holdLook();
      edit("color", function (b) {
        b.color = v;
      });
    });
    add(anyWrap, anyIn, el("span", "", "Any color"));
    swatches.appendChild(anyWrap);
    var colorErr = errLine();
    var symbolText = el("p", "note");
    var symbolRow = el("div", "row");
    var chooseSymbol = smallBtn("Choose symbol");
    chooseSymbol.addEventListener("click", function () {
      choose("symbol");
    });
    var noSymbol = smallBtn("No symbol");
    noSymbol.addEventListener("click", function () {
      pickError.symbol = "";
      edit("symbol", function (b) {
        b.symbol = "";
      });
    });
    add(symbolRow, chooseSymbol, noSymbol, symbolText);
    var symbolErr = errLine();
    add(styleBox, swatches, colorErr, symbolRow, symbolErr);

    var pictureBox = el("div", "blook");
    var pictureText = el("p", "note");
    var chooseRow = el("div", "row");
    var choosePicture = smallBtn("Choose picture");
    choosePicture.addEventListener("click", function () {
      choose("picture");
    });
    add(chooseRow, choosePicture, pictureText);
    var pictureErr = errLine();

    // What part of the own picture shows: the preview has the shape of the
    // space the picture is drawn in (on the DisplayPad the whole key, with
    // a line where its rim starts to hide it), the picture is dragged on it
    // or moved with the arrow keys (a pixel of the space at a time, ten
    // with Shift), and Zoom makes it larger. The picture file stays as it
    // is; the button keeps the zoom and the point shown at the center.
    var cropBox = el("div", "bcropbox");
    var cropPreview = el("div", "bpreview bcrop" + (dev.gridClass ? " " + dev.gridClass : ""));
    cropPreview.tabIndex = 0;
    cropPreview.setAttribute("role", "img");
    cropPreview.setAttribute("aria-labelledby", "bp-look-head");
    cropPreview.setAttribute("aria-describedby", "bp-crop-note");
    var cropImg = el("img");
    cropImg.alt = "";
    cropImg.draggable = false;
    add(cropPreview, cropImg);
    if (dev.rim > 0) {
      var cropRim = el("span", "bpreview-rim");
      cropRim.setAttribute("aria-hidden", "true");
      cropRim.style.inset = (dev.rim * 100) + "%";
      add(cropPreview, cropRim);
    }
    var cropNote = el("p", "note", CROP_TEXTS.drag);
    cropNote.id = "bp-crop-note";
    var zoomHead = el("label", "label-caps bhead", CROP_TEXTS.zoom);
    zoomHead.htmlFor = "bp-zoom";
    var zoomIn = el("input", "brange");
    zoomIn.type = "range";
    zoomIn.min = "0";
    zoomIn.max = String(ZOOM_STEPS);
    zoomIn.step = "1";
    zoomIn.id = "bp-zoom";
    holdRedraws(zoomIn);
    var cropRow = el("div", "row");
    var fitBtn = smallBtn(CROP_TEXTS.fit);
    var fillBtn = smallBtn(CROP_TEXTS.fill);
    var resetCrop = smallBtn(CROP_TEXTS.reset);
    add(cropRow, fitBtn, fillBtn, resetCrop);
    // The preview and its note stand on the stage, in the place of the
    // title's; Zoom, Fit, Fill and Reset picture stay in the card.
    add(cropBox, zoomHead, zoomIn, cropRow);

    // cropFrame is what Commander said of the selected button's picture in
    // its space, or null while it has not drawn it yet.
    function cropFrame(b) {
      var f = b && b.picture ? frames[b.picture] : null;
      return validFrame(f) ? f : null;
    }

    function placePicture(at) {
      edit("picture", function (b) {
        b.pictureX = at.x;
        b.pictureY = at.y;
      });
    }

    function setZoom(z) {
      edit("picture", function (b) {
        b.pictureZoom = z > 1 ? z : null;
      });
    }

    zoomIn.addEventListener("input", function () {
      var f = cropFrame(selectedButton());
      if (!f) {
        return;
      }
      var z = zoomOfStep(f, Number(zoomIn.value));
      // The grid and the preview draw again once the slider rests.
      holdLook();
      setZoom(z);
    });
    fitBtn.addEventListener("click", function () {
      setZoom(1);
    });
    fillBtn.addEventListener("click", function () {
      var f = cropFrame(selectedButton());
      if (f) {
        setZoom(fillZoom(f));
      }
    });
    resetCrop.addEventListener("click", function () {
      edit("picture", noCrop);
    });

    var cropDrag = null; // {x0, y0, from, at, timer} while the picture is dragged

    function cropDragTo(e) {
      var b = selectedButton();
      var f = cropFrame(b);
      var w = cropPreview.clientWidth;
      if (!cropDrag || !f || !w) {
        return;
      }
      // Pixels of the space per pixel of the preview.
      var k = dev.box.w / w;
      cropDrag.at = cropMove(f, b.pictureZoom, cropDrag.from, (e.clientX - cropDrag.x0) * k, (e.clientY - cropDrag.y0) * k);
      // The picture is drawn again at most every LOOK_PAUSE while dragging.
      if (!cropDrag.timer) {
        cropDrag.timer = setTimeout(function () {
          if (cropDrag) {
            cropDrag.timer = null;
            if (cropDrag.at) {
              placePicture(cropDrag.at);
            }
          }
        }, LOOK_PAUSE);
      }
    }

    // cropDragEnd ends a drag of the picture; keep: what it reached stays.
    function cropDragEnd(keep) {
      if (!cropDrag) {
        return;
      }
      var d = cropDrag;
      cropDrag = null;
      if (d.timer) {
        clearTimeout(d.timer);
      }
      dragSignal(false);
      if (keep && d.at) {
        placePicture(d.at);
      }
    }

    cropPreview.addEventListener("pointerdown", function (e) {
      var b = selectedButton();
      var f = cropFrame(b);
      if (e.button !== 0 || !f || cropDrag) {
        return;
      }
      e.preventDefault();
      cropPreview.focus();
      if (cropPreview.setPointerCapture) {
        cropPreview.setPointerCapture(e.pointerId);
      }
      cropDrag = { x0: e.clientX, y0: e.clientY, from: cropCenter(f, b.pictureZoom, b.pictureX, b.pictureY), at: null, timer: null };
      dragSignal(true);
    });
    cropPreview.addEventListener("pointermove", function (e) {
      if (cropDrag) {
        cropDragTo(e);
      }
    });
    cropPreview.addEventListener("pointerup", function () {
      cropDragEnd(true);
    });
    cropPreview.addEventListener("pointercancel", function () {
      cropDragEnd(true);
    });
    cropPreview.addEventListener("lostpointercapture", function () {
      cropDragEnd(true);
    });
    cropPreview.addEventListener("keydown", function (e) {
      var b = selectedButton();
      var f = cropFrame(b);
      var dx = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0;
      var dy = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
      if (!f || (!dx && !dy)) {
        return;
      }
      e.preventDefault();
      var step = e.shiftKey ? 10 : 1;
      placePicture(cropMove(f, b.pictureZoom, cropCenter(f, b.pictureZoom, b.pictureX, b.pictureY), dx * step, dy * step));
    });

    // drawCrop shows the part of the selected button's picture that shows.
    function drawCrop(b, src) {
      cropBox.hidden = !b.picture;
      cropPreview.hidden = cropNote.hidden = !b.picture;
      if (!b.picture) {
        return;
      }
      if (src && cropImg.getAttribute("src") !== src) {
        cropImg.src = src;
      }
      cropImg.hidden = !cropImg.getAttribute("src");
      var f = cropFrame(b);
      zoomIn.disabled = !f;
      fillBtn.disabled = !f;
      if (f) {
        setValue(zoomIn, String(stepOfZoom(f, b.pictureZoom)));
      }
      fitBtn.disabled = typeof b.pictureZoom !== "number";
      resetCrop.disabled = typeof b.pictureZoom !== "number" && typeof b.pictureX !== "number";
    }

    add(pictureBox, el("p", "note", "The title isn't shown on a custom picture."), chooseRow, cropBox, pictureErr);
    lookSec.firstChild.id = "bp-look-head";
    // The colors and the symbol, or the own picture, take the card's whole
    // width under the row of the look, so the colors stay one row.
    var lookRow = frow(lookSec.firstChild, lookSeg);

    // When pressed
    var stepsCard = card("When pressed", "bstepcard");
    var stepsSec = stepsCard.node;
    var stepList = el("ol", "bsteps");
    var noSteps = el("p", "note", "No steps yet: add one, or record keys.");
    var stepsErr = errLine();
    var stepActs = el("div", "row");
    var addStepBtn = smallBtn("Add step");
    addStepBtn.setAttribute("aria-expanded", "false");
    addStepBtn.addEventListener("click", function () {
      setMenu(addMenu.hidden);
    });
    var recordBtn = smallBtn("Record keys");
    recordBtn.addEventListener("click", function () {
      if (rec && rec.mode === "steps") {
        stopRecording(true);
      } else {
        startRecording("steps", -1);
      }
    });
    add(stepActs, addStepBtn, recordBtn);

    var pluginStepBtn = null; // Plugin action, shown while a plugin offers an action
    var addMenu = el("div", "bmenu");
    addMenu.hidden = true;
    addMenu.setAttribute("role", "group");
    addMenu.setAttribute("aria-label", "Add step");
    [
      ["keys", "Press keys"],
      ["wait", "Wait"],
      ["run", "Start a program"],
      ["open", "Open a website, file or folder"],
      ["plugin", "Plugin action"],
      ["game", "Switch game profile"]
    ].forEach(function (k) {
      var b = smallBtn(k[1]);
      stepHelp(b, k[0]);
      b.addEventListener("click", function () {
        setMenu(false);
        addStep(k[0]);
      });
      addMenu.appendChild(b);
      if (k[0] === "plugin") {
        pluginStepBtn = b;
      }
    });

    var recBox = el("div", "brec");
    recBox.hidden = true;
    var recText = el("p", "brec-text");
    recText.setAttribute("aria-live", "polite");
    var recCaps = el("div", "bcaps");
    var recPick = el("select", "binput");
    recPick.setAttribute("aria-label", "Add a key from the list");
    recPick.addEventListener("change", function () {
      var name = recPick.value;
      recPick.value = "";
      if (rec && rec.mode === "chord" && chordRec.pick(name)) {
        drawRecording();
      }
    });
    var pickFirst = el("option", "", "Add a key from the list");
    pickFirst.value = "";
    recPick.appendChild(pickFirst);
    K.KEY_LIST.forEach(function (name) {
      var o = el("option", "", K.keyWords(name));
      o.value = name;
      recPick.appendChild(o);
    });
    var recRow = el("div", "row");
    var recDoneBtn = smallBtn("Done");
    recDoneBtn.addEventListener("click", function () {
      stopRecording(true);
    });
    var recCancel = smallBtn("Cancel");
    recCancel.addEventListener("click", function () {
      stopRecording(false);
    });
    add(recRow, recPick, recDoneBtn, recCancel);
    var recNote = el("p", "note");
    recNote.hidden = true;
    // The line about the keys Windows keeps stands in the box of a
    // recording, where such a key is missed, so the card keeps its room for
    // the steps.
    var winNote = el("p", "note", "Windows keeps some keys for itself, such as the Windows key combinations and Print Screen; add those with Add step.");
    add(recBox, recText, recCaps, recRow, winNote);
    add(stepsSec, stepList, noSteps, stepsErr, stepActs, addMenu, recBox, recNote);

    // Options
    var optSec = card("Options", "boptcard").node;
    var hold = checkbox("bp-hold", "Hold while pressed");
    var holdWhy = el("p", "note");
    var holdErr = errLine();
    hold.box.addEventListener("change", function () {
      var on = !!hold.box.checked;
      edit("mode", function (b) {
        b.hold = on && holdAllowed(b) && !(b.confirmMs > 0);
      });
    });
    var confirmBox = checkbox("bp-confirm", "Hold to confirm");
    var confirmWhy = el("p", "note");
    var confirmRow = el("div", "row bconfirm");
    var confirmIn = el("input", "brange");
    confirmIn.type = "range";
    confirmIn.min = "0.2";
    confirmIn.max = "5";
    confirmIn.step = "0.1";
    confirmIn.setAttribute("aria-label", "How long to hold");
    var confirmVal = el("span", "bconfirm-val");
    add(confirmRow, confirmIn, confirmVal);
    var confirmErr = errLine();
    confirmBox.box.addEventListener("change", function () {
      var on = !!confirmBox.box.checked;
      edit("confirm", function (b) {
        if (on && !b.hold && b.steps.length > 0) {
          b.confirmMs = b.confirmMs > 0 ? b.confirmMs : 1000;
        } else {
          b.confirmMs = 0;
        }
      });
    });
    confirmIn.addEventListener("input", function () {
      var ms = Math.round(parseFloat(confirmIn.value) * 10) * 100;
      edit("confirm", function (b) {
        b.confirmMs = Math.min(5000, Math.max(200, ms));
      });
    });
    var stateWrap = el("div", "bstate");
    var stateLabel = el("label", "", "Switch status light on or off");
    stateLabel.htmlFor = "bp-state";
    var stateIn = el("select", "binput");
    stateIn.id = "bp-state";
    stateIn.addEventListener("change", function () {
      var v = stateIn.value;
      edit("state", function (b) {
        b.state = v;
      });
    });
    var stateErr = errLine();
    add(stateWrap, stateLabel, stateIn, stateErr);
    // The two ways to hold stand beside each other where the card allows.
    var holds = el("div", "bholds");
    add(holds, add(el("div", "bhold"), hold.node, holdWhy, holdErr), add(el("div", "bhold"), confirmBox.node, confirmWhy, confirmRow, confirmErr));
    add(optSec, holds, stateWrap);

    // Copy to..., Move to... and Delete (saving is the window's own bar)
    var panelActs = el("div", "row bacts");
    var copyToBtn = smallBtn(COPY_TO);
    copyToBtn.setAttribute("aria-haspopup", "dialog");
    copyToBtn.addEventListener("click", function () {
      openDialog("copy", copyToBtn);
    });
    var moveToBtn = smallBtn(MOVE_TO);
    moveToBtn.setAttribute("aria-haspopup", "dialog");
    moveToBtn.addEventListener("click", function () {
      openDialog("move", moveToBtn);
    });
    // Without the window's list of devices there is nowhere to send to.
    copyToBtn.hidden = moveToBtn.hidden = typeof api.targets !== "function";
    var panelDelete = smallBtn("Delete", "danger");
    panelDelete.addEventListener("click", deleteSelected);
    add(panelActs, copyToBtn, moveToBtn, panelDelete);

    // The stage's part of the selected button: its preview, which shows
    // the title to drag or, for an own picture, the part that shows; and
    // beside it or under it, its note, Reset title position, Copy to...,
    // Move to... and Delete.
    var selPic = el("div", "bsel-pic");
    add(selPic, preview, cropPreview);
    var selActs = el("div", "bsel-acts");
    add(selActs, dragNote, cropNote, resetRow, panelActs);
    add(stageMain, selPic, selActs);

    // The card of the selected button: its name with "Selected button"
    // beside it, and its settings as rows.
    var selCard = card("", "bselcard");
    selCard.node.setAttribute("role", "group");
    selCard.node.setAttribute("aria-labelledby", "bp-sel-name-" + dev.id);
    selCard.title.id = "bp-sel-name-" + dev.id;
    selCard.title.className = "bsel-name";
    selCard.head.appendChild(el("span", "note bsel-tag", "Selected button"));
    add(form, otherErr, showsBox, titleRow, valueBox, titleLook, lookRow, styleBox, pictureBox);
    selCard.node.appendChild(form);

    add(panelBody, noneCard, selCard.node, stepsSec, optSec);
    tools.appendChild(panelToggle);
    drawFold();

    // edit changes the selected button: fn changes it in place. The
    // problems a save found with that field go, since it was changed.
    function edit(field, fn) {
      changeSelected(function (b) {
        fn(b);
        tidy(b);
        dropErrors(b, function (e) {
          // A lighting state, or a plugin value, also answers "add at
          // least one step".
          return e.field === field || ((field === "state" || field === "plugin") && e.field === "action" && e.step < 0);
        });
      });
    }

    // dropErrors forgets the problems of button b that gone tells.
    function dropErrors(b, gone) {
      var key = b.page + ":" + b.position;
      var list = (ed.errors[key] || []).filter(function (e) {
        return !gone(e);
      });
      if (list.length > 0) {
        ed.errors[key] = list;
      } else {
        delete ed.errors[key];
      }
    }

    // holdLook keeps the grid on the selected button's current look until
    // the user has stopped typing for LOOK_PAUSE.
    function holdLook() {
      var b = selectedButton();
      if (!b) {
        return;
      }
      if (!lookHold || lookHold.page !== b.page || lookHold.position !== b.position) {
        lookHold = { page: b.page, position: b.position, key: lookKey(b) };
      }
      if (lookTimer) {
        clearTimeout(lookTimer);
      }
      lookTimer = setTimeout(releaseLook, LOOK_PAUSE);
    }

    function releaseLook() {
      if (lookTimer) {
        clearTimeout(lookTimer);
      }
      lookTimer = null;
      if (lookHold) {
        lookHold = null;
        drawGrid();
      }
    }

    // choose asks for a PNG with the file dialog and copies it into the
    // configuration folder as a symbol or a picture of the button.
    function choose(kind) {
      var b = selectedButton();
      if (!b || pickBusy) {
        return;
      }
      var gen = ed.gen;
      var at = ed.picking = { page: b.page, position: b.position };
      pickBusy = kind;
      pickError[kind] = "";
      draw();
      function done() {
        pickBusy = "";
        draw();
      }
      api.call("__pickPicture").then(function (res) {
        var path = res && typeof res.path === "string" ? res.path : "";
        if (!path) {
          return null; // canceled
        }
        return api.call("importPicture", { path: path, kind: kind });
      }).then(function (res) {
        pickBusy = "";
        if (!res || gen !== ed.gen) {
          done();
          return;
        }
        var rel = str(res.path);
        var target = ed.picking === at ? find(ed.draft, at.page, at.position) : null;
        if (!rel || !target) {
          done();
          return;
        }
        dropErrors(target, function (e) {
          return e.field === "symbol" || e.field === "picture";
        });
        var before = target.picture;
        if (kind === "symbol") {
          target.symbol = rel;
          target.picture = "";
        } else {
          target.picture = rel;
          target.symbol = "";
        }
        // Another picture starts at Fit; without one there is no crop.
        if (target.picture !== before) {
          noCrop(target);
        }
        changed();
      }, function (err) {
        pickError[kind] = api.plainError("Could not use this file", err);
        done();
      });
    }

    function pickedGone(page, position) {
      if (ed.picking && ed.picking.page === page && ed.picking.position === position) {
        ed.picking = null;
      }
    }

    // noCrop puts b's own picture back to Fit, centered: the fields left out.
    function noCrop(b) {
      b.pictureZoom = null;
      b.pictureX = null;
      b.pictureY = null;
    }

    // fileWords names a picked file without its folder and extension.
    function fileWords(path) {
      var name = String(path).split(/[\\/]/).pop();
      return name.replace(/\.png$/i, "");
    }

    function fontWords(path) {
      var name = String(path).split(/[\\/]/).pop();
      return name.replace(/\.(ttf|otf)$/i, "");
    }

    // chooseFont asks for a font file with the file dialog and copies it
    // into the configuration folder as the button's font.
    function chooseFont() {
      var b = selectedButton();
      if (!b || pickBusy) {
        return;
      }
      var gen = ed.gen;
      var at = ed.picking = { page: b.page, position: b.position };
      pickBusy = "font";
      pickError.font = "";
      draw();
      api.call("__pickFont").then(function (res) {
        var path = res && typeof res.path === "string" ? res.path : "";
        if (!path) {
          return null; // canceled
        }
        return api.call("importFont", { path: path });
      }).then(function (res) {
        pickBusy = "";
        var rel = res ? str(res.path) : "";
        var target = rel && gen === ed.gen && ed.picking === at ? find(ed.draft, at.page, at.position) : null;
        if (!target) {
          draw();
          return;
        }
        dropErrors(target, function (e) {
          return e.field === "font";
        });
        target.font = rel;
        changed();
      }, function () {
        pickBusy = "";
        pickError.font = FONT_FAILED;
        draw();
      });
    }

    function setMenu(open) {
      addMenu.hidden = !open;
      addStepBtn.setAttribute("aria-expanded", open ? "true" : "false");
      if (open && addMenu.firstChild) {
        addMenu.firstChild.focus();
      }
    }

    function addStep(kind) {
      if (kind === "keys") {
        startRecording("chord", -1);
        return;
      }
      var step = kind === "wait" ? { waitMs: 100 } : kind === "run" ? { run: "", args: [] } : { open: "" };
      if (kind === "plugin") {
        var p = firstOffering("actions");
        if (!p) {
          return;
        }
        step = { plugin: str(p.id), action: str(p.actions[0].id) };
      }
      if (kind === "game") {
        step = { game: gameNames()[0] };
      }
      edit("action", function (b) {
        b.steps.push(step);
        stepSel = b.steps.length - 1;
      });
      var row = stepRows[stepRows.length - 1];
      if (row && row.first) {
        row.first.focus();
      }
    }

    function moveStep(i, by) {
      var b = selectedButton();
      var j = i + by;
      if (!b || j < 0 || j >= b.steps.length) {
        return;
      }
      // The moved step stays selected, so its arrows stay under the focus.
      stepSel = j;
      edit("action", function (x) {
        var s = x.steps[i];
        x.steps[i] = x.steps[j];
        x.steps[j] = s;
      });
      var row = stepRows[j];
      if (row) {
        var to = by < 0 ? row.up : row.down;
        (to.disabled ? (by < 0 ? row.down : row.up) : to).focus();
      }
    }

    function removeStep(i) {
      edit("action", function (b) {
        b.steps.splice(i, 1);
        // The step that takes its place is selected, so Remove stays
        // under the focus.
        stepSel = Math.min(i, b.steps.length - 1);
      });
      var row = stepRows[Math.min(i, stepRows.length - 1)];
      (row ? row.remove : addStepBtn).focus();
    }

    function deleteSelected() {
      var b = selectedButton();
      if (!b) {
        return;
      }
      var position = b.position;
      ed.draft = ed.draft.filter(function (x) {
        return x !== b;
      });
      pickedGone(b.page, position);
      delete ed.errors[b.page + ":" + b.position];
      ed.selected = -1;
      changed();
      places[position].node.focus();
    }

    // Recording keys: the recorders of keys.js listen on the document only
    // while a recording runs. stepsRec records a sequence of steps into the
    // button; chordRec records the keys of one step.

    function noteSkipped() {
      var skipped = rec && rec.mode === "chord" ? chordRec.skipped() : stepsRec.skipped();
      if (skipped.length > 0) {
        recNoteText = "Commander can't press these keys, so they were skipped: " + skipped.join(", ") + ".";
      }
    }

    function makeDone(mode) {
      return function (steps) {
        noteSkipped();
        if (!selectedButton()) {
          drawRecording();
          return;
        }
        var target = rec ? rec.target : -1;
        edit("action", function (b) {
          if (mode === "chord" && target >= 0 && b.steps[target] && stepKind(b.steps[target]) === "keys") {
            b.steps[target] = steps[0];
          } else {
            steps.forEach(function (s) {
              b.steps.push(s);
            });
          }
        });
      };
    }

    function recStop() {
      noteSkipped();
      rec = null;
      drawRecording();
    }

    var stepsRec = K.recorder({ onDone: makeDone("steps"), onStop: recStop, onChange: drawRecording });
    var chordRec = K.recorder({
      oneChord: true,
      onDone: makeDone("chord"),
      onStop: recStop,
      onChange: drawRecording,
      // The key list works with the keyboard while picking a chord.
      ignore: function (e) {
        return e.target === recPick;
      }
    });

    function startRecording(mode, target) {
      stopRecording(true);
      setMenu(false);
      recNoteText = "";
      rec = { mode: mode, target: target };
      (mode === "chord" ? chordRec : stepsRec).start();
      drawRecording();
      (mode === "chord" ? recDoneBtn : recordBtn).focus();
    }

    // stopRecording ends the recording. With keep, what it caught goes into
    // the button: a chord still held, or the picked chord.
    function stopRecording(keep) {
      stepsRec.stop(keep);
      chordRec.stop(keep);
    }

    function drawRecording() {
      recBox.hidden = !rec;
      showErr(recNote, recNoteText);
      recNote.className = "note";
      recordBtn.textContent = rec && rec.mode === "steps" ? "Stop" : "Record keys";
      recordBtn.setAttribute("aria-pressed", rec && rec.mode === "steps" ? "true" : "false");
      if (!rec) {
        return;
      }
      var chord = rec.mode === "chord";
      setText(recText, chord ?
        "Press the keys for this step together, or add them from the list." :
        "Recording. A pause between keys becomes a Wait step. It stops when you select Stop or don't press a key for 10 seconds.");
      var keys = chord ? chordRec.chord() : stepsRec.chord();
      K.caps(keys, recCaps);
      recCaps.hidden = keys.length === 0;
      // Recording steps ends with Record keys, which reads Stop meanwhile.
      recRow.hidden = !chord;
      var skipped = chord ? chordRec.skipped() : stepsRec.skipped();
      if (skipped.length > 0) {
        showErr(recNote, "Commander can't press these keys, so they were skipped: " + skipped.join(", ") + ".");
      }
    }

    // The steps

    // stepHelp gives a step's name, or its choice in the menu of Add step,
  // the text that says what the step does: it shows on hover and is read
  // out. The texts stand inside the function, so they are there whenever
  // it is called.
  function stepHelp(node, kind) {
    var help = {
      keys: "Presses a key or a key combination, as if you typed it.",
      wait: "Waits this long before the next step.",
      run: "Starts a program. Arguments are options the program takes, and can stay empty.",
      open: "Opens a web address, a file or a folder the way Windows does: in your browser, in the program for that file, or in Explorer.",
      game: "Makes another game profile the active one on every device."
    };
    if (Object.prototype.hasOwnProperty.call(help, kind)) {
      node.title = help[kind];
      node.classList.add("bstep-help");
      // A step's name gets a small "?" behind it, which shows that there
      // is something to read; a choice in the menu is a button already.
      if (node.tagName !== "BUTTON") {
        var mark = el("span", "bstep-q", "?");
        mark.setAttribute("aria-hidden", "true");
        var text = node.textContent;
        var at = text.lastIndexOf(" ") + 1;
        var last = el("span", "bstep-last", text.slice(at));
        node.textContent = text.slice(0, at);
        last.appendChild(mark);
        node.appendChild(last);
      }
    }
  }
  // gameNames are the names of the game profiles a "Switch game profile"
    // step can switch to, Desktop first, as the sidebar lists them.
    function gameNames() {
      var list = typeof api.games === "function" ? api.games() : [];
      list = (Array.isArray(list) ? list : []).filter(function (n) {
        return typeof n === "string" && n !== "";
      });
      return list.length > 0 ? list : ["Desktop"];
    }

    function stepsShape(b) {
      return canonical(b.steps.map(function (s) {
        var kind = stepKind(s);
        return kind === "keys" ? s.keys : kind;
      }));
    }

    function makeStepRow(s, i, count) {
      var kind = stepKind(s);
      var li = el("li", "bstep");
      var num = el("span", "bstep-num", String(i + 1));
      num.setAttribute("aria-hidden", "true");
      var body = el("div", "bstep-body");
      var row = { node: li, kind: kind, first: null, inputs: {}, browse: [] };
      // withBrowse keeps field n together with its small Browse buttons, each
      // a [text, call] pair, which put the path chosen in a dialog in the
      // step's field. The two stand under the step's name: the buttons beside
      // the field, or under it when the step is too narrow.
      function withBrowse(n, field, pairs) {
        var group = el("span", "bstep-path");
        var btns = el("span", "bstep-browse");
        pairs.forEach(function (p) {
          var b = smallBtn(p[0]);
          // A press does not focus the button: the focus would select the
          // step, which narrows it and moves the button away before the
          // release. The click focuses it instead.
          b.addEventListener("mousedown", function (e) {
            e.preventDefault();
          });
          b.addEventListener("click", function () {
            b.focus();
            browseStep(i, kind, field, p[1]);
          });
          row.browse.push({ node: b, text: p[0], call: p[1] });
          btns.appendChild(b);
        });
        add(group, n, btns);
        return group;
      }
      function input(cls, label, onInput) {
        var n = el("input", "binput " + cls);
        n.type = "text";
        n.autocomplete = "off";
        n.setAttribute("aria-label", label + ", step " + (i + 1));
        n.addEventListener("input", function () {
          var v = n.value;
          edit("action", function (b) {
            if (b.steps[i]) {
              onInput(b.steps[i], v);
            }
          });
        });
        return n;
      }
      if (kind === "keys") {
        body.appendChild(el("span", "bstep-what", "Press keys"));
        stepHelp(body.lastChild, "keys");
        var caps = el("span", "bcaps");
        K.caps(s.keys, caps);
        body.appendChild(caps);
        var change = smallBtn("Change");
        change.setAttribute("aria-label", "Change the keys of step " + (i + 1));
        change.addEventListener("click", function () {
          startRecording("chord", i);
        });
        body.appendChild(change);
        row.first = change;
      } else if (kind === "wait") {
        body.appendChild(el("span", "bstep-what", "Wait"));
        stepHelp(body.lastChild, "wait");
        var ms = input("bms", "Wait in milliseconds", function (st, v) {
          var n = Number(v);
          st.waitMs = v.trim() === "" || !isFinite(n) ? 0 : n;
        });
        ms.type = "number";
        ms.min = "1";
        ms.max = String(WAIT_MAX);
        ms.step = "1";
        body.appendChild(ms);
        body.appendChild(el("span", "bstep-unit", "ms"));
        row.inputs.wait = ms;
        row.first = ms;
      } else if (kind === "run") {
        body.appendChild(el("span", "bstep-what", "Start a program"));
        stepHelp(body.lastChild, "run");
        var prog = input("bwide", "Program to start", function (st, v) {
          st.run = v;
        });
        prog.placeholder = "Program";
        var args = input("bwide", "Arguments", function (st, v) {
          st.args = splitArgs(v);
        });
        args.placeholder = "Arguments, if any";
        add(body, withBrowse(prog, "run", [["Browse", "__pickProgram"]]), args);
        row.inputs.run = prog;
        row.inputs.args = args;
        row.first = prog;
      } else if (kind === "open") {
        body.appendChild(el("span", "bstep-what", "Open"));
        stepHelp(body.lastChild, "open");
        var target = input("bwide", "Website, file or folder to open", function (st, v) {
          st.open = v;
        });
        target.placeholder = "A website, file or folder";
        add(body, withBrowse(target, "open", [["Browse file", "__pickFile"], ["Browse folder", "__pickFolder"]]));
        row.inputs.open = target;
        row.first = target;
      } else if (kind === "plugin") {
        body.appendChild(el("span", "bstep-what", "Plugin action"));
        var psel = el("select", "binput");
        psel.setAttribute("aria-label", "Plugin, step " + (i + 1));
        psel.addEventListener("change", function () {
          var v = psel.value;
          edit("action", function (b) {
            if (b.steps[i]) {
              var p = pluginOf(v);
              b.steps[i].plugin = v;
              b.steps[i].action = offers(p, "actions").length > 0 ? str(p.actions[0].id) : "";
            }
          });
        });
        var asel = el("select", "binput");
        asel.setAttribute("aria-label", "Action, step " + (i + 1));
        asel.addEventListener("change", function () {
          var v = asel.value;
          edit("action", function (b) {
            if (b.steps[i]) {
              b.steps[i].action = v;
            }
          });
        });
        add(body, psel, asel);
        row.inputs.plugin = psel;
        row.inputs.action = asel;
        row.first = psel;
      } else if (kind === "game") {
        body.appendChild(el("span", "bstep-what", "Switch game profile"));
        stepHelp(body.lastChild, "game");
        var gsel = el("select", "binput");
        gsel.setAttribute("aria-label", "Game profile, step " + (i + 1));
        gsel.addEventListener("change", function () {
          var v = gsel.value;
          edit("action", function (b) {
            if (b.steps[i]) {
              b.steps[i].game = v;
            }
          });
        });
        body.appendChild(gsel);
        row.inputs.game = gsel;
        row.first = gsel;
      } else {
        body.appendChild(el("span", "bstep-what", "A step Commander can't show"));
      }
      var acts = el("div", "bstep-acts");
      row.up = smallBtn(String.fromCharCode(0x2191), "bicon");
      row.up.setAttribute("aria-label", "Move step " + (i + 1) + " up");
      row.up.disabled = i === 0;
      row.up.addEventListener("click", function () {
        moveStep(i, -1);
      });
      row.down = smallBtn(String.fromCharCode(0x2193), "bicon");
      row.down.setAttribute("aria-label", "Move step " + (i + 1) + " down");
      row.down.disabled = i === count - 1;
      row.down.addEventListener("click", function () {
        moveStep(i, 1);
      });
      row.remove = smallBtn(String.fromCharCode(0xd7), "bicon");
      row.remove.setAttribute("aria-label", "Remove step " + (i + 1));
      row.remove.addEventListener("click", function () {
        removeStep(i);
      });
      add(acts, row.up, row.down, row.remove);
      row.acts = acts;
      row.err = errLine();
      body.appendChild(row.err);
      add(li, num, body, acts);
      // A click on the step, or the focus in it, selects it: its Up, Down
      // and Remove show then, after its own controls in the focus order.
      function selectStep() {
        if (stepSel !== i) {
          stepSel = i;
          markSteps();
        }
      }
      li.addEventListener("click", selectStep);
      li.addEventListener("focusin", selectStep);
      if (!row.first) {
        row.first = row.up.disabled ? row.remove : row.up;
      }
      return row;
    }

    // busy shows a Browse button of step i while its dialog is open, as
    // Browse on the game profile page does. Its name is what it reads, with
    // the step, so two steps of the same kind tell their buttons apart.
    function busy(b, on, text, i) {
      var shown = on ? "Choosing" : text;
      b.textContent = shown;
      b.setAttribute("aria-label", shown + ", step " + (i + 1));
      if (on) {
        b.setAttribute("aria-busy", "true");
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-busy");
        b.removeAttribute("aria-disabled");
      }
    }

    // browseStep asks for a path with a dialog and puts it in field of step
    // i, as typing it there would. Cancel changes nothing.
    function browseStep(i, kind, field, call) {
      var b = selectedButton();
      if (!b || pickBusy) {
        return;
      }
      var gen = ed.gen;
      var page = b.page;
      var position = b.position;
      pickBusy = "step";
      stepPick = { step: i, call: call };
      stepPickError = null;
      draw();
      function done() {
        pickBusy = "";
        stepPick = null;
        draw();
      }
      api.call(call).then(function (res) {
        var path = res && typeof res.path === "string" ? res.path : "";
        var cur = selectedButton();
        if (!path || gen !== ed.gen || !cur || cur.page !== page || cur.position !== position ||
          !cur.steps[i] || stepKind(cur.steps[i]) !== kind) {
          done();
          return;
        }
        pickBusy = "";
        stepPick = null;
        edit("action", function (x) {
          if (x.steps[i]) {
            x.steps[i][field] = path;
          }
        });
      }, function (err) {
        stepPickError = { step: i, text: api.plainError("Could not open the file dialog", err) };
        done();
      });
    }

    function drawSteps(b, errs, fresh) {
      var shape = stepsShape(b);
      if (fresh || shape !== stepShape) {
        stepShape = shape;
        stepRows = b.steps.map(function (s, i) {
          return makeStepRow(s, i, b.steps.length);
        });
        stepList.replaceChildren.apply(stepList, stepRows.map(function (r) {
          return r.node;
        }));
      }
      stepRows.forEach(function (row, i) {
        var s = b.steps[i];
        if (row.inputs.wait) {
          setValue(row.inputs.wait, typeof s.waitMs === "number" && s.waitMs > 0 ? String(s.waitMs) : "");
        }
        if (row.inputs.run) {
          setValue(row.inputs.run, s.run);
          // The arguments field keeps what was typed while it reads the same.
          if (document.activeElement !== row.inputs.args && canonical(splitArgs(row.inputs.args.value)) !== canonical(s.args || [])) {
            row.inputs.args.value = joinArgs(s.args);
          }
        }
        if (row.inputs.open) {
          setValue(row.inputs.open, s.open);
        }
        if (row.inputs.plugin) {
          fillSelect(row.inputs.plugin, namedOptions(plugins()), str(s.plugin));
          fillSelect(row.inputs.action, namedOptions(offers(pluginOf(s.plugin), "actions")), str(s.action));
        }
        if (row.inputs.game) {
          // A game profile renamed or deleted since stays listed under its
          // old name until another is picked.
          fillSelect(row.inputs.game, gameNames().map(function (n) {
            return [n, n];
          }), str(s.game));
        }
        row.browse.forEach(function (x) {
          busy(x.node, !!stepPick && stepPick.step === i && stepPick.call === x.call, x.text, i);
        });
        showErr(row.err, errs.filter(function (e) {
          return e.field === "action" && e.step === i;
        }).map(function (e) {
          return e.message;
        }).concat(stepPickError && stepPickError.step === i ? [stepPickError.text] : []).join("\n"));
      });
      noSteps.hidden = b.steps.length > 0;
      // A button that is picked starts with its first step selected.
      if (fresh || stepSel >= b.steps.length) {
        stepSel = fresh ? 0 : b.steps.length - 1;
      }
      markSteps();
    }

    // markSteps shows which step is selected: only that one shows its Up,
    // Down and Remove. A step Commander cannot show has nothing else to
    // focus, so it always shows them.
    function markSteps() {
      stepRows.forEach(function (row, i) {
        row.node.classList.toggle("on", i === stepSel);
        row.acts.hidden = i !== stepSel && row.kind !== "";
      });
    }

    function drawOptions(b) {
      var holdOK = holdAllowed(b);
      var confirmOn = b.confirmMs > 0;
      hold.box.checked = !!b.hold;
      hold.box.disabled = !b.hold && (!holdOK || confirmOn);
      setText(holdWhy, !holdOK ? "Only for a button whose one step is Press keys: the keys stay down while you press it." :
        confirmOn ? "Not together with Hold to confirm." : "The keys stay down while you press the button.");
      confirmBox.box.checked = confirmOn;
      confirmBox.box.disabled = !confirmOn && (!!b.hold || b.steps.length === 0);
      setText(confirmWhy, b.hold ? "Not together with Hold while pressed." :
        b.steps.length === 0 ? "Add a step first: there is nothing to confirm." :
          "The steps run only after you hold the button this long.");
      confirmRow.hidden = !confirmOn;
      var secs = Math.min(5, Math.max(0.2, (b.confirmMs || 1000) / 1000));
      setValue(confirmIn, String(secs));
      setText(confirmVal, (Math.round(b.confirmMs / 100) / 10).toFixed(1) + " s");
      var states = ed.saved && Array.isArray(ed.saved.states) ? ed.saved.states.slice() : [];
      if (b.state && states.indexOf(b.state) < 0) {
        states.push(b.state);
      }
      stateWrap.hidden = states.length === 0;
      var shape = canonical(states);
      if (shape !== stateShape) {
        stateShape = shape;
        var none = el("option", "", "None");
        none.value = "";
        stateIn.replaceChildren.apply(stateIn, [none].concat(states.map(function (s) {
          var o = el("option", "", s);
          o.value = s;
          return o;
        })));
      }
      if (stateIn.value !== str(b.state)) {
        stateIn.value = str(b.state);
      }
    }

    function messages(errs, field) {
      return errs.filter(function (e) {
        return e.field === field && !(field === "action" && e.step >= 0);
      }).map(function (e) {
        return e.message;
      }).join("\n");
    }

    // panelShow is called on every draw with the selected button, or null.
    function panelShow(b, errs) {
      var place = b ? ed.profile + ":" + b.page + ":" + b.position : "";
      var fresh = place !== shownPlace;
      if (fresh) {
        shownPlace = place;
        stopRecording(false);
        recNoteText = "";
        setMenu(false);
        pickError = { symbol: "", picture: "", font: "" };
        stepPickError = null;
        lookMode = b && b.picture ? "picture" : "style";
        // A drag does not carry over to another button.
        if (drag) {
          clearTimeout(drag.timer);
          drag = null;
          dragSignal(false);
        }
        cropDragEnd(false);
      }
      drawFold();
      noneCard.hidden = !!b;
      setText(pnone, ed.saved ? "Pick a button, or an empty place to add one." : "");
      form.hidden = selCard.node.hidden = stepsSec.hidden = optSec.hidden = !b;
      selPic.hidden = selActs.hidden = !b;
      if (!b) {
        stepShape = null;
        stepSel = -1;
        return;
      }
      if (b.picture) {
        lookMode = "picture";
      }
      // The card is named after the button, or its place while it has no
      // title.
      setText(selCard.title, str(b.title) || placeName(b.position));
      setValue(titleIn, str(b.title));
      showErr(titleErr, messages(errs, "title"));
      drawShows(b);
      showErr(pluginErr, messages(errs, "plugin"));
      if (pluginStepBtn) {
        pluginStepBtn.hidden = !firstOffering("actions");
      }
      // Own pictures show no title: nothing to place, size or set in a font.
      titleLook.hidden = preview.hidden = dragNote.hidden = resetRow.hidden = lookMode !== "style";
      drawPreview();
      var size = str(b.titleSize) || "medium";
      sizeBtns.forEach(function (s, i) {
        s.setAttribute("aria-pressed", SIZES[i][0] === size ? "true" : "false");
      });
      var home = dev.newTitle;
      resetTitle.disabled = home ? b.titleX === home.x && b.titleY === home.y : typeof b.titleX !== "number";
      drawFonts(b);
      chooseFontBtn.textContent = pickBusy === "font" ? "Choosing" : "Choose font";
      defaultFont.hidden = !b.font;
      showErr(fontErr, [messages(errs, "font"), pickError.font].filter(Boolean).join("\n"));

      styleChoice.setAttribute("aria-pressed", lookMode === "style" ? "true" : "false");
      pictureChoice.setAttribute("aria-pressed", lookMode === "picture" ? "true" : "false");
      styleBox.hidden = lookMode !== "style";
      pictureBox.hidden = lookMode !== "picture";
      var color = str(b.color).toUpperCase();
      var inPalette = false;
      swatchBtns.forEach(function (s, i) {
        var on = PALETTE[i] === color;
        inPalette = inPalette || on;
        s.setAttribute("aria-pressed", on ? "true" : "false");
      });
      anyWrap.classList.toggle("on", !inPalette && /^#[0-9A-F]{6}$/.test(color));
      if (/^#[0-9A-F]{6}$/.test(color)) {
        setValue(anyIn, color.toLowerCase());
      }
      showErr(colorErr, messages(errs, "color"));
      setText(symbolText, b.symbol ? "Symbol: " + fileWords(b.symbol) : "No symbol");
      noSymbol.hidden = !b.symbol;
      chooseSymbol.textContent = pickBusy === "symbol" ? "Choosing" : "Choose symbol";
      showErr(symbolErr, [messages(errs, "symbol"), pickError.symbol].filter(Boolean).join("\n"));
      setText(pictureText, b.picture ? "Picture: " + fileWords(b.picture) : "No picture chosen yet.");
      choosePicture.textContent = pickBusy === "picture" ? "Choosing" : "Choose picture";
      showErr(pictureErr, [messages(errs, "picture"), pickError.picture].filter(Boolean).join("\n"));

      drawSteps(b, errs, fresh);
      showErr(stepsErr, messages(errs, "action"));
      drawRecording();

      drawOptions(b);
      showErr(holdErr, messages(errs, "mode"));
      showErr(confirmErr, messages(errs, "confirm"));
      showErr(stateErr, messages(errs, "state"));
      // Problems with a field the panel has no control for show on top.
      var shownFields = ["title", "font", "color", "symbol", "picture", "plugin", "action", "mode", "confirm", "state"];
      showErr(otherErr, errs.filter(function (e) {
        return shownFields.indexOf(e.field) < 0;
      }).map(function (e) {
        return e.message;
      }).join("\n"));
    }

    function panelOpen() {
      // Folded away, the toggle that shows the settings takes the focus.
      var first = settingsFolded ? panelToggle : Array.prototype.filter.call(panelBody.querySelectorAll("button, input, select, textarea"), function (n) {
        return !n.closest("[hidden]");
      })[0];
      if (first) {
        first.focus();
      }
    }

    // changeSelected lets the edit panel change the selected button of the
    // draft: fn gets the button and changes it in place.
    function changeSelected(fn) {
      var b = selectedButton();
      if (b) {
        fn(b);
        changed();
      }
    }

    // Moving and copying to another game profile or device. Commander works
    // out where the button goes, on the drafts, and writes nothing: the
    // game profiles it changed besides this one wait in ed.others as unsaved
    // changes of this editor, and Save saves them all as one.

    function otherOf(device, profile) {
      for (var i = 0; i < ed.others.length; i++) {
        if (ed.others[i].device === device && ed.others[i].profile === profile) {
          return ed.others[i];
        }
      }
      return null;
    }

    // place moves (mode "move") or copies ("copy") the button at page and
    // position to the first free place of a game profile of a device. Its
    // Promise says whether it did.
    function place(mode, page, position, device, profile) {
      if (!ed.saved || ed.placing || ed.saving || !find(ed.draft, page, position)) {
        return Promise.resolve(false);
      }
      var own = device === dev.id && profile === ed.profile;
      if (own && mode !== "copy") {
        return Promise.resolve(false);
      }
      ed.placing = { page: page, position: position };
      ed.placing.done = askPlace(ed.placing, mode, device, profile, own);
      return ed.placing.done;
    }

    function askPlace(at, mode, device, profile, own) {
      var other = own ? null : otherOf(device, profile);
      var target = null;
      if (own) {
        target = { version: ed.saved.version, buttons: ed.draft, states: ed.saved.states || [] };
      } else if (other) {
        target = { version: other.version, buttons: other.buttons, states: other.states };
      }
      var sent = copy(ed.draft);
      return api.call("placeButton", {
        mode: mode, device: dev.id, profile: ed.profile, page: at.page, position: at.position,
        source: sent, to: { device: device, profile: profile }, target: target ? copy(target) : null
      }).then(function (res) {
        if (ed.placing !== at) {
          return false;
        }
        if (!same(ed.draft, sent) && find(ed.draft, at.page, at.position)) {
          return askPlace(at, mode, device, profile, own);
        }
        ed.placing = null;
        if (!same(ed.draft, sent)) {
          return false;
        }
        res = res && typeof res === "object" ? res : {};
        if (!res.ok || !Array.isArray(res.source) || !Array.isArray(res.target)) {
          ed.flash = "";
          ed.barError = str(res.error) || api.plainError("Could not read this profile", "Commander did not say why");
          draw();
          return false;
        }
        if (own) {
          ed.draft = res.target;
        } else {
          ed.draft = res.source;
          if (!other) {
            other = { device: device, profile: profile, version: str(res.version), states: Array.isArray(res.states) ? res.states : [] };
            ed.others.push(other);
          }
          other.buttons = res.target;
        }
        if (mode === "move") {
          pickedGone(at.page, at.position);
          delete ed.errors[at.page + ":" + at.position];
          if (ed.page === at.page && ed.selected === at.position) {
            ed.selected = -1;
          }
        }
        var landedAt = typeof res.page === "number" && typeof res.position === "number";
        if (own && landedAt) {
          markLanded(res.page, res.position);
        }
        changed();
        // Said once: the next change takes the line away.
        var flash = res.labelDropped ? labelLeft() : "";
        ed.flash = flash;
        draw();
        // Moved or copied to another game profile of this device: the page
        // goes along to it and the place the button landed on is marked for
        // a moment, without opening the button, as opening it made the page
        // jump (decided on 2026-12-02). show() keeps the waiting changes.
        if (!own && device === dev.id && typeof api.onPlaced === "function" &&
          landedAt && api.onPlaced(profile)) {
          ed.page = res.page;
          ed.selected = -1;
          markLanded(res.page, res.position);
          ed.flash = flash;
          draw();
        }
        return true;
      }, function (err) {
        if (ed.placing === at) {
          ed.placing = null;
          ed.barError = api.plainError("Could not read this profile", err);
          draw();
        }
        return false;
      });
    }

    // dropOn makes n, the tab of a game profile of this device, take a
    // button dragged from the grid: it moves there, or is copied with Ctrl
    // held.
    function dropOn(n, profile) {
      function takes() {
        return dragFrom >= 0 && !!ed.saved && shows(profile) && profile !== ed.profile;
      }
      n.addEventListener("dragover", function (e) {
        if (!takes()) {
          return;
        }
        e.preventDefault();
        e.dataTransfer.dropEffect = e.ctrlKey ? "copy" : "move";
        n.classList.add("drop");
      });
      n.addEventListener("dragleave", function () {
        n.classList.remove("drop");
      });
      n.addEventListener("drop", function (e) {
        n.classList.remove("drop");
        if (!takes()) {
          return;
        }
        e.preventDefault();
        var from = dragFrom;
        dragFrom = -1;
        place(e.ctrlKey ? "copy" : "move", ed.page, from, dev.id, profile);
      });
    }

    // The dialog of Copy to... and Move to...: a device and one of its game
    // profiles, from api.targets(): [{id, name, profiles: [{id, name}]}].
    var dlg = el("dialog", "work bdialog");
    var dlgHead = el("h2", "work-title");
    dlgHead.id = "bp-dlg-head";
    dlg.setAttribute("aria-labelledby", dlgHead.id);
    var dlgDevHead = el("label", "label-caps bhead", "Device");
    dlgDevHead.htmlFor = "bp-dlg-device";
    var dlgDev = el("select", "binput");
    dlgDev.id = "bp-dlg-device";
    var dlgGameHead = el("label", "label-caps bhead", "Game profile");
    dlgGameHead.htmlFor = "bp-dlg-game";
    var dlgGame = el("select", "binput");
    dlgGame.id = "bp-dlg-game";
    var dlgActs = el("div", "row bacts");
    var dlgGo = bigBtn("Copy", "primary");
    var dlgCancel = bigBtn("Cancel");
    add(dlgActs, dlgGo, dlgCancel);
    add(dlg, dlgHead, dlgDevHead, dlgDev, dlgGameHead, dlgGame, dlgActs);
    node.appendChild(dlg);
    var dlgAsk = null; // {mode, page, position, list, back} while the dialog is open

    // dlgList is where the button can go: a move leaves out the game
    // profile it is in, and a device without a game profile left is left
    // out.
    function dlgList(mode) {
      var list = typeof api.targets === "function" ? api.targets() : [];
      return (Array.isArray(list) ? list : []).map(function (d) {
        var profiles = (Array.isArray(d.profiles) ? d.profiles : []).filter(function (p) {
          return mode === "copy" || !(d.id === dev.id && p.id === ed.profile);
        });
        return { id: d.id, name: str(d.name), profiles: profiles };
      }).filter(function (d) {
        return d.profiles.length > 0;
      });
    }

    function options(select, list) {
      select.replaceChildren.apply(select, list.map(function (x, i) {
        var o = el("option", "", str(x.name));
        o.value = String(i);
        return o;
      }));
    }

    function dlgGames() {
      var d = dlgAsk ? dlgAsk.list[Number(dlgDev.value)] : null;
      options(dlgGame, d ? d.profiles : []);
      dlgGo.disabled = !d;
    }

    function openDialog(mode, back) {
      var b = selectedButton();
      if (!b || dlg.open) {
        return;
      }
      dlgAsk = { mode: mode, page: b.page, position: b.position, list: dlgList(mode), back: back };
      setText(dlgHead, mode === "copy" ? "Copy the button to" : "Move the button to");
      dlgGo.textContent = mode === "copy" ? "Copy" : "Move";
      options(dlgDev, dlgAsk.list);
      // The device of this editor first, when it is there.
      dlgAsk.list.forEach(function (d, i) {
        if (d.id === dev.id) {
          dlgDev.value = String(i);
        }
      });
      dlgGames();
      dlg.showModal();
      dlgDev.focus();
    }

    dlgDev.addEventListener("change", dlgGames);
    dlgCancel.addEventListener("click", function () {
      dlg.close();
    });
    dlg.addEventListener("close", function () {
      var ask = dlgAsk;
      dlgAsk = null;
      if (ask && ask.back && !ask.go && ask.back.isConnected) {
        ask.back.focus();
      }
    });
    dlgGo.addEventListener("click", function () {
      var ask = dlgAsk;
      var d = ask ? ask.list[Number(dlgDev.value)] : null;
      var p = d ? d.profiles[Number(dlgGame.value)] : null;
      if (!p) {
        return;
      }
      ask.go = true;
      dlg.close();
      place(ask.mode, ask.page, ask.position, d.id, p.id).then(function (done) {
        // A button that moved away leaves the focus on its place.
        var gone = done && ask.mode === "move" && ed.page === ask.page;
        var to = gone ? places[ask.position].node : ask.back;
        if (to && to.isConnected) {
          to.focus();
        }
      });
    });

    // Loading and saving

    // isDirty: changes wait for Save, here or in another game profile; also
    // while the profile shown is still loading with a move or copy held for
    // it, so the save bar does not go away in between.
    function isDirty() {
      if (ed.others.length > 0 || ed.held) {
        return true;
      }
      return edited();
    }

    function edited() {
      return !!ed.saved && !same(ed.draft, ed.saved.buttons);
    }

    function validAnswer(res) {
      return res && typeof res === "object" && Array.isArray(res.buttons);
    }

    // load fetches the profile. A draft that differs from what was saved
    // when the answer arrives stays (an edit may have come in while the
    // call ran); otherwise the draft becomes the file.
    function load() {
      var gen = ed.gen;
      var profile = ed.profile;
      var isNewest = reading();
      return api.call("deviceProfile", { device: dev.id, profile: profile }).then(function (res) {
        if (gen !== ed.gen || !isNewest() || !validAnswer(res)) {
          return;
        }
        var wasDirty = edited();
        var fresh = !ed.saved || ed.saved.version !== res.version;
        ed.loadError = "";
        var held = ed.held;
        ed.held = null;
        if (held && held.profile === profile && !ed.saved) {
          // This game profile has a move or copy that is not saved yet:
          // show that, not the file. A file that moved on since is said
          // in the bar, as for any outside change.
          ed.saved = res;
          ed.draft = copy(held.buttons);
          ed.changed = !!held.version && held.version !== res.version;
        } else if (wasDirty) {
          ed.saved = res;
        } else {
          if (fresh) {
            pngs = {}; // pictures on disk may have changed with the file
            frames = {};
          }
          ed.saved = res;
          ed.draft = copy(res.buttons);
        }
        draw();
        return true;
      }, function (err) {
        if (gen !== ed.gen || !isNewest()) {
          return;
        }
        ed.loadError = api.plainError("Could not read this profile", err);
        draw();
      });
    }

    // show switches the editor to another game profile. Unsaved changes of
    // the one it leaves and of the others a move or copy changed stay
    // waiting for Save (seen 2026-12-02: a button moved to another game
    // profile showed nothing there, and switching dropped the move); the
    // profile it switches to shows its waiting changes, if it has any.
    function show(profile) {
      if (profile === ed.profile) {
        return;
      }
      var keep = ed.others.filter(function (o) {
        return !(o.device === dev.id && o.profile === ed.profile);
      });
      if (edited()) {
        keep.push({
          device: dev.id, profile: ed.profile, version: ed.saved.version,
          states: ed.saved.states || [], buttons: ed.draft
        });
      }
      var held = null;
      keep = keep.filter(function (o) {
        if (o.device === dev.id && o.profile === profile) {
          held = o;
          return false;
        }
        return true;
      });
      dlg.close();
      ed.placing = null;
      ed.gen += 1;
      ed.profile = profile;
      ed.saved = null;
      ed.draft = [];
      ed.page = dev.pages[0];
      ed.selected = -1;
      ed.loadError = "";
      ed.notes = [];
      ed.barError = "";
      ed.changed = false;
      ed.errors = {};
      ed.others = keep;
      ed.held = null;
      if (held && shows(profile)) {
        ed.held = held;
      } else if (held) {
        ed.others.push(held); // not loaded here: it keeps waiting for Save
      }
      ed.flash = "";
      if (landed) {
        clearTimeout(landed.timer);
        landed = null;
      }
      releaseLook();
      draw();
      if (shows(profile)) {
        load();
      }
    }

    // refresh reads the profile again when nothing is being edited, so a
    // change made outside Commander shows. A draft with changes stays; a
    // save finds out whether the file moved on.
    function refresh() {
      if (!shows(ed.profile) || ed.saving || ed.changed) {
        return;
      }
      if (isDirty()) {
        outside();
        return;
      }
      load();
    }

    // outside looks whether the file was changed outside Commander while
    // the user has unsaved edits here: the edits stay, and the bar says
    // so. Save then replaces that change, Discard loads it.
    function outside() {
      var was = ed.saved ? ed.saved.version : "";
      var p = load();
      if (p && p.then) {
        p.then(function (read) {
          if (read && ed.saved && was && ed.saved.version !== was && edited() && !ed.saving) {
            ed.changed = true;
            draw();
          }
        });
      }
    }

    function discard() {
      ed.placing = null;
      if (ed.picking && ed.picking.moved) {
        ed.picking = null;
      }
      ed.held = null;
      ed.draft = ed.saved ? copy(ed.saved.buttons) : [];
      ed.changed = false;
      ed.errors = {};
      ed.others = [];
      if (ed.selected >= 0 && !current(ed.selected)) {
        ed.selected = -1;
      }
      changed();
    }

    function drop(gone) {
      ed.others = ed.others.filter(function (o) {
        return o.device === dev.id || o.profile !== gone;
      });
      ed.held = null;
      ed.draft = ed.saved ? copy(ed.saved.buttons) : [];
    }

    // showErrors keeps the field errors of a save per button and selects
    // the first button with one.
    function showErrors(list) {
      ed.errors = {};
      list.forEach(function (e) {
        var key = e.page + ":" + e.position;
        (ed.errors[key] = ed.errors[key] || []).push({ field: str(e.field), step: typeof e.step === "number" ? e.step : -1, message: str(e.message) });
      });
      var first = list[0];
      if (dev.pages.indexOf(first.page) >= 0) {
        ed.page = first.page;
        ed.selected = first.position;
      }
      ed.notes = [];
      ed.barError = "Could not save. A button needs a fix.";
      draw();
    }

    // save saves the whole draft. Its Promise says whether it went through.
    // The page's own checks come first; Commander is not asked when one
    // fails.
    function save() {
      if (ed.saving) {
        return ed.saving;
      }
      if (ed.placing) {
        return ed.placing.done.then(function () {
          return ed.barError ? false : save();
        });
      }
      if (!ed.saved && !isDirty()) {
        return Promise.resolve(false);
      }
      var bad = pageChecks(ed.draft);
      if (bad.length > 0) {
        showErrors(bad);
        return Promise.resolve(false);
      }
      var gen = ed.gen;
      var sent = copy(sorted(ed.draft));
      ed.barError = "";
      var mine = ed.saved && { device: dev.id, profile: ed.profile, version: ed.saved.version, buttons: sent };
      // With other game profiles changed by a move or a copy, every one of
      // them is saved in one call, this one only when it changed too.
      var others = ed.others.concat(ed.held || []);
      var mineToo = others.length === 0 || edited();
      var sides = (mineToo ? [mine] : []).concat(others.map(function (o) {
        return { device: o.device, profile: o.profile, version: o.version, buttons: copy(sorted(o.buttons)) };
      }));
      var asked = others.length === 0 ? api.call("saveDeviceProfile", mine) : api.call("saveDeviceProfiles", { sides: sides });
      ed.saving = asked.then(function (res) {
        ed.saving = null;
        if (gen !== ed.gen) {
          return false;
        }
        res = res && typeof res === "object" ? res : {};
        if (res.ok) {
          ed.errors = {};
          ed.changed = false;
          ed.others = [];
          ed.held = null;
          sides.forEach(function (side, i) {
            if (ed.saved && side.device === dev.id && side.profile === ed.profile) {
              ed.saved.version = str(Array.isArray(res.versions) ? res.versions[i] : res.version);
              ed.saved.buttons = side.buttons;
            }
          });
          ed.notes = saveNotes(res, atRest());
          if (dev.notes) {
            ed.savedAs = res;
            ed.notes = dev.notes(res);
          }
          draw();
          // The file as written: tidied values and the pictures count.
          load();
          return true;
        }
        if (res.changed) {
          ed.changed = true;
          draw();
          // The file's new version, for the next Save; Discard loads it.
          load();
          // The same for the other game profiles: Save then replaces what
          // changed there with what the move or copy made of it.
          others.forEach(function (o) {
            api.call("deviceProfile", { device: o.device, profile: o.profile }).then(function (r) {
              if (gen === ed.gen && validAnswer(r)) {
                o.version = str(r.version);
              }
            }, function () {});
          });
          return false;
        }
        if (Array.isArray(res.errors) && res.errors.length > 0) {
          // A button of another game profile is not shown here: its
          // problem goes in the bar.
          if (others.length === 0 || (mineToo && res.side === 0)) {
            showErrors(res.errors);
          } else {
            ed.barError = api.plainError("Could not save", str((res.errors[0] || {}).message) || "Commander did not say why");
            draw();
          }
          return false;
        }
        ed.barError = api.plainError("Could not save", str(res.error) || "Commander did not say why");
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

    draw();

    return {
      node: node,
      show: show,
      refresh: refresh,
      dirty: isDirty,
      save: save,
      discard: discard,
      drop: drop,
      changeSelected: changeSelected,
      dropOn: dropOn,
      // stopRecording ends a key recording, for when the tab is left.
      stopRecording: function () {
        stopRecording(false);
      }
    };
  }

  window.CommanderButtons = { create: create, logic: logic };
})();
