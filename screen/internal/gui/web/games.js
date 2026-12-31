/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The game profile pages: a game's name, the program that switches to it and
// what each device does, or the default profile (the page "desktop"), edited
// as a draft until Save. Built with createElement and textContent only.

(function () {
  var MAX_SHORT = 19; // the longest name the keyboard keeps
  // The texts of the default profile, as approved in docs/design/one-profile.md.
  // "Desktop" in a text stands for the default profile (namedDesktop).
  var DEFAULT_LINE = "This is the default profile. Your devices use it when no game is running, and a new game profile starts as a copy of it.";
  var MAKE_DEFAULT = "Make this the default profile";
  // The texts name each device by the name it has now, through the window's
  // naming functions (api.names), which create takes.
  var names = null;

  // The rows of the devices that have no choice here, under the KB7's: the
  // device's name, a dot, and what the row says, by kind.
  var PAD_DESKTOP = "Uses Desktop's buttons";
  var PAD_DESKTOP_NONE = "Uses Desktop's buttons (none yet)";
  var PAD_OWN = "Uses this profile's buttons";
  var NOT_AFFECTED = "Not affected";
  var ROWS = { "own": PAD_OWN, "desktop": PAD_DESKTOP, "desktop-none": PAD_DESKTOP_NONE, "unaffected": NOT_AFFECTED };
  var LIGHTING = {
    "own": "Uses this profile's lighting",
    "desktop": "Uses Desktop's lighting",
    "desktop-none": "Uses Desktop's lighting (none yet)"
  };

  // rowHelp is what a row means, shown on hover behind the row's "?"; def
  // is the default profile's name.
  function rowHelp(row, def) {
    if (row.isLighting) {
      return row.kind === "own" ? names.atStart(row.id) + " shows this profile's lighting when the profile is active." :
        "This profile has no " + names.bare(row.id) + " lighting, so " + names.inSentence(row.id) + " shows " + def + "'s.";
    }
    if (row.kind === "unaffected") {
      return names.atStart(row.id) + " keeps its current settings when this profile is active.";
    }
    if (row.kind === "own") {
      return names.atStart("displaypad") + " shows this profile's buttons when the profile is active.";
    }
    return "This profile has no " + names.bare("displaypad") + " buttons, so " + names.inSentence("displaypad") + " shows " + def + "'s.";
  }

  // rowText is a row's line; def is the default profile's name.
  function rowText(row, def) {
    return names.bare(row.id) + " \u00b7 " + namedDesktop((row.isLighting ? LIGHTING : ROWS)[row.kind], def);
  }

  // Draft logic: plain functions, no page involved.

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // fileName is the last part of a path, as a program is named.
  function fileName(path) {
    var parts = str(path).split(/[\\/]/);
    return parts[parts.length - 1];
  }

  // draftOf is the part of a gameProfile answer the user edits.
  function draftOf(res) {
    return {
      name: str(res && res.name),
      shortName: str(res && res.shortName),
      program: str(res && res.program),
      kb7: res && typeof res.kb7 === "number" ? res.kb7 : null
    };
  }

  function same(a, b) {
    return a.name === b.name && a.shortName === b.shortName && a.program === b.program && a.kb7 === b.kb7;
  }

  function copy(d) {
    return { name: d.name, shortName: d.shortName, program: d.program, kb7: d.kb7 };
  }

  // tidy is the draft as it is saved: without surrounding spaces.
  function tidy(d) {
    return { name: d.name.trim(), shortName: d.shortName.trim(), program: d.program.trim(), kb7: d.kb7 };
  }

  // programChoices are the programs the select offers: the running ones,
  // and the game's own program among them in its own spelling.
  function programChoices(running, program) {
    var out = [];
    var low = program.toLowerCase();
    var found = false;
    (Array.isArray(running) ? running : []).forEach(function (p) {
      if (typeof p !== "string" || !p) {
        return;
      }
      if (low && p.toLowerCase() === low) {
        if (!found) {
          out.push(program);
          found = true;
        }
        return;
      }
      out.push(p);
    });
    if (program && !found) {
      out.unshift(program);
    }
    return out;
  }

  // The rows of the devices that hold game profiles, each on a place of its
  // own: texts 6 to 12 of docs/design/one-profile.md, as approved. id is
  // the device's id, named by the name it has now (names); def is the
  // default profile's name. No text names a device by itself.
  function ownLine(id) {
    return names.bare(id) + " \u00b7 Uses this profile's settings";
  }

  function ownHelp(id) {
    return "This profile is stored on " + names.inSentence(id) + ". " + names.atStart(id) + " switches to it when the profile is active.";
  }

  function defaultHelp(id, def) {
    return "This profile isn't stored on " + names.inSentence(id) + ", so " + names.inSentence(id) + " stays on " + def + ".";
  }

  function aboutRow(id) {
    return "About " + names.bare(id);
  }

  function defaultLine(id, def) {
    return names.bare(id) + " \u00b7 Uses " + def + "'s settings";
  }

  function inUseLine(n, max) {
    return n + " of " + max + " profiles in use";
  }

  function takeOffText(id) {
    return "Take off " + names.inSentence(id);
  }

  function putOnText(id) {
    return "Put on " + names.inSentence(id);
  }

  function fullLine(id, max) {
    return "All " + max + " profiles on " + names.inSentence(id) + " are in use. Take another game profile off " + names.inSentence(id) + " first.";
  }

  function takeOffQuestion(name, id) {
    return "Take " + name + " off " + names.inSentence(id) + "?";
  }

  function takeOffMore(name, id, def) {
    return "Commander keeps " + name + "'s " + names.bare(id) + " settings. While " + name + " is active, " + names.inSentence(id) + " shows " + def + ".";
  }

  // placesOf are the devices of the gameProfile answer that hold game
  // profiles, as {id, name, max, taken}: taken are the places the other
  // game profiles are on. Today that is the KB7 while the sidebar lists it.
  function placesOf(res) {
    return (res && Array.isArray(res.places) ? res.places : []).filter(function (p) {
      return p && typeof p.id === "string" && p.id && typeof p.name === "string" && p.name && typeof p.max === "number" && p.max > 0;
    }).map(function (p) {
      return {
        id: p.id, name: p.name, max: p.max,
        taken: (Array.isArray(p.taken) ? p.taken : []).filter(function (n) {
          return typeof n === "number";
        })
      };
    });
  }

  // placeOf is the place of the draft d on the device with id, or null when
  // it is not on it. The KB7's is the draft's kb7, the part of the game file
  // that says where the game profile is on it.
  function placeOf(d, id) {
    return id === "kb7" && d && typeof d.kb7 === "number" ? d.kb7 : null;
  }

  function setPlace(d, id, n) {
    if (id === "kb7") {
      d.kb7 = n;
    }
  }

  // freePlace is the place a game profile is put on: the one it has saved
  // (back) while that is free, else the lowest free one; null when every
  // place is in use. The page of the device is where a place is chosen.
  function freePlace(p, back) {
    var taken = {};
    p.taken.forEach(function (n) {
      taken[n] = true;
    });
    if (typeof back === "number" && back >= 0 && back < p.max && !taken[back]) {
      return back;
    }
    for (var n = 0; n < p.max; n++) {
      if (!taken[n]) {
        return n;
      }
    }
    return null;
  }

  // inUse is how many places of p are in use with the game profile on the
  // device (on) or not.
  function inUse(p, on) {
    return p.taken.length + (on ? 1 : 0);
  }

  // padRows are the DisplayPad's rows by the gameProfile answer's
  // "displaypad": its own buttons, the default profile's, or the default
  // profile's while it has none either ("Desktop" in the texts names the
  // default profile, namedDesktop).
  var padRows = { "own": true, "desktop": true, "desktop-none": true };

  // deviceRows are the plain rows under the KB7's, each { id, kind }: the
  // DisplayPad's, for a game profile other than the default profile from the
  // gameProfile answer's "displaypad" and for the default profile its own
  // buttons (it always shows its own, layout.Pad.ShownFile), and the G703's
  // for every game profile, as of every device that only reads (readers).
  // The devices with lighting per game profile come
  // with the answer's "lighting". listed(id) says whether the sidebar lists the
  // device.
  function deviceRows(res, desktop, listed, readers) {
    var out = [];
    var pad = desktop ? "own" : res && res.displaypad;
    if (listed("displaypad") && padRows.hasOwnProperty(pad)) {
      out.push({ id: "displaypad", kind: pad });
    }
    ["g703"].concat(readers).filter(listed).forEach(function (id) {
      out.push({ id: id, kind: "unaffected" });
    });
    (res && Array.isArray(res.lighting) ? res.lighting : []).forEach(function (one) {
      if (listed(one.id) && LIGHTING.hasOwnProperty(one.uses)) {
        out.push({ id: one.id, kind: one.uses, isLighting: true });
      }
    });
    return out;
  }

  // namedDesktop puts the default profile's name into a text that speaks of
  // Desktop: Desktop renamed, or another game profile made the default
  // profile. A default profile called Desktop leaves it as it is.
  function namedDesktop(text, name) {
    return name && name !== "Desktop" ? text.split("Desktop").join(name) : text;
  }

  // defaultQuestion is the question asked before name becomes the default
  // profile: the title of the ask dialog.
  function defaultQuestion(name) {
    return "Make " + name + " the default profile?";
  }

  // defaultQuestionMore is what the question says after it, under the
  // title: def is the default profile that name takes the place of.
  function defaultQuestionMore(def) {
    return "Your devices use it when no game is running. " + def + " becomes a regular game profile.";
  }

  // canBeDefault says whether the gameProfile answer res, of a page other than
  // the default profile's, offers to make it the default profile: a game profile
  // that is saved and on the KB7, as the default profile has a KB7 profile.
  function canBeDefault(res, id) {
    return id !== "" && id !== "desktop" && !!res && typeof res.kb7 === "number";
  }

  function withFileNotes(lines, res) {
    var backups = Array.isArray(res.backups) ? res.backups : [];
    if (backups.length > 0) {
      lines.push("Commander doesn't keep comments in the files it saves. " + (backups.length > 1 ? "Your originals are in " : "Your original is in ") + backups.join(", ") + ".");
    }
    if (res.migrated) {
      lines.push("Each program that was linked to a profile now has its own game profile in the sidebar.");
    }
    return lines;
  }

  // saveNotes are the lines after a save that went through.
  function saveNotes(res) {
    return withFileNotes(["Saved.", "Your changes are in effect now."], res);
  }

  function copyNotes(name, res) {
    return withFileNotes(["This is a copy of " + name + "."], res);
  }

  function movedLine(moved) {
    if (moved.length < 2) {
      return moved.length ? "Its file is now in " + moved[0] + ", in case you want it back." : "";
    }
    return "Its files are now in " + moved[0].slice(0, moved[0].lastIndexOf("/")) + ", in case you want them back.";
  }

  // deleteNotes are the lines after a delete that went through.
  function deleteNotes(name, res) {
    var moved = Array.isArray(res.moved) ? res.moved : [];
    return withFileNotes([name + " was deleted.", movedLine(moved)].filter(Boolean), res);
  }

  // The texts of deleting, as approved in docs/design/one-profile.md
  // (texts 13 to 15).
  var DELETE_FILES = "Also delete its files";
  var DELETE_FILES_HINT = "If you don't, its files stay on this PC, and you can restore the game profile under New.";

  // deleteQuestion is the question asked before name is deleted.
  function deleteQuestion(name) {
    return "Delete " + name + "?";
  }
  var DELETE_MORE = "This removes it from Commander and from every device.";

  var logic = {
    fileName: fileName,
    draftOf: draftOf,
    same: same,
    tidy: tidy,
    programChoices: programChoices,
    ownLine: ownLine,
    defaultLine: defaultLine,
    inUseLine: inUseLine,
    takeOffText: takeOffText,
    putOnText: putOnText,
    fullLine: fullLine,
    takeOffQuestion: takeOffQuestion,
    placesOf: placesOf,
    placeOf: placeOf,
    freePlace: freePlace,
    inUse: inUse,
    deviceRows: deviceRows,
    namedDesktop: namedDesktop,
    defaultQuestion: defaultQuestion,
    defaultQuestionMore: defaultQuestionMore,
    canBeDefault: canBeDefault,
    saveNotes: saveNotes,
    copyNotes: copyNotes,
    deleteNotes: deleteNotes,
    deleteQuestion: deleteQuestion
  };

  // The question before a game profile is deleted: a dialog over the page in
  // the work dialog's look, with the box that deletes its files as well. It
  // is the one question of every Delete of a game profile.
  // The box starts unticked every time, the focus starts
  // on Keep and stays in the dialog, and Escape or Keep closes it without a
  // delete, the focus back on the control that opened it.
  var dialogs = 0;

  function createDeleteDialog(el, onDone) {
    dialogs += 1;
    var key = "gdel-" + dialogs;
    var dlg = el("dialog", "work gdialog");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");
    var question = el("h2", "work-title");
    question.id = key + "-q";
    dlg.setAttribute("aria-labelledby", question.id);
    var more = el("p", "work-note", DELETE_MORE);
    more.id = key + "-b";
    dlg.setAttribute("aria-describedby", more.id);
    var check = el("label", "bcheck");
    var filesBox = el("input");
    filesBox.type = "checkbox";
    filesBox.id = key + "-files";
    check.appendChild(filesBox);
    check.appendChild(el("span", "", DELETE_FILES));
    var hint = el("p", "note", DELETE_FILES_HINT);
    hint.id = key + "-hint";
    filesBox.setAttribute("aria-describedby", hint.id);
    var row = el("div", "row bacts");
    var delBtn = el("button", "btn danger", "Delete");
    delBtn.type = "button";
    var keepBtn = el("button", "btn", "Keep");
    keepBtn.type = "button";
    row.appendChild(delBtn);
    row.appendChild(keepBtn);
    dlg.appendChild(question);
    dlg.appendChild(more);
    dlg.appendChild(check);
    dlg.appendChild(hint);
    dlg.appendChild(row);
    document.body.appendChild(dlg);

    var ask = null; // {back, onDelete, busy, done} while the dialog is open

    function setBusy(on) {
      delBtn.textContent = on ? "Deleting" : "Delete";
      if (on) {
        delBtn.setAttribute("aria-busy", "true");
        delBtn.setAttribute("aria-disabled", "true");
      } else {
        delBtn.removeAttribute("aria-busy");
        delBtn.removeAttribute("aria-disabled");
      }
      filesBox.disabled = on;
    }

    // open asks before name is deleted. onDelete(files) makes the call; its
    // Promise says whether the game profile was deleted. back gets the focus
    // when the dialog closes without a delete.
    function open(name, back, onDelete) {
      if (dlg.open) {
        return;
      }
      ask = { back: back, onDelete: onDelete, busy: false, done: false };
      question.textContent = deleteQuestion(name);
      filesBox.checked = false;
      setBusy(false);
      dlg.showModal();
      keepBtn.focus();
    }

    keepBtn.addEventListener("click", function () {
      if (ask && !ask.busy) {
        dlg.close();
      }
    });
    delBtn.addEventListener("click", function () {
      if (!ask || ask.busy) {
        return;
      }
      var a = ask;
      a.busy = true;
      setBusy(true);
      Promise.resolve(a.onDelete(!!filesBox.checked)).then(function (done) {
        return done;
      }, function () {
        return false;
      }).then(function (done) {
        a.busy = false;
        a.done = !!done;
        setBusy(false);
        if (dlg.open) {
          dlg.close();
        }
      });
    });
    // Escape closes it, as Keep does; not while the delete runs.
    dlg.addEventListener("cancel", function (e) {
      if (ask && ask.busy) {
        e.preventDefault();
      }
    });
    // Tab and Shift+Tab go round the dialog's controls.
    dlg.addEventListener("keydown", function (e) {
      if (e.key !== "Tab") {
        return;
      }
      var stops = [filesBox, delBtn, keepBtn].filter(function (n) {
        return !n.disabled;
      });
      var at = stops.indexOf(document.activeElement);
      var next = e.shiftKey ? (at <= 0 ? stops.length - 1 : at - 1) : (at < 0 || at === stops.length - 1 ? 0 : at + 1);
      e.preventDefault();
      stops[next].focus();
    });
    dlg.addEventListener("close", function () {
      var a = ask;
      ask = null;
      if (a && a.done) {
        onDone();
      } else if (a && a.back && a.back.isConnected) {
        a.back.focus();
      }
    });

    return {
      node: dlg,
      open: open,
      close: function () {
        if (dlg.open && !ask.busy) {
          dlg.close();
        }
      },
      isOpen: function () {
        return dlg.open;
      }
    };
  }

  // The question before a game profile is taken off a device (text 12): a
  // dialog over the page in the look of the delete dialog, with the
  // action's own wording on its first button and Cancel. The focus starts
  // on Cancel and stays in the dialog; Escape, Cancel or a click on the
  // backdrop closes it without a change. The focus then goes back to the
  // control that opened it, which
  // reads "Put on the {device}" once the game profile is taken off. The
  // question before a plugin is switched on is the same dialog, with the
  // sentences after its question under it, in the work dialog's note, and
  // so are the window's other questions before a change.
  function createAskDialog(el) {
    dialogs += 1;
    var key = "gask-" + dialogs;
    var dlg = el("dialog", "work gdialog");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");
    var question = el("h2", "work-title");
    question.id = key + "-q";
    dlg.setAttribute("aria-labelledby", question.id);
    var body = el("p", "work-note");
    body.id = key + "-b";
    body.hidden = true;
    var row = el("div", "row bacts");
    var goBtn = el("button", "btn primary", "");
    goBtn.type = "button";
    var cancelBtn = el("button", "btn", "Cancel");
    cancelBtn.type = "button";
    row.appendChild(goBtn);
    row.appendChild(cancelBtn);
    dlg.appendChild(question);
    dlg.appendChild(body);
    dlg.appendChild(row);
    document.body.appendChild(dlg);

    var ask = null; // {back, onGo} while the dialog is open

    // open asks text; goText is the first button's wording. onGo makes the
    // change; back gets the focus when the dialog closes. more, if given, is
    // what the question says after it, and describes the dialog. danger
    // gives the first button the look of Delete in the delete dialog, for
    // an action that destroys.
    function open(text, goText, back, onGo, more, danger) {
      if (dlg.open) {
        return;
      }
      ask = { back: back, onGo: onGo };
      question.textContent = text;
      goBtn.className = danger ? "btn danger" : "btn primary";
      setMore(more);
      hold(false);
      goBtn.textContent = goText;
      dlg.showModal();
      cancelBtn.focus();
    }

    // setMore puts more under the question, or nothing when it is empty.
    function setMore(more) {
      if (Array.isArray(more)) {
        more = more.filter(Boolean);
        body.textContent = "";
        more.forEach(function (line, i) {
          if (i > 0) {
            body.appendChild(el("br"));
          }
          body.appendChild(document.createTextNode(line));
        });
        more = more.length > 0;
      } else {
        body.textContent = more || "";
      }
      body.hidden = !more;
      if (more) {
        dlg.setAttribute("aria-describedby", body.id);
      } else {
        dlg.removeAttribute("aria-describedby");
      }
    }

    // hold disables the first button while the change cannot be made, as
    // the page's own buttons are, and makes it usable again after.
    function hold(off) {
      if (off) {
        goBtn.setAttribute("aria-disabled", "true");
      } else {
        goBtn.removeAttribute("aria-disabled");
      }
    }

    cancelBtn.addEventListener("click", function () {
      dlg.close();
    });
    // A click on the backdrop, outside the dialog's box, is Cancel. A click
    // on the dialog's own padding lands on it too, so the box is measured;
    // a press that began inside the box (selecting text) is no such click.
    function onBackdrop(e) {
      if (e.target !== dlg) {
        return false;
      }
      var r = dlg.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    }
    var downOnBackdrop = false;
    dlg.addEventListener("pointerdown", function (e) {
      downOnBackdrop = onBackdrop(e);
    });
    dlg.addEventListener("click", function (e) {
      if (downOnBackdrop && onBackdrop(e)) {
        dlg.close();
      }
      downOnBackdrop = false;
    });
    goBtn.addEventListener("click", function () {
      var a = ask;
      if (!a || goBtn.getAttribute("aria-disabled") === "true") {
        return;
      }
      ask = { back: a.back, onGo: null };
      dlg.close();
      a.onGo();
    });
    // Tab and Shift+Tab go round the two buttons.
    dlg.addEventListener("keydown", function (e) {
      if (e.key !== "Tab") {
        return;
      }
      e.preventDefault();
      (document.activeElement === goBtn ? cancelBtn : goBtn).focus();
    });
    dlg.addEventListener("close", function () {
      var a = ask;
      ask = null;
      if (a && a.back && a.back.isConnected) {
        a.back.focus();
      }
    });

    return {
      node: dlg,
      open: open,
      hold: hold,
      setMore: setMore,
      // close closes the dialog without a change, when the question no
      // longer applies.
      close: function () {
        if (dlg.open) {
          dlg.close();
        }
      },
      isOpen: function () {
        return dlg.open;
      }
    };
  }

  // The editor: one for the window's life, shown on the page of the game it
  // holds. api: call, el, plainError, onDirtyChange, and
  // onSaved(oldId, newId) when a save gives the game another id,
  // onCopied(oldId, newId) after a duplicate,
  // onDeleted() after a delete, openProfile(n) for an Edit link,
  // listed(id) whether the sidebar lists the device with that id,
  // whenSaved(go) to run go once unsaved changes are dealt with.

  function create(api) {
    var el = api.el;
    names = api.names;

    var ed = {
      id: null, // "desktop", the game's id, or "" for a new one; null before the first show
      desktop: false,
      saved: null, // the gameProfile answer the draft started from
      draft: null,
      loadError: "",
      saving: null, // the Promise of a save that runs
      deleting: false,
      deleteNote: "",
      fullAt: "", // the id of the device whose row says that all its places are in use
      making: false, // the call that makes this the default profile runs
      naming: false, // the copy just made gets the focus on its name
      landing: false,
      notes: [], // lines after a save or a delete
      barError: "",
      fieldErrors: {}, // a refusal of the last save per field: name, shortName, program
      discards: 0,
      changed: false, // the file changed outside Commander since it was read
      gen: 0, // counts shows, so an overtaken answer is ignored
      wasDirty: false,
      running: [], // the runningPrograms answer
      runningBusy: false,
      runningError: "",
      picking: false, // the file dialog is open
      pickError: ""
    };

    var reading = window.CommanderCommon.newest();
    var ofTheShown = {
      turn: function () { return ed.gen; },
      say: function (text) { ed.barError = text; },
      draw: draw
    };
    var saves = window.CommanderPageSave.create(api, "games", Object.assign({
      dirty: isDirty, save: save, ended: function () { ed.saving = null; }
    }, ofTheShown));
    var defaults = window.CommanderPageSave.create(api, "games", Object.assign({
      dirty: function () { return !ed.desktop; }, save: doDefault,
      ended: function () { ed.making = false; }
    }, ofTheShown));

    // Nodes, made once and kept: a redraw only changes them, so a field
    // being typed in keeps its focus and text.

    var head = el("h1", "", "");
    head.tabIndex = -1;
    window.CommanderTips.whole(head, "");
    var node = el("div", "gedit");

    function add(parent) {
      for (var i = 1; i < arguments.length; i++) {
        parent.appendChild(arguments[i]);
      }
      return parent;
    }

    function btn(text, cls, onClick) {
      var b = el("button", cls, text);
      b.type = "button";
      b.addEventListener("click", function () {
        if (b.getAttribute("aria-disabled") !== "true") {
          onClick();
        }
      });
      return b;
    }

    function busy(b, on, text, busyText) {
      b.textContent = on ? busyText : text;
      if (on) {
        b.setAttribute("aria-busy", "true");
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-busy");
        b.removeAttribute("aria-disabled");
      }
    }

    function setText(n, text) {
      if (n.textContent !== text) {
        n.textContent = text;
      }
      n.hidden = !text;
    }

    function section(title) {
      var sec = el("section", "section");
      sec.appendChild(el("h2", "", title));
      var card = el("div", "card");
      sec.appendChild(card);
      return { node: sec, card: card };
    }

    // The bar of unsaved changes and notes, as in the other editors.
    var bar = el("div", "bbar");
    bar.hidden = true;
    var barText = el("p", "bbar-text");
    barText.setAttribute("aria-live", "polite");
    // Save and Discard are the window's own bar (app.js): one place for
    // every page.
    bar.appendChild(barText);

    var problem = el("p", "note error");
    problem.hidden = true;

    var form = el("div", "gform");

    // Name, and the short name for devices with a small screen
    var nameSec = section("Name");
    var nameField = el("div", "field");
    var nameIn = el("input", "binput gname");
    nameIn.type = "text";
    nameIn.id = "gp-name";
    nameIn.autocomplete = "off";
    nameIn.setAttribute("aria-label", "Name");
    nameIn.addEventListener("input", function () {
      if (ed.draft) {
        ed.draft.name = nameIn.value;
        changed();
      }
    });
    var nameErr = el("p", "note error");
    nameErr.hidden = true;
    add(nameField, nameIn, nameErr);
    var shortField = el("div", "field lfld");
    var shortLabel = el("label", "label-caps", "Short name");
    shortLabel.htmlFor = "gp-short";
    var shortIn = el("input", "binput gname");
    shortIn.type = "text";
    shortIn.id = "gp-short";
    shortIn.autocomplete = "off";
    shortIn.maxLength = MAX_SHORT;
    shortIn.setAttribute("aria-describedby", "gp-short-hint");
    shortIn.addEventListener("input", function () {
      if (ed.draft) {
        ed.draft.shortName = shortIn.value;
        changed();
      }
    });
    var shortHint = el("p", "note", "Shown on devices with a small screen. Leave it empty to use the name. A name that's too wide gets cut off.");
    shortHint.id = "gp-short-hint";
    var shortErr = el("p", "note error");
    shortErr.hidden = true;
    shortErr.id = "gp-short-error";
    add(shortField, shortLabel, shortIn, shortHint, shortErr);
    add(nameSec.card, nameField, shortField);

    // Linked program
    var progSec = section("Linked program");
    var progRow = el("div", "row");
    var progIn = el("select", "binput gprogram");
    progIn.id = "gp-program";
    progIn.setAttribute("aria-label", "Program");
    progIn.addEventListener("change", function () {
      if (ed.draft) {
        ed.draft.program = progIn.value;
        changed();
      }
    });
    var refreshBtn = btn("Refresh", "bsmall", function () {
      loadRunning();
    });
    refreshBtn.setAttribute("aria-label", "Refresh the running programs");
    var browseBtn = btn("Browse", "bsmall", function () {
      browse();
    });
    add(progRow, progIn, refreshBtn, browseBtn);
    var progErr = el("p", "note error");
    progErr.hidden = true;
    add(progSec.card, progRow, el("p", "note", "Commander uses this profile while this program is running."), progErr);
    var progShape = null;

    // What each device does: first a row for each device that holds game
    // profiles (placesOf), whether this one is on it, how many places are
    // in use, and the button that puts it on or takes it off. Made once per
    // device and kept, so the focus stays on its button.
    var devSec = section("What each device does");
    var devRows = el("div", "gdevices");
    devRows.dataset.order = "devices";
    devSec.card.appendChild(devRows);
    var placeNodes = {}; // by device id

    function placeRow(id) {
      if (placeNodes[id]) {
        return placeNodes[id];
      }
      var r = { p: null };
      r.node = el("div", "gplace");
      r.node.dataset.place = id;
      r.row = el("div", "row gdevice");
      r.row.setAttribute("role", "group");
      r.name = window.CommanderTips.whole(el("span", "gdevice-name"), "gp:name:" + id);
      r.what = el("span", "gdevice-what");
      r.help = window.CommanderTips.help({ key: "gp:about:" + id });
      r.count = el("span", "gcount");
      r.act = btn("", "bsmall", function () {
        if (r.p && typeof placeOf(ed.draft, r.p.id) === "number") {
          askTakeOff(r);
        } else if (r.p) {
          putOn(r.p);
        }
      });
      // Edit opens the device's page for this game profile (the KB7's).
      r.edit = btn("Edit", "bsmall", function () {
        var n = r.p ? placeOf(ed.draft, r.p.id) : null;
        if (typeof n === "number" && api.openProfile) {
          api.openProfile(n);
        }
      });
      add(r.row, r.name, add(el("div", "row gdevice-rest"), r.what, r.help.node, r.count, r.act, r.edit));
      // Text 11, after Put on with every place in use.
      r.full = el("p", "note gfull");
      r.full.setAttribute("role", "status");
      r.full.hidden = true;
      add(r.node, r.row, r.full);
      placeNodes[id] = r;
      return r;
    }

    var askDlg = createAskDialog(el);
    // The page's gen while the question before making this the default
    // profile is open, -1 otherwise.
    var defaultAsked = -1;
    askDlg.node.addEventListener("close", function () {
      defaultAsked = -1;
    });

    // followDefaultAsk keeps that question in step with the page, as the box
    // under the page's buttons was: it goes with the button or the page,
    // and its first button waits while a save, a delete or the change runs.
    function followDefaultAsk(ready) {
      if (defaultAsked < 0) {
        return;
      }
      if (defaultAsked !== ed.gen || !ready || defaultBtn.hidden) {
        askDlg.close();
        return;
      }
      askDlg.hold(held());
    }

    // The other devices: plain rows in the same style, the device's
    // name and then what it does.
    var otherRows = [];
    var otherShape = null;

    var endLine = el("p", "gline");

    // Make this the default profile, Duplicate, and Delete (saving is the window's own bar)
    var acts = el("div", "row gacts");
    var defaultBtn = btn(MAKE_DEFAULT, "bsmall", function () {
      askDefault();
    });
    var deleteBtn = btn("Delete", "bsmall danger", function () {
      askDelete();
    });
    var copying = window.CommanderDuplicate.create(api, {
      id: function () {
        return ed.saved ? ed.id : "";
      },
      name: savedName,
      places: function () {
        return placesOf(ed.saved).map(function (p) {
          return { id: p.id, max: p.max, used: inUse(p, typeof placeOf(ed.draft, p.id) === "number") };
        });
      },
      waits: function () {
        return !!(ed.saving || ed.deleting || ed.making);
      },
      staying: function () {
        var stays = staying();
        return function () {
          return stays() && !isDirty() && !ed.saving;
        };
      },
      draw: draw,
      copied: copied
    });
    add(acts, defaultBtn, copying.button, deleteBtn);

    function staying() {
      var gen = ed.gen;
      return function () {
        return gen === ed.gen;
      };
    }

    function held() {
      return !!(ed.saving || ed.deleting || ed.making) || copying.runs();
    }

    // The question before Delete: the dialog over the page.
    var deleteDlg = createDeleteDialog(el, land);
    var deleteNote = el("p", "note error");
    deleteNote.hidden = true;

    add(form, nameSec.node, progSec.node, devSec.node, endLine, acts, copying.note, copying.problem, deleteNote);

    // Load a kept game profile: on the page of New, the game profiles
    // deleted with their files kept, by name. Choosing one puts it back.
    var kept = window.CommanderKept.create(api, {
      section: section,
      setText: setText,
      button: function (name, onClick) {
        return btn(name, "bsmall", onClick);
      },
      isNew: function () {
        return ed.id === "";
      },
      staying: staying,
      untouched: function () {
        return ed.id === "" && !isDirty();
      },
      // The editor holds the game profile put back, so its page opens
      // before the state names it.
      loaded: function (id) {
        show(id);
        if (api.onSaved) {
          api.onSaved("", id);
        }
        land();
      }
    });

    add(node, bar, problem, form, kept.node);

    // Drawing

    function savedName() {
      var s = ed.saved || {};
      return str(s.name) || str(s.program) || "this game profile";
    }

    // deskName is the default profile's name as the sidebar shows it.
    function deskName() {
      return (typeof api.desktopName === "function" && api.desktopName()) || "Desktop";
    }

    function title() {
      var d = ed.draft;
      var name = d ? d.name.trim() || d.program.trim() : "";
      if (name) {
        return name;
      }
      if (ed.desktop) {
        return deskName();
      }
      return ed.id === "" ? "New game profile" : "Game profile";
    }

    function fillSelect(sel, choices) {
      sel.replaceChildren.apply(sel, choices.map(function (c) {
        var o = el("option", "", c.label);
        o.value = c.value;
        o.disabled = !!c.disabled;
        return o;
      }));
    }

    function drawProgram() {
      var choices = programChoices(ed.running, ed.draft.program).map(function (p) {
        return { value: p, label: p };
      });
      if (!ed.draft.program) {
        choices.unshift({ value: "", label: "Choose a program" });
      }
      var shape = JSON.stringify(choices);
      if (shape !== progShape) {
        progShape = shape;
        fillSelect(progIn, choices);
      }
      if (progIn.value !== ed.draft.program) {
        progIn.value = ed.draft.program;
      }
      busy(refreshBtn, ed.runningBusy, "Refresh", "Refreshing");
      busy(browseBtn, ed.picking, "Browse", "Choosing");
      setText(progErr, [ed.runningError, ed.pickError, ed.fieldErrors.program].filter(Boolean).join("\n"));
    }

    // made says whether the KB7 has a profile at place n now: a place put
    // on gets one when the game profile is saved, and until then there is
    // nothing to edit.
    function made(n) {
      return typeof n === "number" && (Array.isArray(ed.saved.profiles) ? ed.saved.profiles : []).some(function (p) {
        return p && p.number === n;
      });
    }

    function drawPlaces() {
      // Without the KB7 in the sidebar Commander answers no places, so it
      // has no row; the place the game profile names stays in the draft and
      // is saved back as it is, and a new game profile names none.
      var list = placesOf(ed.saved);
      // The default profile is on every device, and a new game profile is
      // put on as "Make a profile" says: neither has a choice here.
      var choose = !ed.desktop && ed.id !== "";
      return list.map(function (p) {
        var r = placeRow(p.id);
        r.p = p;
        var n = placeOf(ed.draft, p.id);
        var on = typeof n === "number";
        // The line is the device's name, then the dot and what it says; a
        // name may hold a dot of its own, so it is cut at the name's length.
        var text = on ? ownLine(p.id) : defaultLine(p.id, deskName());
        var name = names.bare(p.id);
        setText(r.name, name);
        r.name.title = name;
        setText(r.what, text.slice(name.length + 1));
        r.help.say(aboutRow(p.id), on ? ownHelp(p.id) : defaultHelp(p.id, deskName()));
        setText(r.count, inUseLine(inUse(p, on), p.max));
        r.row.setAttribute("aria-label", name);
        var act = on ? takeOffText(p.id) : putOnText(p.id);
        if (r.act.textContent !== act) {
          r.act.textContent = act;
        }
        r.act.hidden = !choose;
        if (held()) {
          r.act.setAttribute("aria-disabled", "true");
        } else {
          r.act.removeAttribute("aria-disabled");
        }
        r.edit.hidden = p.id !== "kb7" || !on || ed.id === "" || !made(n);
        setText(r.full, choose && !on && ed.fullAt === p.id ? fullLine(p.id, p.max) : "");
        return r.node;
      });
    }

    // putOn puts the game profile on device p in the draft: on the place it
    // has saved while that is free, else the lowest free one. With every
    // place in use the row says so (text 11) and nothing else changes.
    function putOn(p) {
      if (!ed.draft || held()) {
        return;
      }
      var n = freePlace(p, placeOf(draftOf(ed.saved), p.id));
      if (n === null) {
        ed.fullAt = p.id;
        draw();
        return;
      }
      setPlace(ed.draft, p.id, n);
      changed();
    }

    // askTakeOff asks text 12 before the game profile is taken off the
    // device of row r, and saves at once when the answer is yes: the
    // question is the confirmation, as with Delete, so no Save follows it.
    // Other changes waiting in the draft are saved with it.
    function askTakeOff(r) {
      if (!ed.draft || held()) {
        return;
      }
      var p = r.p;
      askDlg.open(takeOffQuestion(savedName(), p.id), takeOffText(p.id), r.act, function () {
        if (ed.draft) {
          setPlace(ed.draft, p.id, null);
          changed();
          save();
        }
      }, takeOffMore(savedName(), p.id, deskName()));
    }

    function drawDevices() {
      var holders = drawPlaces();
      var listed = typeof api.listed === "function" ? api.listed : function () {
        return false;
      };
      // The default profile's name, for "Desktop" in the texts.
      var def = namedDesktop("Desktop", deskName());
      var order = typeof api.devices === "function" ? api.devices() : [];
      var rows = deviceRows(ed.saved, ed.desktop, listed, order.filter(api.onlyReads)).map(function (row) {
        return { id: row.id, name: names.bare(row.id), text: rowText(row, def), help: rowHelp(row, def) };
      });
      devSec.node.hidden = holders.length === 0 && rows.length === 0;
      var shape = JSON.stringify(rows);
      if (shape !== otherShape) {
        otherShape = shape;
        otherRows = rows.map(function (r) {
          // The line is the device's name, then the dot and what it says.
          var row = el("div", "row gdevice");
          var rest = add(el("div", "row gdevice-rest"), el("span", "gdevice-what", r.text.slice(r.name.length + 1)));
          row.dataset.place = r.id;
          add(row, window.CommanderTips.whole(el("span", "gdevice-name", r.name), "gp:name:" + r.id), rest);
          if (r.help) {
            rest.appendChild(window.CommanderTips.help({ key: "gp:about:" + r.id, name: aboutRow(r.id), text: r.help }).node);
          }
          return row;
        });
      }
      window.CommanderCommon.replaceKeeping(devRows, holders.concat(otherRows).sort(function (a, b) {
        return order.indexOf(a.dataset.place) - order.indexOf(b.dataset.place);
      }));
    }

    function drawBar() {
      var dirty = isDirty();
      var lines = [];
      var cls = "bbar-text";
      if (ed.changed) {
        lines.push("This game profile was changed outside Commander since you opened it. Select Save to keep your version, or Discard to load the outside changes.");
        cls += " warm";
      } else if (!dirty) {
        lines = ed.notes.slice();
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
      var t = title();
      if (head.textContent !== t) {
        head.textContent = head.title = t;
      }
      setText(problem, ed.loadError);
      var ready = !!ed.saved && !!ed.draft;
      form.hidden = !ready;
      if (ready) {
        // The default profile has a name like every game profile, but no program:
        // nothing starts it.
        nameSec.node.hidden = false;
        progSec.node.hidden = ed.desktop;
        if (nameIn.value !== ed.draft.name) {
          nameIn.value = ed.draft.name;
        }
        setText(nameErr, ed.fieldErrors.name || "");
        if (shortIn.value !== ed.draft.shortName) {
          shortIn.value = ed.draft.shortName;
        }
        setText(shortErr, ed.fieldErrors.shortName || "");
        if (ed.fieldErrors.shortName) {
          shortIn.setAttribute("aria-invalid", "true");
          shortIn.setAttribute("aria-describedby", "gp-short-hint gp-short-error");
        } else {
          shortIn.removeAttribute("aria-invalid");
          shortIn.setAttribute("aria-describedby", "gp-short-hint");
        }
        if (!ed.desktop) {
          drawProgram();
        }
        drawDevices();
        // A game profile without a program is switched to by hand only:
        // no program ends.
        var ends = ed.desktop || !!ed.draft.program;
        setText(endLine, !ends ? "" : ed.desktop ? DEFAULT_LINE : namedDesktop("When the linked program closes, Commander switches back to Desktop.", deskName()));
        // Only a game profile on the KB7 can be the default profile; off it,
        // the row above offers to put it on.
        defaultBtn.hidden = !canBeDefault(ed.saved, ed.id) || typeof ed.draft.kb7 !== "number";
        // Busy while the change it asked for runs, as the question's button
        // was.
        if (ed.making) {
          defaultBtn.setAttribute("aria-busy", "true");
          defaultBtn.setAttribute("aria-disabled", "true");
        } else {
          defaultBtn.removeAttribute("aria-busy");
          defaultBtn.removeAttribute("aria-disabled");
        }
        if (copying.runs()) {
          defaultBtn.setAttribute("aria-disabled", "true");
        }
        copying.draw();
        deleteBtn.hidden = ed.desktop || ed.id === "";
        acts.hidden = ed.id === "";
        if (ed.deleting || copying.runs()) {
          deleteBtn.setAttribute("aria-disabled", "true");
        } else {
          deleteBtn.removeAttribute("aria-disabled");
        }
        setText(deleteNote, ed.deleteNote);
      }
      followDefaultAsk(ready);
      kept.draw();
      drawBar();
      var dirty = isDirty();
      if (dirty !== ed.wasDirty) {
        ed.wasDirty = dirty;
        if (api.onDirtyChange) {
          api.onDirtyChange(dirty);
        }
      }
      if (ready && ed.naming) {
        ed.naming = false;
        nameIn.focus();
        nameIn.select();
      }
      if (ready && ed.landing) {
        ed.landing = false;
        if (!document.activeElement || !document.activeElement.getClientRects().length || document.activeElement === document.body) {
          head.focus({ preventScroll: true });
        }
      }
    }

    function land() {
      ed.landing = true;
      draw();
    }

    // changed is called after every change to the draft.
    function changed() {
      ed.notes = [];
      ed.barError = "";
      ed.fieldErrors = {};
      ed.deleteNote = "";
      ed.fullAt = "";
      copying.forget();
      draw();
    }

    // Loading and saving

    function isDirty() {
      return !!ed.saved && !!ed.draft && !same(ed.draft, draftOf(ed.saved));
    }

    // load fetches the game profile. A draft with changes stays (an edit may
    // have come in while the call ran); otherwise the draft becomes the file.
    function load() {
      var gen = ed.gen;
      var isNewest = reading();
      return api.call("gameProfile", { id: ed.id }).then(function (res) {
        if (gen !== ed.gen || !isNewest() || !res || typeof res !== "object") {
          return;
        }
        var wasDirty = isDirty();
        if (!Array.isArray(res.profiles)) {
          res.profiles = [];
        }
        // A new game profile is on the KB7 when a place is free ("Make a
        // profile"): its page shows it as it will be saved.
        if (ed.id === "") {
          placesOf(res).forEach(function (p) {
            setPlace(res, p.id, freePlace(p, null));
            if (ed.draft) {
              setPlace(ed.draft, p.id, placeOf(res, p.id));
            }
          });
        }
        ed.loadError = "";
        ed.saved = res;
        if (!wasDirty || !ed.draft) {
          ed.draft = draftOf(res);
        }
        draw();
        return true;
      }, function (err) {
        if (gen !== ed.gen || !isNewest()) {
          return;
        }
        ed.loadError = api.plainError("Could not read this game profile", err);
        draw();
      });
    }

    // loadRunning asks which programs run now.
    function loadRunning() {
      if (ed.runningBusy) {
        return;
      }
      ed.runningBusy = true;
      ed.runningError = "";
      draw();
      api.call("runningPrograms").then(function (res) {
        ed.runningBusy = false;
        ed.running = res && Array.isArray(res.programs) ? res.programs : [];
        draw();
      }, function (err) {
        ed.runningBusy = false;
        ed.runningError = api.plainError("Could not list the running programs", err);
        draw();
      });
    }

    // browse lets the user pick the game's program in a file dialog.
    function browse() {
      if (ed.picking) {
        return;
      }
      var gen = ed.gen;
      ed.picking = true;
      ed.pickError = "";
      draw();
      api.call("__pickProgram").then(function (res) {
        ed.picking = false;
        var name = fileName(res && res.path);
        if (gen === ed.gen && name && ed.draft && !ed.desktop) {
          ed.draft.program = name;
          changed();
          return;
        }
        draw();
      }, function (err) {
        ed.picking = false;
        ed.pickError = api.plainError("Could not open the file dialog", err);
        draw();
      });
    }

    // show puts the game with this id in the editor: "desktop", a game's
    // id, or "" for a new one.
    function show(id) {
      if (id === ed.id) {
        return;
      }
      askDlg.close();
      deleteDlg.close();
      ed.gen += 1;
      ed.id = id;
      ed.desktop = id === "desktop";
      ed.saved = null;
      ed.draft = null;
      ed.loadError = "";
      ed.notes = [];
      ed.barError = "";
      ed.fieldErrors = {};
      ed.changed = false;
      ed.fullAt = "";
      ed.deleteNote = "";
      ed.naming = ed.landing = false;
      ed.pickError = "";
      kept.forget();
      draw();
      load();
      loadLists();
    }

    function loadLists() {
      if (!ed.desktop) {
        loadRunning();
      }
      if (ed.id === "") {
        kept.read();
      }
    }

    // refresh reads the game profile again, so a change made outside
    // Commander shows.
    function refresh() {
      if (ed.id === null || ed.saving || ed.deleting || ed.changed) {
        return;
      }
      outside();
    }

    // outside looks whether the file was changed outside Commander while
    // the user has unsaved edits here: the edits stay, and the bar says
    // so. Save then replaces that change, Discard loads it.
    function outside() {
      var was = ed.saved ? ed.saved.version : null;
      var p = load();
      if (p && p.then) {
        p.then(function (read) {
          if (read && ed.saved && was !== null && ed.saved.version !== was && isDirty() && !ed.saving) {
            ed.changed = true;
            draw();
          }
        });
      }
    }

    function discard() {
      if (!ed.saved) {
        return;
      }
      ed.draft = draftOf(ed.saved);
      ed.changed = false;
      ed.discards += 1;
      changed();
    }

    // save saves the draft. Its Promise says whether it went through.
    function save() {
      if (ed.saving) {
        return ed.saving;
      }
      if (!ed.saved || !ed.draft || ed.deleting) {
        return Promise.resolve(false);
      }
      var oldId = ed.id;
      var before = copy(ed.draft);
      var sent = tidy(ed.draft);
      if (ed.desktop) {
        sent.program = "";
      }
      ed.barError = "";
      ed.fieldErrors = {};
      ed.deleteNote = "";
      var discards = ed.discards;
      ed.saving = saves.send("saveGameProfile", {
        id: ed.id, version: str(ed.saved.version), name: sent.name, shortName: sent.shortName, program: sent.program, kb7: sent.kb7
      }, function (res, late) {
        if (late && oldId === "" && discards !== ed.discards) {
          return false;
        }
        if (res.ok) {
          var follows = same(ed.draft, before) || late && !isDirty();
          ed.barError = "";
          ed.fieldErrors = {};
          ed.changed = false;
          if (!ed.desktop && str(res.id)) {
            ed.id = res.id;
          }
          ed.saved.id = ed.id;
          ed.saved.version = str(res.version);
          ed.saved.name = sent.name;
          ed.saved.shortName = sent.shortName;
          ed.saved.program = sent.program;
          ed.saved.kb7 = sent.kb7;
          if (follows) {
            ed.draft = copy(sent);
          }
          ed.notes = saveNotes(res);
          draw();
          if (ed.id !== oldId && api.onSaved) {
            api.onSaved(oldId, ed.id);
          }
          // The game as written.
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
        if (ed.id === "") {
          load();
        }
        // A refusal about one field is said at that field.
        if (res.field === "name" || res.field === "shortName" || res.field === "program") {
          ed.fieldErrors[res.field] = str(res.error);
          draw();
          return false;
        }
        return saves.refused(res);
      });
      draw();
      return ed.saving;
    }

    function copied(res) {
      var oldId = ed.id;
      var from = savedName();
      show(res.id);
      ed.notes = copyNotes(from, res);
      ed.naming = true;
      draw();
      if (api.onCopied) {
        api.onCopied(oldId, res.id);
      }
    }

    // askDelete asks in the dialog before the game profile is deleted.
    function askDelete() {
      if (held() || !ed.saved) {
        return;
      }
      ed.deleteNote = "";
      draw();
      deleteDlg.open(savedName(), deleteBtn, doDelete);
    }

    // askDefault asks in the ask dialog before this game profile becomes the
    // default profile; its first button repeats the action.
    function askDefault() {
      if (held()) {
        return;
      }
      ed.barError = "";
      draw();
      var gen = ed.gen;
      askDlg.open(defaultQuestion(savedName()), MAKE_DEFAULT, defaultBtn, function () {
        // Only for the game profile it was asked for.
        if (gen === ed.gen) {
          doDefault();
        }
      }, defaultQuestionMore(deskName()));
      if (askDlg.isOpen()) {
        defaultAsked = gen;
      }
    }

    // doDefault makes this game profile the default profile: after a save of what
    // is unsaved on the page, as a save before leaving it would. The page
    // then follows it to the default profile's page.
    function doDefault() {
      if (held() || !ed.saved) {
        return;
      }
      var gen = ed.gen;
      ed.making = true;
      draw();
      var saved = isDirty() ? save() : Promise.resolve(true);
      saved.then(function (ok) {
        if (gen !== ed.gen || !ok) {
          ed.making = false;
          draw();
          return null;
        }
        var oldId = ed.id;
        return defaults.send("setDefaultProfile", { id: ed.id, version: str(ed.saved.version) }, function (res) {
          if (res.ok) {
            var typed = isDirty();
            ed.barError = "";
            if (typed) {
              ed.id = "desktop";
              ed.desktop = true;
              ed.draft.program = "";
            }
            draw();
            if (api.onSaved) {
              api.onSaved(oldId, "desktop");
            }
            land();
            if (typed) {
              load();
            }
            return true;
          }
          if (res.changed) {
            load();
          }
          return defaults.refused(res);
        });
      });
    }

    // doDelete deletes the game profile; with files set its files go too.
    // Its Promise says whether it was deleted.
    function doDelete(files) {
      if (ed.saving || ed.deleting || !ed.saved) {
        return Promise.resolve(false);
      }
      var gen = ed.gen;
      var name = savedName();
      ed.deleting = true;
      draw();
      return api.call("deleteGameProfile", { id: ed.id, version: str(ed.saved.version), files: !!files }).then(function (res) {
        ed.deleting = false;
        if (gen !== ed.gen) {
          draw();
          return false;
        }
        res = res && typeof res === "object" ? res : {};
        if (res.ok) {
          // Nothing is left to save.
          ed.draft = draftOf(ed.saved);
          draw();
          if (api.onDeleted) {
            api.onDeleted();
          }
          ed.notes = deleteNotes(name, res);
          draw();
          return true;
        }
        if (res.changed) {
          ed.deleteNote = "This game profile was changed outside Commander since you opened it. Check the changes, then select Delete again if you still want to delete it.";
          load();
        } else {
          ed.deleteNote = api.plainError("Could not delete", str(res.error) || "The reason is unknown");
        }
        draw();
        return false;
      }, function (err) {
        ed.deleting = false;
        if (gen === ed.gen) {
          ed.deleteNote = api.plainError("Could not delete", err);
        }
        draw();
        return false;
      });
    }

    draw();

    return {
      head: head,
      node: node,
      show: show,
      // shows is the id of the game in the editor.
      shows: function () {
        return ed.id;
      },
      refresh: refresh, readLists: loadLists,
      name: function () {
        return ed.id === "" ? "New game profile" : savedName();
      },
      dirty: isDirty,
      save: save,
      discard: discard,
      // leave closes the question before making this the default profile
      // once the page no longer shows.
      leave: function () {
        if (defaultAsked >= 0) {
          askDlg.close();
        }
      }
    };
  }

  window.CommanderGames = { create: create, logic: logic, askDialog: createAskDialog };
})();
