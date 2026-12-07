/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The game profile pages: a game's name, the program that switches to it and
// what each device does, or the default profile (the page "desktop"), edited
// as a draft until Save. Built with createElement and textContent only.

(function () {
  var SLOTS = 5; // the KB7 has five profiles
  var MAX_SHORT = 19; // the longest name the keyboard keeps
  var NONE = "none"; // the "(don't switch)" choice of a device
  // The texts of the default profile, as approved in docs/design/one-profile.md.
  // "Desktop" in a text stands for the default profile (namedDesktop).
  var DEFAULT_LINE = "This is the default profile. It shows when no game runs, and a new game profile starts as a copy of it.";
  var MAKE_DEFAULT = "Make this the default profile";
  // The rows of the devices that have no choice here, under the KB7's.
  var PAD_DESKTOP = "DisplayPad \u00b7 Desktop's buttons";
  var PAD_DESKTOP_NONE = "DisplayPad \u00b7 Desktop's buttons (Desktop has none yet)";
  var PAD_OWN = "DisplayPad \u00b7 own buttons";
  var G703_ROW = "G703 \u00b7 (don't switch)";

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

  // profileChoices are the KB7 profiles a game can switch to, by name and
  // slot, after "(don't switch)" (which the default profile does not have), then the
  // slots that have no profile yet: choosing one makes a new, empty profile
  // there when the game is saved. A KB7 profile belongs to one game profile:
  // the slots in taken (another game profile's) show and cannot be chosen.
  function profileChoices(profiles, desktop, taken) {
    var held = {};
    (Array.isArray(taken) ? taken : []).forEach(function (t) {
      if (t && typeof t.number === "number") {
        held[t.number] = true;
      }
    });
    var out = [];
    if (!desktop) {
      out.push({ value: NONE, label: "(don't switch)" });
    }
    var list = (Array.isArray(profiles) ? profiles : []).filter(function (p) {
      return p && typeof p.number === "number";
    }).sort(function (a, b) {
      return a.number - b.number;
    });
    list.forEach(function (p) {
      out.push({ value: String(p.number), label: (str(p.name) || "Profile " + (p.number + 1)) + " (slot " + (p.number + 1) + ")", disabled: !!held[p.number] });
    });
    for (var n = 0; n < SLOTS; n++) {
      if (!list.some(function (p) { return p.number === n; })) {
        out.push({ value: String(n), label: "New profile (slot " + (n + 1) + ")", disabled: !!held[n] });
      }
    }
    return out;
  }

  // padRows are the DisplayPad's rows by the gameProfile answer's
  // "displaypad": its own buttons, the default profile's, or the default
  // profile's while it has none either ("Desktop" in the texts names the
  // default profile, namedDesktop).
  var padRows = { "own": PAD_OWN, "desktop": PAD_DESKTOP, "desktop-none": PAD_DESKTOP_NONE };

  // deviceRows are the plain rows under the KB7's: the DisplayPad's, for a
  // game profile other than the default profile from the gameProfile answer's
  // "displaypad" and for the default profile its own buttons (it always shows
  // its own, layout.Pad.ShownFile), and the G703's for every game profile.
  // listed(id) says whether the sidebar lists the device.
  function deviceRows(res, desktop, listed) {
    var out = [];
    var pad = desktop ? "own" : res && res.displaypad;
    if (listed("displaypad") && padRows.hasOwnProperty(pad)) {
      out.push(padRows[pad]);
    }
    if (listed("g703")) {
      out.push(G703_ROW);
    }
    return out;
  }

  // namedDesktop puts the default profile's name into a text that speaks of
  // Desktop: Desktop renamed, or another game profile made the default
  // profile. A default profile called Desktop leaves it as it is.
  function namedDesktop(text, name) {
    return name && name !== "Desktop" ? text.split("Desktop").join(name) : text;
  }

  // defaultQuestion is the question asked before name becomes the default
  // profile in place of def.
  function defaultQuestion(name, def) {
    return "Make " + name + " the default profile? It shows when no game runs, and " + def + " becomes an ordinary game profile.";
  }

  // canBeDefault says whether the gameProfile answer res, of a page other than
  // the default profile's, offers to make it the default profile: a game profile
  // that is saved and on the KB7, as the default profile has a KB7 profile.
  function canBeDefault(res, id) {
    return id !== "" && id !== "desktop" && !!res && typeof res.kb7 === "number";
  }

  function choiceValue(kb7) {
    return typeof kb7 === "number" ? String(kb7) : NONE;
  }

  function choiceKB7(value) {
    return value === NONE || value === "" ? null : Number(value);
  }

  function backupLine(res, done) {
    var backups = Array.isArray(res.backups) ? res.backups : [];
    if (backups.length === 0) {
      return "";
    }
    return "Your original file was copied to " + backups.join(", ") + " before " + done + "; Commander does not keep comments.";
  }

  // saveNotes are the lines after a save that went through.
  function saveNotes(res) {
    var lines = ["Saved.", "Commander uses this game profile now."];
    var b = backupLine(res, "saving");
    if (b) {
      lines.push(b);
    }
    if (res.migrated) {
      lines.push("Programs that switch profiles are now game profiles in the sidebar.");
    }
    return lines;
  }

  // deleteNotes are the lines after a delete that went through.
  function deleteNotes(name, res) {
    var lines = [name + " was deleted."];
    var b = backupLine(res, "deleting");
    if (b) {
      lines.push(b);
    }
    if (res.migrated) {
      lines.push("Programs that switch profiles are now game profiles in the sidebar.");
    }
    return lines;
  }

  // The texts of deleting and loading, as approved in
  // docs/design/one-profile.md (texts 13 to 17).
  var DELETE_FILES = "Also delete its files from the disk";
  var DELETE_FILES_HINT = "Without this its files are kept, and New can load it again.";
  var LOAD_KEPT = "Load a kept game profile";
  var NO_KEPT = "No kept game profiles.";

  // deleteQuestion is the question asked before name is deleted.
  function deleteQuestion(name) {
    return "Delete " + name + "? It leaves Commander and every device.";
  }

  // keptList is the keptGameProfiles answer as a list of {id, name}.
  function keptList(res) {
    return (res && Array.isArray(res.profiles) ? res.profiles : []).filter(function (k) {
      return k && typeof k.id === "string" && k.id && typeof k.name === "string" && k.name;
    });
  }

  var logic = {
    fileName: fileName,
    draftOf: draftOf,
    same: same,
    tidy: tidy,
    programChoices: programChoices,
    profileChoices: profileChoices,
    deviceRows: deviceRows,
    namedDesktop: namedDesktop,
    defaultQuestion: defaultQuestion,
    canBeDefault: canBeDefault,
    saveNotes: saveNotes,
    deleteNotes: deleteNotes,
    deleteQuestion: deleteQuestion,
    keptList: keptList
  };

  // The question before a game profile is deleted: a dialog over the page in
  // the work dialog's look, with the box that deletes its files as well. It
  // is the one question of every Delete of a game profile: on its page and
  // on the KB7's page. The box starts unticked every time, the focus starts
  // on Keep and stays in the dialog, and Escape or Keep closes it without a
  // delete, the focus back on the control that opened it.
  var dialogs = 0;

  function createDeleteDialog(el) {
    dialogs += 1;
    var key = "gdel-" + dialogs;
    var dlg = el("dialog", "work gdialog");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");
    var question = el("h2", "work-title");
    question.id = key + "-q";
    dlg.setAttribute("aria-labelledby", question.id);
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
      if (a && !a.done && a.back && a.back.isConnected) {
        a.back.focus();
      }
    });

    return {
      node: dlg,
      open: open,
      isOpen: function () {
        return dlg.open;
      }
    };
  }

  // The editor: one for the window's life, shown on the page of the game it
  // holds. api: call, el, plainError, onDirtyChange, and
  // onSaved(oldId, newId) when a save gives the game another id,
  // onDeleted() after a delete, openProfile(n) for an Edit link,
  // listed(id) whether the sidebar lists the device with that id,
  // whenSaved(go) to run go once unsaved changes are dealt with.

  function create(api) {
    var el = api.el;

    var ed = {
      id: null, // "desktop", the game's id, or "" for a new one; null before the first show
      desktop: false,
      saved: null, // the gameProfile answer the draft started from
      draft: null,
      loadError: "",
      saving: null, // the Promise of a save that runs
      deleting: false,
      deleteNote: "",
      kept: null, // the kept game profiles, [{id, name}], on the page of New; null before the answer
      keptError: "",
      loading: "", // the id of the kept game profile being loaded
      askingDefault: false, // the question before making this the default profile shows
      making: false, // the call that makes this the default profile runs
      notes: [], // lines after a save or a delete
      barError: "",
      fieldErrors: {}, // a refusal of the last save per field: name, shortName, program
      changed: false, // the file changed outside Commander since it was read
      gen: 0, // counts shows, so an overtaken answer is ignored
      wasDirty: false,
      running: [], // the runningPrograms answer
      runningBusy: false,
      runningError: "",
      picking: false, // the file dialog is open
      pickError: ""
    };

    // Nodes, made once and kept: a redraw only changes them, so a field
    // being typed in keeps its focus and text.

    var head = el("h1", "", "");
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
    var shortHint = el("p", "note", "For devices with a small screen. Empty means: they show the name. A screen cuts off a name that is too wide.");
    shortHint.id = "gp-short-hint";
    var shortErr = el("p", "note error");
    shortErr.hidden = true;
    shortErr.id = "gp-short-error";
    add(shortField, shortLabel, shortIn, shortHint, shortErr);
    add(nameSec.card, nameField, shortField);

    // Switch to this when
    var progSec = section("Switch to this when");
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
    add(progSec.card, progRow, progErr);
    var progShape = null;

    // What each device does
    var devSec = section("What each device does");
    var devRow = el("div", "row gdevice");
    var kb7Label = el("label", "gdevice-name", "KB7");
    kb7Label.htmlFor = "gp-kb7";
    var kb7In = el("select", "binput");
    kb7In.id = "gp-kb7";
    kb7In.addEventListener("change", function () {
      if (ed.draft) {
        ed.draft.kb7 = choiceKB7(kb7In.value);
        changed();
      }
    });
    var editBtn = btn("Edit", "bsmall", function () {
      if (ed.draft && typeof ed.draft.kb7 === "number" && api.openProfile) {
        api.openProfile(ed.draft.kb7);
      }
    });
    add(devRow, kb7Label, kb7In, editBtn);
    devSec.card.appendChild(devRow);
    var kb7Shape = null;
    // The other devices: plain rows in the KB7 row's style, the device's
    // name and then what it does.
    var otherRows = el("div", "gdevices");
    devSec.card.appendChild(otherRows);
    var otherShape = null;

    var endLine = el("p", "gline");

    // Make this the default profile, and Delete (saving is the window's own bar)
    var acts = el("div", "row gacts");
    var defaultBtn = btn(MAKE_DEFAULT, "bsmall", function () {
      askDefault();
    });
    var deleteBtn = btn("Delete", "bsmall danger", function () {
      askDelete();
    });
    add(acts, defaultBtn, deleteBtn);

    // The question before making this the default profile: the window's
    // question, whose first button repeats the action.
    var defaultAsk = el("div", "banner ask");
    defaultAsk.setAttribute("role", "group");
    defaultAsk.setAttribute("aria-label", MAKE_DEFAULT);
    defaultAsk.hidden = true;
    var defaultAskText = el("p", "");
    defaultAskText.setAttribute("role", "alert");
    var defaultAskRow = el("div", "row");
    var defaultAskGo = btn(MAKE_DEFAULT, "btn primary", function () {
      doDefault();
    });
    var defaultAskCancel = btn("Cancel", "btn", function () {
      if (!ed.making) {
        ed.askingDefault = false;
        draw();
        defaultBtn.focus();
      }
    });
    add(defaultAskRow, defaultAskGo, defaultAskCancel);
    add(defaultAsk, defaultAskText, defaultAskRow);

    // The question before Delete: the dialog over the page.
    var deleteDlg = createDeleteDialog(el);
    var deleteNote = el("p", "note error");
    deleteNote.hidden = true;

    add(form, nameSec.node, progSec.node, devSec.node, endLine, acts, defaultAsk, deleteNote);

    // Load a kept game profile: on the page of New, the game profiles
    // deleted with their files kept, by name. Choosing one puts it back.
    var keptSec = section(LOAD_KEPT);
    keptSec.node.hidden = true;
    var keptRow = el("div", "row gkept");
    var keptNone = el("p", "note");
    keptNone.hidden = true;
    var keptErr = el("p", "note error");
    keptErr.hidden = true;
    add(keptSec.card, keptRow, keptNone, keptErr);
    var keptShape = null;

    add(node, bar, problem, form, keptSec.node);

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

    function drawDevices() {
      var choices = profileChoices(ed.saved.profiles, ed.desktop, ed.saved.taken);
      var shape = JSON.stringify(choices);
      if (shape !== kb7Shape) {
        kb7Shape = shape;
        fillSelect(kb7In, choices);
      }
      var v = choiceValue(ed.draft.kb7);
      if (kb7In.value !== v) {
        kb7In.value = v;
      }
      var n = ed.draft.kb7;
      // A slot without a profile gets one when the game is saved; until
      // then there is nothing to edit.
      var made = (Array.isArray(ed.saved.profiles) ? ed.saved.profiles : []).some(function (p) {
        return p && p.number === n;
      });
      editBtn.hidden = typeof n !== "number" || !made;
      if (typeof n === "number") {
        var label = "Profile " + (n + 1);
        choices.forEach(function (c) {
          if (c.value === String(n)) {
            label = c.label;
          }
        });
        editBtn.setAttribute("aria-label", "Edit " + label);
      }
      var listed = typeof api.listed === "function" ? api.listed : function () {
        return false;
      };
      // Without the KB7 in the sidebar its row is not shown; the profile
      // the game profile names stays in the draft and is saved back as it
      // is, and a new game profile names none.
      devRow.hidden = !listed("kb7");
      var rows = deviceRows(ed.saved, ed.desktop, listed).map(function (row) {
        return namedDesktop(row, deskName());
      });
      devSec.node.hidden = devRow.hidden && rows.length === 0;
      var shape = JSON.stringify(rows);
      if (shape !== otherShape) {
        otherShape = shape;
        otherRows.replaceChildren.apply(otherRows, rows.map(function (text) {
          var at = text.indexOf(" \u00b7 ");
          var row = el("div", "row gdevice");
          row.appendChild(el("span", "gdevice-name", text.slice(0, at)));
          row.appendChild(el("span", "", text.slice(at + 1)));
          return row;
        }));
      }
    }

    function drawBar() {
      var dirty = isDirty();
      var lines = [];
      var cls = "bbar-text";
      if (ed.changed) {
        lines.push("This game profile was changed outside Commander since you opened it. Save to replace that change, or Discard to load it.");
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

    // drawKept draws Load a kept game profile, on the page of New only.
    function drawKept() {
      keptSec.node.hidden = ed.id !== "" || (ed.kept === null && !ed.keptError);
      if (keptSec.node.hidden) {
        return;
      }
      var list = ed.kept || [];
      var shape = JSON.stringify(list);
      if (shape !== keptShape) {
        keptShape = shape;
        keptRow.replaceChildren.apply(keptRow, list.map(function (k) {
          var b = btn(k.name, "bsmall", function () {
            loadKept(k.id);
          });
          b.setAttribute("data-kept", k.id);
          return b;
        }));
      }
      Array.prototype.forEach.call(keptRow.children, function (b) {
        if (ed.loading) {
          b.setAttribute("aria-disabled", "true");
        } else {
          b.removeAttribute("aria-disabled");
        }
        if (ed.loading && b.getAttribute("data-kept") === ed.loading) {
          b.setAttribute("aria-busy", "true");
        } else {
          b.removeAttribute("aria-busy");
        }
      });
      keptRow.hidden = list.length === 0;
      setText(keptNone, ed.kept !== null && list.length === 0 ? NO_KEPT : "");
      setText(keptErr, ed.keptError);
    }

    function draw() {
      var t = title();
      if (head.textContent !== t) {
        head.textContent = t;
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
        setText(endLine, !ends ? "" : ed.desktop ? DEFAULT_LINE : namedDesktop("When the program ends: back to Desktop.", deskName()));
        defaultBtn.hidden = !canBeDefault(ed.saved, ed.id);
        if (ed.making) {
          defaultBtn.setAttribute("aria-disabled", "true");
          defaultAskGo.setAttribute("aria-busy", "true");
          defaultAskGo.setAttribute("aria-disabled", "true");
        } else {
          defaultBtn.removeAttribute("aria-disabled");
          defaultAskGo.removeAttribute("aria-busy");
          defaultAskGo.removeAttribute("aria-disabled");
        }
        defaultAsk.hidden = !ed.askingDefault || defaultBtn.hidden;
        setText(defaultAskText, defaultQuestion(savedName(), deskName()));
        deleteBtn.hidden = ed.desktop || ed.id === "";
        acts.hidden = defaultBtn.hidden && deleteBtn.hidden;
        if (ed.deleting) {
          deleteBtn.setAttribute("aria-disabled", "true");
        } else {
          deleteBtn.removeAttribute("aria-disabled");
        }
        setText(deleteNote, ed.deleteNote);
      }
      drawKept();
      drawBar();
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
      ed.fieldErrors = {};
      ed.deleteNote = "";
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
      return api.call("gameProfile", { id: ed.id }).then(function (res) {
        if (gen !== ed.gen || !res || typeof res !== "object") {
          return;
        }
        var wasDirty = isDirty();
        if (!Array.isArray(res.profiles)) {
          res.profiles = [];
        }
        ed.loadError = "";
        ed.saved = res;
        if (!wasDirty || !ed.draft) {
          ed.draft = draftOf(res);
        }
        draw();
      }, function (err) {
        if (gen !== ed.gen) {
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
      ed.askingDefault = false;
      ed.deleteNote = "";
      ed.pickError = "";
      ed.kept = null;
      ed.keptError = "";
      draw();
      load();
      if (!ed.desktop) {
        loadRunning();
      }
      if (id === "") {
        loadKeptList();
      }
    }

    // loadKeptList asks for the kept game profiles, for the page of New.
    function loadKeptList() {
      var gen = ed.gen;
      api.call("keptGameProfiles").then(function (res) {
        if (gen !== ed.gen) {
          return;
        }
        ed.kept = keptList(res);
        ed.keptError = "";
        draw();
      }, function (err) {
        if (gen !== ed.gen) {
          return;
        }
        ed.kept = null;
        ed.keptError = api.plainError("Could not load the game profiles", err);
        draw();
      });
    }

    // loadKept puts the kept game profile id back, once unsaved changes are
    // dealt with, and opens its page.
    function loadKept(id) {
      if (ed.loading) {
        return;
      }
      var go = function () {
        if (ed.loading) {
          return;
        }
        var gen = ed.gen;
        ed.loading = id;
        ed.keptError = "";
        draw();
        api.call("loadGameProfile", { id: id }).then(function (res) {
          ed.loading = "";
          if (gen !== ed.gen) {
            return;
          }
          res = res && typeof res === "object" ? res : {};
          if (res.ok && str(res.id)) {
            // The editor holds the game profile put back, so its page
            // opens before the state names it.
            show(res.id);
            if (api.onSaved) {
              api.onSaved("", res.id);
            }
            return;
          }
          ed.keptError = api.plainError("Could not save", str(res.error) || "Commander did not say why");
          draw();
          loadKeptList();
        }, function (err) {
          ed.loading = "";
          if (gen === ed.gen) {
            ed.keptError = api.plainError("Could not save", err);
            draw();
          }
        });
      };
      if (api.whenSaved) {
        api.whenSaved(go);
      } else {
        go();
      }
    }

    // refresh reads the game profile again when nothing is being edited,
    // so a change made outside Commander shows.
    function refresh() {
      if (ed.id === null || ed.saving || ed.deleting || ed.changed) {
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
        p.then(function () {
          if (ed.saved && was && ed.saved.version !== was && isDirty() && !ed.saving) {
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
      ed.askingDefault = false;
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
      var gen = ed.gen;
      var oldId = ed.id;
      var before = copy(ed.draft);
      var sent = tidy(ed.draft);
      if (ed.desktop) {
        sent.program = "";
      }
      ed.barError = "";
      ed.fieldErrors = {};
      ed.deleteNote = "";
      ed.saving = api.call("saveGameProfile", {
        id: ed.id, version: str(ed.saved.version), name: sent.name, shortName: sent.shortName, program: sent.program, kb7: sent.kb7
      }).then(function (res) {
        ed.saving = null;
        if (gen !== ed.gen) {
          return false;
        }
        res = res && typeof res === "object" ? res : {};
        if (res.ok) {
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
          if (same(ed.draft, before)) {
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
        // A refusal about one field is said at that field.
        if (res.field === "name" || res.field === "shortName" || res.field === "program") {
          ed.fieldErrors[res.field] = str(res.error);
          draw();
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

    // askDelete asks in the dialog before the game profile is deleted.
    function askDelete() {
      if (ed.saving || ed.deleting || ed.making || !ed.saved) {
        return;
      }
      ed.askingDefault = false;
      ed.deleteNote = "";
      draw();
      deleteDlg.open(savedName(), deleteBtn, doDelete);
    }

    function askDefault() {
      if (ed.saving || ed.deleting || ed.making) {
        return;
      }
      ed.askingDefault = true;
      ed.barError = "";
      draw();
      defaultAskCancel.focus();
    }

    // doDefault makes this game profile the default profile: after a save of what
    // is unsaved on the page, as a save before leaving it would. The page
    // then follows it to the default profile's page.
    function doDefault() {
      if (ed.saving || ed.deleting || ed.making || !ed.saved) {
        return;
      }
      var gen = ed.gen;
      ed.making = true;
      draw();
      var saved = isDirty() ? save() : Promise.resolve(true);
      saved.then(function (ok) {
        if (gen !== ed.gen) {
          ed.making = false;
          return null;
        }
        if (!ok) {
          ed.making = false;
          ed.askingDefault = false;
          draw();
          return null;
        }
        var oldId = ed.id;
        return api.call("setDefaultProfile", { id: ed.id, version: str(ed.saved.version) }).then(function (res) {
          ed.making = false;
          if (gen !== ed.gen) {
            return;
          }
          res = res && typeof res === "object" ? res : {};
          ed.askingDefault = false;
          if (res.ok) {
            draw();
            if (api.onSaved) {
              api.onSaved(oldId, "desktop");
            }
            return;
          }
          ed.barError = api.plainError("Could not save", str(res.error) || "Commander did not say why");
          if (res.changed) {
            load();
          }
          draw();
        });
      }).then(null, function (err) {
        ed.making = false;
        if (gen === ed.gen) {
          ed.askingDefault = false;
          ed.barError = api.plainError("Could not save", err);
          draw();
        }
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
          ed.deleteNote = "This game profile was changed outside Commander since you opened it. Check it and delete again if you still want to.";
          load();
        } else {
          ed.deleteNote = api.plainError("Could not delete", str(res.error) || "Commander did not say why");
        }
        draw();
        return false;
      }, function (err) {
        ed.deleting = false;
        if (gen === ed.gen) {
          ed.deleteNote = api.plainError("Could not delete", err);
          draw();
        }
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
      refresh: refresh,
      dirty: isDirty,
      save: save,
      discard: discard
    };
  }

  window.CommanderGames = { create: create, logic: logic, deleteDialog: createDeleteDialog };
})();
