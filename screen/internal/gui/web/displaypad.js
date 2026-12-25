/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The DisplayPad's page: per game profile its twelve buttons, in two rows
// of six as on the DisplayPad, edited with the KB7's Buttons tab editor, and
// the Screen tab with the brightness and the picture while the PC is
// locked. On top of both it shows the notice about the Windows service of
// Base Camp, which also talks to the DisplayPad, while the service runs: the
// notice every device shares (service.js). The Advanced tab, also shared
// (advancedTab in app.js), has the card about that service. Built with
// createElement and textContent only.

(function () {
  var DEVICE = "displaypad";
  var SHAPE = { id: DEVICE, columns: 6, rows: 2, ratio: 1, pages: [1], missing: [], can: { value: true } };
  var LEAD = "Mountain DisplayPad \u00b7 12 buttons with a screen each";
  // The texts name the DisplayPad by the name it has now, through the
  // window's naming functions (api.names), which create takes.
  var names = null;
  // The window's sentence for a device that isn't responding (noAnswerText
  // in app.js, api.noAnswer), which create takes.
  var noAnswer = null;

  function the() {
    return names.inSentence(DEVICE);
  }

  // What it says while Base Camp has the DisplayPad, as two sentences, made
  // with the naming functions n: the banner of this page joins them, and the
  // sidebar's popover (app.js) shows them as they are, through
  // window.CommanderHeld, by the device's id.
  function baseCampLines(n) {
    return ["Base Camp is running and controls " + n.inSentence(DEVICE) + ".", "Close Base Camp to use " + n.inSentence(DEVICE) + " here."];
  }
  window.CommanderHeld = window.CommanderHeld || {};
  window.CommanderHeld[DEVICE] = baseCampLines;

  // The DisplayPad's loop marks the pictures failed only when the DisplayPad
  // did not answer, so the reason is always that it isn't responding.
  function picturesFailed() {
    return "Could not send the pictures to " + the() + ". " + noAnswer(DEVICE);
  }

  var BRIGHTNESS = "Brightness";
  var BRIGHTNESS_NOTE = "The brightness of the 12 screens. This applies to all game profiles.";
  var LOCK = "Lock screen picture";
  var LOCK_NOTE = "Shown over all 12 screens while Windows is locked. Without a picture they are black. This applies to all game profiles.";
  var NO_PICTURE = "No picture chosen yet.";
  // noneOwn is the line of a game profile without buttons of its own; desk
  // is the default profile's name.
  function noneOwn(desk) {
    return "This profile has no buttons yet. " + names.atStart(DEVICE) + " shows " + desk + "'s buttons while it's active.";
  }
  var TABS = [
    { id: "buttons", label: "Buttons" },
    { id: "screen", label: "Screen" }
  ];
  // The brightness the slider starts at while none is saved.
  var START_BRIGHTNESS = 100;

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // numOrNull is v when it is a number, else null (a field left out).
  function numOrNull(v) {
    return typeof v === "number" && isFinite(v) ? v : null;
  }

  // percent is v as a whole number from 0 to 100, or -1.
  function percent(v) {
    var n = Number(v);
    return isFinite(n) && Math.floor(n) === n && n >= 0 && n <= 100 ? n : -1;
  }

  // fileWords names a picked file without its folder and extension, as the
  // Buttons tab does.
  function fileWords(path) {
    var name = String(path).split(/[\\/]/).pop();
    return name.replace(/\.png$/i, "");
  }

  // The page. api: call, el, plainError, onDirtyChange, tabBar, advancedTab,
  // whenSaved,
  // buttons (window.CommanderButtons), state() for the state Commander sent
  // last, active() for the id of the game profile that is active and
  // targets() for the devices and game profiles a button can go to.
  function create(api) {
    var el = api.el;
    names = api.names;
    noAnswer = api.noAnswer;

    var pg = {
      tab: "buttons",
      game: "", // the id of the game profile the Buttons tab shows
      draft: null, // {brightness, lockPicture} while the Screen tab has changes
      saving: null,
      picking: false,
      note: "",
      waits: false,
      connected: false,
      error: "",
      wasDirty: false
    };

    function state() {
      var st = typeof api.state === "function" ? api.state() : null;
      return st && typeof st === "object" ? st : {};
    }

    function pad() {
      var p = state().displaypad;
      return p && typeof p === "object" ? p : {};
    }

    // saved is what the configuration folder holds: the brightness, the
    // lock picture and the part of it that shows (lockZoom, lockX and
    // lockY; null: Fit, the center).
    function saved() {
      var p = pad();
      return {
        brightness: percent(p.brightness), lockPicture: str(p.lockPicture),
        lockZoom: numOrNull(p.lockZoom), lockX: numOrNull(p.lockX), lockY: numOrNull(p.lockY)
      };
    }

    // shown is what the Screen tab shows: the draft, or what is saved.
    function shown() {
      if (pg.draft) {
        return pg.draft;
      }
      var s = saved();
      if (s.brightness < 0) {
        s.brightness = START_BRIGHTNESS;
      }
      return s;
    }

    function screenDirty() {
      if (!pg.draft) {
        return false;
      }
      return differs(pg.draft, saved());
    }

    function differs(a, b) {
      return a.brightness !== b.brightness || a.lockPicture !== b.lockPicture ||
        a.lockZoom !== b.lockZoom || a.lockX !== b.lockX || a.lockY !== b.lockY;
    }

    function isDirty() {
      return screenDirty() || (!!buttons && buttons.dirty());
    }

    function dirtyChanged() {
      var dirty = isDirty();
      if (dirty !== pg.wasDirty) {
        pg.wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
    }

    // The Buttons tab: the KB7's editor with the DisplayPad's one page of
    // twelve places, two rows of six.
    var buttons = api.buttons ? api.buttons.create({
      call: api.call, el: el, str: str, plainError: api.plainError, names: api.names,
      onDirtyChange: function () {
        dirtyChanged();
      },
      onPopup: api.onPopup, keepEditing: api.keepEditing,
      // Where Copy to... and Move to... can send a button.
      targets: api.targets,
      // A button moved or copied to another game profile: the page goes
      // there (its editor keeps the waiting changes).
      onPlaced: function (id) {
        pickGame(id);
        return true;
      },
      // The plugins, for buttons that show a plugin value.
      plugins: api.plugins,
      // The game profiles, for the "Switch game profile" step.
      games: api.games,
      device: Object.assign({
        places: 12, gridClass: "pad",
        // A key is 102 x 102; its rim hides 13 pixels on every side
        // (displaypad.Margin). A new button has its title in the middle.
        frame: { side: 102, margin: 13 },
        newTitle: { x: 0.5, y: 0.5 },
        // Its buttons may show a plugin value; the KB7's do not.
        pluginValues: true,
        notes: function (res) {
          // Once connected, the DisplayPad shows it: no line for that.
          res.connected = res.connected || !!pad().connected;
          var lines = res.connected ? [] : [api.savedLater(DEVICE)];
          // The KB7's lines about a backup, without its other lines.
          var more = api.buttons.logic.saveNotes({ change: "none", backups: res.backups, migrated: false }, true).slice(1);
          return lines.concat(more);
        },
        line: function (res, profile) {
          // A game profile without buttons of its own shows the default
          // profile's (the profile "desktop"); the grid stays editable, and
          // a button gives it its own.
          var none = !Array.isArray(res.buttons) || res.buttons.length === 0;
          if (profile === "desktop" || !none) {
            return "";
          }
          // The default profile, under its name.
          return noneOwn(games()[0].name);
        }
      }, SHAPE)
    }) : null;

    // Nodes, made once and kept.

    var node = el("div", "dpage");
    var replaceKeeping = window.CommanderCommon.replaceKeeping;
    var banner = el("div", "banner");
    var bannerText = el("span", "");
    banner.appendChild(bannerText);

    var chips = el("div", "chips");
    chips.setAttribute("role", "group");
    chips.setAttribute("aria-label", "Game profiles");
    var panel = el("div", "tabpanel");
    panel.id = "tabpanel-" + DEVICE;
    panel.setAttribute("role", "tabpanel");
    var above = !!api.buttons && !!api.buttons.chipsAbove;
    chips.classList.toggle("above", above);
    // The Buttons tab's editor; the tab takes the rest of the page's height
    // through it (app.css).
    var buttonsPanel = el("div", "bhost");

    // The Screen tab.
    var screenPanel = el("div", "pedit");
    var brightSec = el("section", "section");
    var brightHead = el("h2", "", BRIGHTNESS);
    brightHead.id = "dp-bright-label";
    var brightCard = el("div", "card");
    var brightRow = el("div", "row");
    var brightIn = el("input", "brange");
    brightIn.type = "range";
    brightIn.min = "0";
    brightIn.max = "100";
    brightIn.step = "1";
    brightIn.id = "dp-bright";
    brightIn.setAttribute("data-key", "displaypad:brightness");
    brightIn.setAttribute("aria-labelledby", "dp-bright-label");
    brightIn.setAttribute("aria-describedby", "dp-bright-hint");
    var brightVal = el("span", "bconfirm-val");
    brightRow.appendChild(brightIn);
    brightRow.appendChild(brightVal);
    var brightHint = el("p", "note", BRIGHTNESS_NOTE);
    brightHint.id = "dp-bright-hint";
    brightCard.appendChild(brightRow);
    brightCard.appendChild(brightHint);
    brightSec.appendChild(brightHead);
    brightSec.appendChild(brightCard);
    brightIn.addEventListener("input", function () {
      var v = percent(brightIn.value);
      if (v < 0) {
        return;
      }
      edit(function (d) {
        d.brightness = v;
      });
    });

    var lockSec = el("section", "section");
    var lockHead = el("h2", "", LOCK);
    lockHead.id = "dp-lock-label";
    lockSec.appendChild(lockHead);
    var lockCard = el("div", "card");
    var lockHint = el("p", "note", LOCK_NOTE);
    lockHint.id = "dp-lock-hint";
    var lockText = el("p", "note");
    var lockRow = el("div", "row");
    var chooseBtn = el("button", "bsmall", "Choose picture");
    chooseBtn.type = "button";
    chooseBtn.setAttribute("data-key", "displaypad:choose");
    chooseBtn.setAttribute("aria-describedby", "dp-lock-hint");
    var removeBtn = el("button", "bsmall", "Remove picture");
    removeBtn.type = "button";
    removeBtn.setAttribute("data-key", "displaypad:remove");
    lockRow.appendChild(chooseBtn);
    lockRow.appendChild(removeBtn);
    var lockErr = el("p", "note error");
    lockErr.hidden = true;

    // What part of the lock picture shows, as in the button editor (its
    // texts and its arithmetic, CommanderButtons.logic): a preview with the
    // panel's shape, the picture dragged on it or moved with the arrow
    // keys, Zoom, Fit, Fill and Reset picture.
    var L = api.buttons ? api.buttons.logic : null;
    var lockPngs = {}; // key of picture and crop -> {src} or {error}
    var lockBusy = false; // a lock picture is being drawn
    var lockFrames = {}; // lock picture -> its frame (L.validFrame)
    var lockShownSrc = "";
    var lockDrag = null; // {x0, y0, from, at, timer} while the picture is dragged
    var LOCK_PAUSE = 150; // ms between pictures drawn while dragging
    var cropBox = el("div", "bcropbox");
    cropBox.hidden = true;
    if (L) {
      var cropPreview = el("div", "bpreview lock");
      cropPreview.tabIndex = 0;
      cropPreview.setAttribute("role", "img");
      cropPreview.setAttribute("aria-labelledby", "dp-lock-label");
      cropPreview.setAttribute("aria-describedby", "dp-crop-note");
      var cropImg = el("img");
      cropImg.alt = "";
      cropImg.draggable = false;
      cropPreview.appendChild(cropImg);
      var cropNote = el("p", "note", L.CROP_TEXTS.drag);
      cropNote.id = "dp-crop-note";
      var zoomHead = el("label", "label-caps bhead", L.CROP_TEXTS.zoom);
      zoomHead.htmlFor = "dp-zoom";
      var zoomIn = el("input", "brange");
      zoomIn.type = "range";
      zoomIn.min = "0";
      zoomIn.max = String(L.ZOOM_STEPS);
      zoomIn.step = "1";
      zoomIn.id = "dp-zoom";
      zoomIn.setAttribute("data-key", "displaypad:zoom");
      L.holdRedraws(zoomIn);
      var cropRow = el("div", "row");
      var fitBtn = el("button", "bsmall", L.CROP_TEXTS.fit);
      fitBtn.type = "button";
      fitBtn.setAttribute("data-key", "displaypad:fit");
      var fillBtn = el("button", "bsmall", L.CROP_TEXTS.fill);
      fillBtn.type = "button";
      fillBtn.setAttribute("data-key", "displaypad:fill");
      var resetCrop = el("button", "bsmall", L.CROP_TEXTS.reset);
      resetCrop.type = "button";
      resetCrop.setAttribute("data-key", "displaypad:reset");
      cropRow.appendChild(fitBtn);
      cropRow.appendChild(fillBtn);
      cropRow.appendChild(resetCrop);
      cropBox.appendChild(cropPreview);
      cropBox.appendChild(cropNote);
      cropBox.appendChild(zoomHead);
      cropBox.appendChild(zoomIn);
      cropBox.appendChild(cropRow);

      zoomIn.addEventListener("input", function () {
        var f = lockFrame();
        if (!f) {
          return;
        }
        var z = L.zoomOfStep(f, Number(zoomIn.value));
        editQuietly(function (d) {
          d.lockZoom = z > 1 ? z : null;
        });
      });
      zoomIn.addEventListener("change", function () {
        draw();
      });
      fitBtn.addEventListener("click", function () {
        edit(function (d) {
          d.lockZoom = null;
        });
      });
      fillBtn.addEventListener("click", function () {
        var f = lockFrame();
        if (!f) {
          return;
        }
        var z = L.fillZoom(f);
        edit(function (d) {
          d.lockZoom = z > 1 ? z : null;
        });
      });
      resetCrop.addEventListener("click", function () {
        edit(noCrop);
      });

      cropPreview.addEventListener("pointerdown", function (e) {
        var s = shown();
        var f = lockFrame();
        if (e.button !== 0 || !f || lockDrag) {
          return;
        }
        e.preventDefault();
        cropPreview.focus();
        if (cropPreview.setPointerCapture) {
          cropPreview.setPointerCapture(e.pointerId);
        }
        lockDrag = { x0: e.clientX, y0: e.clientY, from: L.cropCenter(f, s.lockZoom, s.lockX, s.lockY), at: null, timer: null };
        L.dragSignal(true);
      });
      cropPreview.addEventListener("pointermove", function (e) {
        var f = lockFrame();
        var w = cropPreview.clientWidth;
        if (!lockDrag || !f || !w) {
          return;
        }
        // Pixels of the panel per pixel of the preview.
        var k = f.spaceW / w;
        lockDrag.at = L.cropMove(f, shown().lockZoom, lockDrag.from, (e.clientX - lockDrag.x0) * k, (e.clientY - lockDrag.y0) * k);
        if (!lockDrag.timer) {
          lockDrag.timer = setTimeout(function () {
            if (lockDrag) {
              lockDrag.timer = null;
              placeLock(lockDrag.at);
            }
          }, LOCK_PAUSE);
        }
      });
      var dragEnd = function () {
        if (!lockDrag) {
          return;
        }
        var d = lockDrag;
        lockDrag = null;
        if (d.timer) {
          clearTimeout(d.timer);
        }
        placeLock(d.at);
        L.dragSignal(false);
        draw();
      };
      cropPreview.addEventListener("pointerup", dragEnd);
      cropPreview.addEventListener("pointercancel", dragEnd);
      cropPreview.addEventListener("lostpointercapture", dragEnd);
      cropPreview.addEventListener("keydown", function (e) {
        var s = shown();
        var f = lockFrame();
        var dx = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0;
        var dy = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
        if (!f || (!dx && !dy)) {
          return;
        }
        e.preventDefault();
        var step = e.shiftKey ? 10 : 1;
        placeLock(L.cropMove(f, s.lockZoom, L.cropCenter(f, s.lockZoom, s.lockX, s.lockY), dx * step, dy * step));
      });
    }

    // placeLock makes at the point of the lock picture shown at the center.
    function placeLock(at) {
      if (!at) {
        return;
      }
      editQuietly(function (d) {
        d.lockX = at.x;
        d.lockY = at.y;
      });
    }

    // lockFrame is what Commander said of the lock picture in the panel,
    // or null while it has not drawn it yet.
    function lockFrame() {
      var f = lockFrames[shown().lockPicture];
      return L && L.validFrame(f) ? f : null;
    }

    function lockKey(s) {
      return JSON.stringify([s.lockPicture, s.lockZoom, s.lockX, s.lockY]);
    }

    // drawLock shows the lock picture with the part of it that shows, and
    // has Commander draw it when it has not yet.
    function drawLock() {
      var s = shown();
      cropBox.hidden = !L || !s.lockPicture;
      if (cropBox.hidden) {
        return;
      }
      var key = lockKey(s);
      var drawn = lockPngs[key];
      // One picture is drawn at a time; the one asked for last follows.
      if (!drawn && !lockBusy) {
        lockBusy = true;
        api.call("renderLockPicture", { picture: s.lockPicture, zoom: s.lockZoom, x: s.lockX, y: s.lockY }).then(function (res) {
          lockBusy = false;
          lockPngs[key] = { src: res && typeof res.png === "string" ? res.png : "" };
          if (res && L.validFrame(res.picture)) {
            lockFrames[s.lockPicture] = res.picture;
          }
          drawLock();
        }, function (err) {
          lockBusy = false;
          lockPngs[key] = { error: api.plainError("Could not use this file", err) };
          drawLock();
        });
      }
      // A picture still being drawn leaves the one before.
      if (drawn && drawn.src) {
        lockShownSrc = drawn.src;
      } else if (drawn && drawn.error) {
        lockShownSrc = "";
      }
      if (lockShownSrc && cropImg.getAttribute("src") !== lockShownSrc) {
        cropImg.src = lockShownSrc;
      } else if (!lockShownSrc) {
        cropImg.removeAttribute("src");
      }
      cropImg.hidden = !lockShownSrc;
      var f = lockFrame();
      zoomIn.disabled = !f;
      fillBtn.disabled = !f;
      if (f && document.activeElement !== zoomIn) {
        var v = String(L.stepOfZoom(f, s.lockZoom));
        if (zoomIn.value !== v) {
          zoomIn.value = v;
        }
      }
      fitBtn.disabled = s.lockZoom === null;
      resetCrop.disabled = s.lockZoom === null && s.lockX === null;
    }

    lockCard.appendChild(lockHint);
    lockCard.appendChild(lockText);
    lockCard.appendChild(lockRow);
    lockCard.appendChild(cropBox);
    lockCard.appendChild(lockErr);
    lockSec.appendChild(lockCard);
    var screenLine = el("p", "note");
    screenLine.setAttribute("aria-live", "polite");
    screenLine.hidden = true;
    screenPanel.appendChild(brightSec);
    screenPanel.appendChild(lockSec);
    screenPanel.appendChild(screenLine);

    chooseBtn.addEventListener("click", function () {
      if (pg.picking) {
        return;
      }
      pg.picking = true;
      pg.error = "";
      draw();
      api.call("__pickPicture").then(function (res) {
        var path = res && typeof res.path === "string" ? res.path : "";
        if (!path) {
          return null; // canceled
        }
        return api.call("importPicture", { path: path, kind: "lock" });
      }).then(function (res) {
        pg.picking = false;
        var rel = res ? str(res.path) : "";
        if (rel) {
          edit(function (d) {
            // Another picture starts at Fit.
            if (d.lockPicture !== rel) {
              noCrop(d);
            }
            d.lockPicture = rel;
          });
          return;
        }
        draw();
      }, function (err) {
        pg.picking = false;
        pg.error = api.plainError("Could not use this file", err);
        draw();
      });
    });
    removeBtn.addEventListener("click", function () {
      edit(function (d) {
        d.lockPicture = "";
        noCrop(d);
      });
    });

    // edit changes the Screen tab's draft.
    function edit(fn) {
      editQuietly(fn);
      draw();
    }

    // editQuietly changes the draft and draws only the lock picture's
    // part of the tab: a full draw moves the tab's nodes, which ends a drag
    // on the preview or on the zoom slider.
    function editQuietly(fn) {
      if (!pg.draft) {
        var s = shown();
        pg.draft = {
          brightness: s.brightness, lockPicture: s.lockPicture,
          lockZoom: s.lockZoom, lockX: s.lockX, lockY: s.lockY
        };
      }
      fn(pg.draft);
      pg.note = "";
      pg.error = "";
      pg.failed = "";
      drawLock();
      dirtyChanged();
    }

    // noCrop puts the lock picture back to Fit, centered.
    function noCrop(d) {
      d.lockZoom = null;
      d.lockX = null;
      d.lockY = null;
    }

    // games are Desktop and the game profiles, as the sidebar lists them.
    function games() {
      var st = state();
      var desk = st.desktop || {};
      var out = [{ id: "desktop", name: str(desk.name) || "Desktop" }];
      (Array.isArray(st.games) ? st.games : []).forEach(function (g) {
        out.push({ id: str(g.id), name: str(g.name) || str(g.program) || "Game profile" });
      });
      return out;
    }

    function pickGame(id) {
      pg.game = id;
      if (buttons) {
        buttons.show(id);
      }
      draw();
    }

    function drawChips() {
      var list = games();
      if (!list.some(function (g) {
        return g.id === pg.game;
      })) {
        var want = typeof api.active === "function" ? str(api.active()) : "";
        pg.game = list.some(function (g) {
          return g.id === want;
        }) ? want : "desktop";
      }
      if (buttons) {
        buttons.show(pg.game);
      }
      var kids = list.map(function (g) {
        var c = el("button", "chip");
        c.type = "button";
        c.setAttribute("data-key", "displaypad:game:" + g.id);
        c.setAttribute("aria-pressed", g.id === pg.game ? "true" : "false");
        var n = el("span", "name", g.name);
        n.title = g.name;
        c.appendChild(n);
        if (above && pad().connected && g.id === api.active()) {
          var now = ", on " + the() + " now";
          c.classList.add("live");
          n.title = g.name + now;
          c.appendChild(el("span", "sr-only", now));
        }
        // A button dragged from the grid onto the chip moves there.
        if (buttons) {
          buttons.dropOn(c, g.id);
        }
        c.addEventListener("click", function () {
          if (g.id === pg.game) {
            return;
          }
          api.whenSaved(function () {
            pickGame(g.id);
          });
        });
        return c;
      });
      chips.replaceChildren.apply(chips, kids);
    }

    function drawScreen() {
      var s = shown();
      if (document.activeElement !== brightIn && brightIn.value !== String(s.brightness)) {
        brightIn.value = String(s.brightness);
      }
      var val = s.brightness + " %";
      if (brightVal.textContent !== val) {
        brightVal.textContent = val;
      }
      var text = s.lockPicture ? "Picture: " + fileWords(s.lockPicture) : NO_PICTURE;
      if (lockText.textContent !== text) {
        lockText.textContent = text;
      }
      removeBtn.hidden = !s.lockPicture;
      drawLock();
      chooseBtn.textContent = pg.picking ? "Choosing" : "Choose picture";
      if (pg.picking) {
        chooseBtn.setAttribute("aria-busy", "true");
      } else {
        chooseBtn.removeAttribute("aria-busy");
      }
      lockErr.textContent = pg.error;
      lockErr.hidden = !pg.error;
      if (screenLine.textContent !== pg.note) {
        screenLine.textContent = pg.note;
      }
      screenLine.className = pg.note.indexOf("Could not") === 0 ? "note error" : "note";
      screenLine.hidden = !pg.note;
    }

    // bannerLine is what the top of the page says about the DisplayPad.
    function bannerLine() {
      var p = pad();
      if (p.baseCamp) {
        return baseCampLines(names).join(" ");
      }
      if (api.refusedNotice(DEVICE)) {
        return "";
      }
      if (p.picturesFailed) {
        return picturesFailed();
      }
      return p.connected ? "" : api.notConnected(DEVICE);
    }

    function renewNote() {
      var connected = !!pad().connected;
      if (pg.waits && connected && !pg.connected) {
        pg.note = "";
      } else if (pg.waits && pg.note) {
        pg.note = api.savedLater(DEVICE);
      }
      pg.connected = connected;
    }

    // The notice about the Base Camp service, the one every device shares
    // (service.js). It shows only while Commander has the DisplayPad or Base
    // Camp has it; for a DisplayPad that is not connected only the Advanced
    // tab says something about the service. The service has taken the DisplayPad while Base Camp,
    // which the service counts as, has it.
    var notice = window.CommanderService ? window.CommanderService.create(api, {
      device: DEVICE,
      redraw: function () {
        draw();
      },
      shown: function () {
        var p = pad();
        return !!(p.connected || p.baseCamp);
      },
      taken: function () {
        return !!pad().baseCamp;
      }
    }) : null;
    var advanced = api.advancedTab(DEVICE, notice, null);

    function draw() {
      renewNote();
      var kids = [];
      var line = bannerLine();
      // While the notice or the card says the service runs, and while a
      // switch of it runs or settles, the banner about Base Camp does not
      // show: one message about one thing, not two.
      if (pad().baseCamp && notice && (notice.running() || notice.busy())) {
        line = "";
      }
      if (line) {
        if (bannerText.textContent !== line) {
          bannerText.textContent = line;
        }
        banner.classList.toggle("error", line === picturesFailed());
        kids.push(banner);
      }
      var loadError = str(pad().loadError) || str(state().loadError);
      if (loadError) {
        kids.push(api.folderBanner(loadError));
      }
      if (above) {
        kids.push(chips);
      }
      var tabs = advanced.tabs(TABS);
      if (!tabs.some(function (t) {
        return t.id === pg.tab;
      })) {
        pg.tab = TABS[0].id;
      }
      kids.push(api.tabBar(DEVICE, tabs, pg.tab, function (id) {
        pg.tab = id;
        if (id !== "buttons" && buttons) {
          buttons.stopRecording();
        }
        draw();
      }));
      var focused = document.activeElement;
      var key = focused && focused.getAttribute ? focused.getAttribute("data-key") : null;
      var within = node.contains(focused);
      if (above) {
        drawChips();
      }
      var parts = [];
      panel.setAttribute("aria-labelledby", "tab-" + DEVICE + "-" + pg.tab);
      var box = notice && pg.tab !== advanced.id ? notice.node() : null;
      if (box) {
        parts.push(box);
      }
      var refusal = api.refusedNotice(DEVICE);
      if (refusal) {
        parts.push(refusal);
      }
      if (pg.tab === advanced.id) {
        parts.push(advanced.node());
      } else if (pg.tab === "screen") {
        drawScreen();
        parts.push(screenPanel);
      } else if (buttons) {
        if (buttonsPanel.firstChild !== buttons.node) {
          buttonsPanel.replaceChildren(buttons.node);
        }
        if (!above) {
          drawChips();
          parts.push(chips);
        }
        parts.push(buttonsPanel);
      }
      replaceKeeping(panel, parts);
      kids.push(panel);
      replaceKeeping(node, kids);
      if (key) {
        var again = node.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
        if (again && again !== document.activeElement) {
          again.focus({ preventScroll: true });
        } else if (!again && within) {
          advanced.refocus(node, key);
        }
      }
      dirtyChanged();
    }

    // saveScreen saves the Screen tab. Its Promise says whether it went
    // through.
    function saveScreen() {
      if (!screenDirty()) {
        return Promise.resolve(true);
      }
      if (pg.saving) {
        return pg.saving;
      }
      var sent = {
        brightness: pg.draft.brightness, lockPicture: pg.draft.lockPicture,
        lockZoom: pg.draft.lockZoom, lockX: pg.draft.lockX, lockY: pg.draft.lockY
      };
      pg.note = "";
      pg.waits = false;
      pg.saving = api.call("saveDisplayPad", sent).then(function (res) {
        pg.saving = null;
        res = res && typeof res === "object" ? res : {};
        if (!res.ok) {
          pg.note = api.plainError("Could not save", str(res.error) || "Commander did not say why");
          draw();
          return false;
        }
        if (pg.draft && !differs(pg.draft, sent)) {
          pg.draft = null;
        }
        pg.waits = !res.connected;
        pg.note = res.connected ? "" : api.savedLater(DEVICE);
        draw();
        return true;
      }, function (err) {
        pg.saving = null;
        pg.note = api.plainError("Could not save", err);
        draw();
        return false;
      });
      return pg.saving;
    }

    function save() {
      var first = buttons && (buttons.dirty() || buttons.popup && buttons.popup.changed()) ? buttons.save() : Promise.resolve(true);
      return first.then(function (ok) {
        if (!ok) {
          pg.tab = "buttons";
          draw();
          return false;
        }
        return saveScreen().then(function (done) {
          if (!done) {
            pg.tab = "screen";
            draw();
          }
          return done;
        });
      });
    }

    function discard() {
      pg.draft = null;
      pg.note = "";
      pg.error = "";
      if (buttons) {
        buttons.discard();
      }
      draw();
    }

    // refresh reads the service again, and what the tabs show.
    function refresh() {
      if (notice) {
        notice.load();
      }
      if (buttons) {
        buttons.refresh();
      }
      if (pg.draft && !screenDirty()) {
        pg.draft = null;
      }
      draw();
    }

    draw();
    if (notice) {
      notice.load();
    }

    return {
      node: node,
      popup: buttons ? buttons.popup : null,
      lead: function () {
        return LEAD;
      },
      draw: draw,
      refresh: refresh,
      dirty: isDirty,
      save: save,
      discard: discard,
      putAway: buttons ? buttons.putAway : null,
      stopRecording: function () {
        if (buttons) {
          buttons.stopRecording();
        }
      }
    };
  }

  // The page of the device module "displaypad": app.js makes it the first
  // time the page is shown.
  window.CommanderButtonPlace.shapes[DEVICE] = SHAPE;
  window.CommanderPages = window.CommanderPages || {};
  window.CommanderPages[DEVICE] = { create: create };
})();
