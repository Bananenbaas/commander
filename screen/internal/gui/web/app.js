/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// Commander's window. Every value from Commander is treated as text: the
// page is built with createElement and textContent only.

(function () {
  var view = window.chrome && window.chrome.webview;
  var nav = document.getElementById("nav");
  var main = document.getElementById("main");
  var statusText = document.getElementById("status");

  var app = {
    stateError: "",
    page: "kb7", // "kb7", a device module's id, "desktop", "game:<id>", "new", "settings", "updates"; homePage() while it cannot show
    tab: "buttons",
    kb7Profile: -1, // the KB7 profile the Buttons tab shows
    kb7Want: -1, // a profile just made, shown before the state lists it
    kb7Free: -1,
    kb7Added: "",
    copyFailed: null,
    leaving: null, // what to do once the unsaved-changes question is answered
    afterSave: null,
    savedAtRest: false, // the last save was made while Commander is not using the KB7
    unsent: false,
    savedOff: -1, // the state's savedCount whose line is put away; -1 before the first state
    started: false // the first state and settings answers are in
  };

  // Calls

  var calls = window.CommanderCalls.create(function (obj) {
    view.postMessage(JSON.stringify(obj));
  }, function () {
    workDialog.onAsk();
  });
  var call = calls.call;
  var tellWindow = calls.tell;

  function onMessage(e) {
    var m = e.data;
    if (typeof m === "string") {
      try {
        m = JSON.parse(m);
      } catch (err) {
        return;
      }
    }
    // The binding echoes every posted message back: those carry "call".
    if (!m || typeof m !== "object" || Object.prototype.hasOwnProperty.call(m, "call")) {
      return;
    }
    if (m.event === "__close") {
      closing.ask();
      return;
    }
    if (typeof m.event === "string") {
      // Every event is a sign that Commander is there.
      if (m.event === "work" && m.data && typeof m.data === "object") {
        workDialog.takeWork(m);
      }
      heard();
      if (m.event === "state" && m.data && typeof m.data === "object") {
        readingState();
        takeState(m.data, false);
      }
      // A check found an update, also one in the background: the foot and
      // the Updates row show it without a visit to Updates.
      if (m.event === "update" && m.data && typeof m.data === "object") {
        setUpdate(m.data);
        if (app.started) {
          render();
        }
      }
      return;
    }
    if (typeof m.id !== "number") {
      return;
    }
    var p = calls.take(m.id);
    if (!p) {
      if (!lostConnection(m.error)) {
        heard();
      }
      return;
    }
    if (typeof m.error === "string") {
      // The error goes to whoever made the call and shows there. When it
      // says that the connection to Commander is gone, no state will end
      // the dialog over the page either.
      if (lostConnection(m.error)) {
        workDialog.lost();
      } else {
        answered(p.name);
      }
      p.reject(new Error(m.error));
    } else {
      answered(p.name);
      p.resolve(m.result);
    }
  }

  var readingState = window.CommanderCommon.newest();

  function takeState(state, readAll) {
    var before = stateNow() ? withoutProgress(stateNow()) : "";
    var mouseWas = !!(device("g703") && device("g703").connected);
    var refusedWas = refusedLines("g703").join(" ");
    told.takeState(rowOrder.hold(state));
    places.arrived();
    receivePlugins(state.plugins);
    app.stateError = "";
    noticeState();
    owedState();
    saveEnded();
    savedState();
    if (!app.started) {
      return;
    }
    if (!readAll && before === withoutProgress(stateNow())) {
      renderTop();
      drawNavStatus();
      syncWork();
      return;
    }
    render();
    refreshEditors();
    // The mouse page reads the mouse again when Commander has just
    // found or lost it, or says something else about its firmware.
    var mouseIs = !!(device("g703") && device("g703").connected);
    var refusedNow = refusedLines("g703").join(" ") !== refusedWas;
    if (mousePg && mousePg.node.isConnected && refusedNow) {
      mousePg.draw();
    }
    if (mousePg && app.page === "g703" && (readAll || refusedNow || mouseWas !== mouseIs)) {
      mousePg.refresh();
    }
    if (readAll && game && game.node.isConnected) {
      game.readLists();
    }
    refreshDefaults();
    syncWork();
  }

  function readState() {
    var isNewest = readingState();
    return call("state").then(function (result) {
      var state = isNewest() ? result : stateNow();
      if (state && typeof state === "object") {
        takeState(state, true);
      }
    }, function (err) {
      if (!stateNow()) {
        app.stateError = err.message;
        render();
      }
    });
  }

  var el = window.CommanderCommon.el;
  var str = window.CommanderCommon.str;
  var told = window.CommanderState.create({
    str: str,
    deviceName: function (id) { return deviceName(id); }
  });
  var stateNow = told.state;
  var profiles = told.profiles;
  var games = told.games;
  var keyboard = told.keyboard;
  var device = told.device;
  var listed = told.listed;
  var refusedLines = told.refusedLines;
  var unanswered = told.unanswered;
  var moduleOf = told.moduleOf;
  var shownDevices = told.shownDevices;
  var activeGameId = told.activeGameId;
  var atRest = told.atRest;
  var mark = told.mark;
  var moved = told.moved;
  var deviceProfiles = told.deviceProfiles;
  var buttonTargets = told.buttonTargets;
  var follower = told.follower;
  var gameProfileNames = told.gameProfileNames;
  var plugins = told.plugins;
  var progress = told.progress;
  var withoutProgress = told.withoutProgress;
  var reloading = told.reloading;
  var working = told.working;
  var wording = window.CommanderWording.create({
    str: str, device: device, moduleOf: moduleOf,
    state: stateNow
  });
  var NAMES = wording.NAMES;
  var capital = wording.capital;
  var capitalFirst = wording.capitalFirst;
  var sentences = wording.sentences;
  var oneSentence = wording.oneSentence;
  var plainError = wording.plainError;
  var plainText = wording.plainText;
  var deviceName = wording.deviceName;
  var deviceInSentence = wording.deviceInSentence;
  var deviceAtStart = wording.deviceAtStart;
  var devicePossessive = wording.devicePossessive;

  var settingsState = window.CommanderSettingsState.create({
    call: call, render: render,
    changed: function (result) {
      applyTheme();
      sideWidth.take(result);
    }
  });
  var settingsNow = settingsState.settings;
  var setSettings = settingsState.takeSettings;
  var loadSettings = settingsState.loadSettings;
  var updateState = window.CommanderUpdateState.create({ str: str, call: call, render: render });
  var updateNow = updateState.update;
  var updateOffered = updateState.updateOffered;
  var setUpdate = updateState.takeUpdate;
  var loadUpdate = updateState.loadUpdate;

  var frame = window.CommanderFrame.create({
    el: el, main: main, nav: nav, view: view, tell: tellWindow,
    settings: settingsNow
  });
  var applyTheme = frame.applyTheme;
  var watchHeight = frame.watchHeight;

  function mouseListed() {
    return listed("g703");
  }

  var sidebarDevices = window.CommanderSidebarDevices.create({
    settings: settingsNow,
    page: function () { return app.page; },
    devices: shownDevices,
    isAway: function (id) {
      var mark = markOf(id)(id);
      return mark.isStarting ? null : mark.away === true;
    }
  });

  // homePage is the page the window opens on, and falls back to when the
  // page it was on cannot show: the KB7's while the sidebar shows its row, else
  // that of the first row there, else Settings, where the devices are
  // switched on.
  function homePage() {
    var rows = sidebarDevices.shown();
    return rows.indexOf("kb7") >= 0 ? "kb7" : rows[0] || "settings";
  }

  var visit = 0;

  // goHome opens that page. Settings is it while no device shows: it opens on
  // the tab where the devices are switched on.
  function goHome() {
    visit += 1;
    app.page = "";
    app.page = homePage();
    if (app.page === "settings") {
      settingsPage.open("devices");
    }
  }

  // How long the buttons of a request that Commander took stay busy when
  // no state shows what became of it: Commander drops a request that no
  // longer applies without a word.
  var SETTLE_MS = 15000;

  // leads are the words in front of an error, per control.
  var leads = {
    startWithWindows: "Could not save",
    checkUpdates: "Could not save",
    checkDeviceUpdates: "Could not save",
    autoPlugins: "Could not save",
    showDisconnected: "Could not save",
    hideDeviceUpdate: "Could not hide this update",
    theme: "Could not save",
    batteryTray: "Could not save",
    follow: "Could not save",
    logDetail: "Could not save",
    logLimit: "Could not save",
    logNoLimit: "Could not save",
    openFolder: "Could not open the folder",
    openLog: "Could not open the log",
    openHelp: "Could not open the help page",
    openProject: "Could not open Commander's page on GitHub",
    plugins: "Could not check for new plugins",
    checkUpdate: "Could not check for updates",
    installUpdate: "Could not install the update"
  };

  function errorText(key, lead, err) {
    var message = key === "checkUpdate" && lostConnection(err.message) ? NOT_CHECKED : plainError(lead, err);
    return key === "checkDeviceUpdate" ? window.CommanderDeviceUpdates.failed : message;
  }

  var requests = window.CommanderRequests.create({ el: el, call: call, save: calls.save, render: render, leads: leads, errorText: errorText });
  var run = requests.run;
  var button = requests.button;
  var noteLine = requests.noteLine;
  var setNote = requests.setNote;
  var syncNotes = requests.syncNotes;

  var workDialog = window.CommanderWork.create({
    el: el, str: str, progress: progress, keyboard: keyboard, device: device, moduleOf: moduleOf,
    working: working, reloading: reloading, refusedLines: refusedLines, unanswered: unanswered,
    deviceInSentence: deviceInSentence, deviceAtStart: deviceAtStart, devicePossessive: devicePossessive,
    capital: capital, plainText: plainText, oneSentence: oneSentence, call: call, calls: calls,
    settingsState: settingsState, loadSettings: loadSettings, updateState: updateState,
    loadUpdate: loadUpdate, SETTLE_MS: SETTLE_MS, nav: nav, main: main,
    failedLines: failedLines, readState: readState,
    renderTop: function () { renderTop(); },
    popup: function () { return closing.popup(); },
    tab: function () { return app.tab; },
    noticeChoice: function (name, lead) { noticeChoice(name, lead); }
  });
  var lostConnection = workDialog.lostConnection;
  var heard = workDialog.heard;
  var answered = workDialog.answered;
  var saveEnded = workDialog.saveEnded;
  var syncWork = workDialog.syncWork;
  var focusable = workDialog.focusable;
  var focusBack = workDialog.focusBack;
  var setMouseWork = workDialog.setMouseWork;
  var wakeCheck = workDialog.wakeCheck;
  var noticeFail = workDialog.noticeFail;
  var failEnd = workDialog.failEnd;
  var drawWorkSilent = workDialog.drawWorkSilent;
  var workSilent = workDialog.workSilent;
  var saveFailLead = workDialog.saveFailLead;
  var noAnswerText = workDialog.noAnswerText;
  var owedLine = workDialog.owedLine;
  var savedLaterText = workDialog.savedLaterText;
  var TRY_AGAIN = workDialog.TRY_AGAIN;
  var replugHelp = workDialog.replugHelp;

  var copyFailedLine = el("p", "note error worksilent");
  copyFailedLine.setAttribute("aria-live", "polite");
  copyFailedLine.hidden = true;

  var NOT_CHECKED = "Could not check for updates. Try again later.";

  // Top strip

  var status = window.CommanderStatus.create({
    str: str, dot: document.getElementById("dot"), statusText: statusText, state: stateNow, keyboard: keyboard, listed: listed, follower: follower, capital: capital,
    stateError: function () { return app.stateError; },
    gaveUp: workDialog.gaveUp
  });
  var renderTop = status.renderTop;
  var NO_COMMANDER = status.NO_COMMANDER;

  function openPage(page) {
    if (app.page === page) {
      return;
    }
    var go = function () {
      visit += 1;
      app.page = page;
      main.scrollTop = 0;
      // Fetched anew on every visit: the tray menu and the automatic
      // check change them while the window is open.
      if (page === "settings") {
        loadSettings(shows("settings"));
        // Commander looks for plugins again: a folder added since shows.
        run("plugins", "plugins", undefined, function (res) {
          if (res && Array.isArray(res.plugins) && stateNow()) {
            receivePlugins(res.plugins);
          }
        });
      } else if (page === "updates") {
        loadUpdate(shows("updates"));
      }
      app.savedAtRest = false;
      putSavedAway();
      render();
      refreshDefaults();
      // The mouse page reads the mouse on every visit.
      if (page === "g703" && mousePg) {
        mousePg.refresh();
      }
    };
    whenSaved(go);
  }

  var deviceMarks = window.CommanderDeviceMarks.create({
    str: str, state: stateNow, keyboard: keyboard, device: device, moduleOf: moduleOf, refusedLines: refusedLines, unanswered: unanswered,
    follower: follower, gameProfileNames: gameProfileNames, deviceName: deviceName, capital: capital, names: NAMES, replugHelp: replugHelp,
    heldLines: function (id) { return window.CommanderHeld ? window.CommanderHeld[id] : null; }
  });
  var markOf = deviceMarks.markOf;
  var kb7Mark = deviceMarks.kb7Mark;
  var notConnectedText = deviceMarks.notConnectedText;
  var ERROR = deviceMarks.ERROR;
  var IN_LOG = deviceMarks.IN_LOG;

  var marks = window.CommanderMarks.create({ deviceOffer: deviceOffer, pluginOffers: pluginOffers, dot: function () { return attention.dot(); } });
  var svgEl = marks.svgEl;
  var triangleMark = marks.triangleMark;

  var rowTips = window.CommanderRowTips.create(nav, el);

  var rowOrder = window.CommanderRowOrder.create({ nav: nav, el: el, call: call, plainError: plainError, quiet: rowTips.quiet, redraw: function () { renderNav(); },
    state: stateNow, takeOrder: told.takeOrder,
    note: function (list, text) {
      setNote("order:" + list, text, !!text);
      syncNotes();
    },
    settled: function () { places.offer(); }
  });

  var attention = window.CommanderAttention.create({ call: call, el: el, svgEl: svgEl, main: main, plugins: plugins, tell: rowTips.tell,
    atPlugins: function () { return app.page === "settings" && settingsPage.tab() === "plugins"; } });

  function deviceOffer() {
    return window.CommanderDeviceUpdates.offerName(stateNow(), listed);
  }

  function pluginOffers() {
    return window.CommanderPluginUpdates.offers(stateNow(), plugins());
  }

  var sideFoot = window.CommanderSideFoot.create({ el: el, str: str, run: run, noteLine: noteLine, marks: marks, state: stateNow, updateOffered: updateOffered });
  var sidebar = window.CommanderSidebar.create({
    el: el, str: str, nav: nav, state: stateNow, run: run, noteLine: noteLine, marks: marks, rowTips: rowTips, rowOrder: rowOrder, attention: attention,
    page: function () { return app.page; }, open: openPage,
    games: games, gameName: told.gameName, activeGame: told.activeGame, follower: follower,
    devices: sidebarDevices.shown, everyDeviceOff: told.everyDeviceOff, deviceName: deviceName, capitalFirst: capitalFirst, markOf: markOf,
    update: updateNow, updateOffered: updateOffered, deviceOffer: deviceOffer, pluginOffers: pluginOffers, renderFoot: sideFoot.renderFoot
  });
  var renderNav = sidebar.renderNav;
  var drawNavStatus = sidebar.drawNavStatus;

  var sideWidth = window.CommanderSideWidth.create(call, setSettings);

  // Pages

  function head(title, lead) {
    var out = [window.CommanderTips.whole(el("h1", "", title), "head:name")];
    if (lead) {
      out.push(el("p", "lead", lead));
    }
    return out;
  }

  var kb7Buttons = window.CommanderKB7Buttons;
  var places = window.CommanderPlaces.create({
    device: kb7Buttons.places(call), el: el, call: call, save: calls.save, plainError: plainError, names: NAMES,
    onDirtyChange: onDirtyChange, whenSaved: whenSaved, render: render, readState: readState, games: deviceProfiles, added: profileMade,
    state: stateNow, takePlaces: told.takePlaces,
    isSaving: function () { return !!app.savingAll; },
    active: function () { return keyboard().connected ? keyboard().profile : -1; },
    shown: function () { return { place: app.kb7Free < 0 ? app.kb7Profile : app.kb7Free, isFree: app.kb7Free >= 0 }; },
    show: function (n, isFree) {
      if (isFree) {
        app.kb7Free = n;
      } else {
        showProfile(n);
      }
      render();
    },
    takeDrops: function (chip, n) {
      if (editor) {
        editor.dropOn(chip, n);
      }
    },
    moved: function (was, now) {
      var to = function (n) {
        var at = was[n] ? now.indexOf(was[n]) : -1;
        return at < 0 ? n : at;
      };
      app.kb7Want = -1;
      app.kb7Profile = to(app.kb7Profile);
      app.kb7Free = to(app.kb7Free);
      kb7Editors().forEach(function (e) {
        e.ed.renumber(to);
      });
    }
  });

  // The Buttons and Lighting tabs: one editor each for the window's life.
  // Its node is put back in the page on every redraw, never rebuilt, so a
  // field being typed in keeps its focus and text.
  var editor = null;
  var buttonsPanel = el("div", "tabpanel");
  var lighting = null;
  var lightingPanel = el("div", "tabpanel");
  var mixer = null;
  var mixerPanel = el("div", "tabpanel");
  // The Screen tab is the KB7's, not a profile's: no profile is shown in it.
  var screenEd = null;
  var screenPanel = el("div", "tabpanel");
  // The Advanced tab is no editor: it has nothing to save.
  var defaultsTab = null;
  var defaultsPanel = el("div", "tabpanel");
  // The game profile pages share one editor the same way.
  var game = null;
  // The G703's page: its three tabs are one editor.
  var mousePg = null;
  // The pages of the device modules, by id, each made the first time it
  // is shown: a module that is off never gets its page. Each page is one
  // editor. The page scripts register in window.CommanderPages.
  var modulePgs = {};

  // kb7Editors are the KB7 page's editors there are, with the tab each sits
  // in.
  function kb7Editors() {
    var out = [];
    if (editor) {
      out.push({ ed: editor, tab: "buttons", panel: buttonsPanel, label: "Buttons" });
    }
    if (lighting) {
      out.push({ ed: lighting, tab: "lighting", panel: lightingPanel, label: "Lighting" });
    }
    return out;
  }

  // editors are all the editors there are. Only the page shown can have
  // changes: leaving a page asks first.
  function editors() {
    var out = kb7Editors();
    if (screenEd) {
      out.push({ ed: screenEd, tab: "screen", panel: screenPanel, label: "Screen" });
    }
    out.push({ ed: places, tab: "", panel: null, page: places.page, label: places.label() });
    if (game) {
      out.push({ ed: game, tab: "", panel: null, label: game.name() });
    }
    if (mousePg) {
      out.push({ ed: mousePg, tab: "", panel: null, page: mousePg.id, label: deviceName(mousePg.id) });
    }
    Object.keys(modulePgs).forEach(function (id) {
      var m = moduleOf(id);
      out.push({ ed: modulePgs[id], tab: "", panel: null, page: id, label: m ? str(m.name) : id });
    });
    return out;
  }

  // refreshEditors has the editors read their data again. The mouse page
  // reads the mouse itself, which takes a moment: it is not asked here.
  function refreshEditors() {
    editors().forEach(function (e) {
      if (e.ed !== mousePg) {
        e.ed.refresh();
      }
    });
  }

  var closing = window.CommanderClosing.create({
    editors: editors, dirtyEditors: dirtyEditors, typed: function () { return rename.typed(); }, render: render, close: closeWindow,
    savingAll: function () { return app.savingAll; },
    tell: function (unsaved) { tellWindow("__unsaved", unsaved); },
    leave: function () { whenSaved(closeWindow); },
    changed: dropLeaving, focusable: focusable, focusBack: focusBack
  });

  function dropLeaving() {
    if (dirtyEditors().length === 0) {
      app.leaving = null;
    }
  }

  function dirtyEditors() {
    var out = editors().filter(function (e) {
      return e.ed.dirty() || app.leaving === closeWindow && !!e.ed.popup && e.ed.popup.changed();
    });
    if (app.leaving === closeWindow && rename.typed()) {
      out.push(rename.editor());
    }
    return out;
  }

  // onDirtyChange can come in the middle of a redraw (render shows the
  // editor a profile), so the redraw it asks for waits for that one.
  function onDirtyChange(dirty) {
    // The question stays while another tab still has changes.
    if (!dirty) {
      dropLeaving();
    }
    if (dirty) {
      app.savedAtRest = false;
      putSavedAway();
    }
    Promise.resolve().then(render);
  }

  // whenSaved runs go now or, while a tab has unsaved changes, once the
  // user has answered the question in the page.
  function whenSaved(go) {
    app.leaving = app.afterSave = go;
    if (dirtyEditors().length === 0) {
      app.leaving = app.afterSave = null;
      go();
      return;
    }
    render();
    saveAllBtn.focus();
  }

  function closeWindow() {
    tellWindow("__close");
  }

  // unsavedText names what has changes as the screen shows it, so Discard
  // says what it drops: the tabs of the page shown, else the page.
  function unsavedText(asks) {
    var more = asks ? " Save or discard them to continue." : "";
    var dirty = dirtyEditors();
    var names = dirty.reduce(function (all, e) {
      var tabs = e.ed.changedTabs && e.page === app.page ? e.ed.changedTabs() : [];
      return all.concat(tabs.length ? tabs : e.label);
    }, []).filter(function (name, i, all) {
      return all.indexOf(name) === i;
    });
    dirty.forEach(function (e) {
      more += e.ed.more ? " " + e.ed.more() : "";
    });
    if (names.length === 0) {
      return "You have unsaved changes." + more;
    }
    var list = names.length < 3 ? names.join(" and ") :
      names.slice(0, -1).join(", ") + ", and " + names[names.length - 1];
    return "You have unsaved changes in " + list + "." + more;
  }

  // The save bar is the one place where changes are saved or dropped, for
  // every page and tab. It shows while anything is unsaved, stays in view
  // at the bottom, and is also the question asked before a page or profile
  // with unsaved changes is left.
  var saveBar = el("div", "savebar");
  saveBar.hidden = true;
  saveBar.setAttribute("role", "group");
  saveBar.setAttribute("aria-label", "Unsaved changes");
  var saveBarText = el("p", "savebar-text");
  saveBarText.setAttribute("aria-live", "polite");
  var saveBarActs = el("div", "savebar-acts");
  var barButton = window.CommanderSaveBar.buttons(el, saveBarActs);
  var undoBtn = barButton("save:undo", "btn", window.CommanderButtonWords.page.undo, function () {
    if (!app.savingAll && !undoBtn.hidden && undoBtn.action) {
      undoBtn.action();
    }
  });
  var saveAllBtn = barButton("save:all", "btn primary", "Save", saveAll);
  var discardAllBtn = barButton("save:discard", "btn", "Discard", discardAll);
  var keepBtn = barButton("save:keep", "btn", "Keep editing", keepEditing);
  function keepEditing() {
    if (!app.savingAll) {
      app.leaving = null;
      render();
    }
  }
  saveBar.appendChild(saveBarText);
  saveBar.appendChild(saveBarActs);
  var measureBar = window.CommanderSaveBar.keepRoom(main, saveBar);
  window.CommanderSaveBar.onRefresh(function () {
    var focused = document.activeElement;
    drawSaveBar();
    keepBarFocus(focused);
  });
  function keepBarFocus(focused) {
    if (saveBar.contains(focused) && !focusable(focused)) {
      focusBack(barFrom, barFromKey);
    }
  }
  var barFrom = null;
  var barFromKey = "";
  saveBar.addEventListener("focusin", function (e) {
    if (e.relatedTarget && !e.relatedTarget.closest("dialog, .savebar")) {
      barFrom = e.relatedTarget;
      barFromKey = str(barFrom.getAttribute("data-key"));
    }
  });

  // The line after a save made while Commander is not using the KB7: the
  // files are written, the keyboard is left alone.
  function restSavedText() {
    return "Saved. " + deviceAtStart("kb7") + " will get your changes when you restore your Commander settings.";
  }
  var restSaved = el("p", "note restsaved");
  restSaved.setAttribute("aria-live", "polite");
  restSaved.hidden = true;

  // The same place has the outcome of the last save to the KB7 that worked,
  // as Commander words it (control.SavedTextFor): "Saved to the KB7. 3
  // pictures sent, 9 unchanged." It comes with each new save, also one asked
  // in the tray, and goes as the line above does: on another page, with a new
  // change, or with new work on the KB7. A window that opens shows none.
  function savedCount() {
    var n = keyboard().savedCount;
    return typeof n === "number" ? n : 0;
  }

  // savedState looks at a state that just arrived: the first one only gives
  // the count, so an outcome from before the window opened stays away.
  function savedState() {
    if (app.savedOff < 0) {
      app.savedOff = savedCount();
    }
  }

  function putSavedAway() {
    setUnsent(false);
    app.savedOff = savedCount();
  }

  function savedText() {
    var text = str(keyboard().saved);
    return text && savedCount() !== app.savedOff ? text : "";
  }

  var UNSENT = "Could not send the changes to your devices yet. Commander tries again within a minute.";

  var UNSENT_MS = 60 * 1000;
  var unsentTimer = 0;

  function setUnsent(on) {
    clearTimeout(unsentTimer);
    app.unsent = on;
    if (on) {
      unsentTimer = setTimeout(function () {
        app.unsent = false;
        render();
      }, UNSENT_MS);
    }
  }

  function drawRestSaved() {
    if (!keyboard().rest) {
      app.savedAtRest = false;
    }
    var text = "";
    if (dirtyEditors().length === 0) {
      text = app.savedAtRest ? restSavedText() : savedText();
    }
    var unsent = !text && app.unsent;
    if (unsent) {
      text = UNSENT;
    }
    restSaved.classList.toggle("error", unsent);
    if (restSaved.textContent !== text) {
      restSaved.textContent = text;
    }
    restSaved.hidden = !text;
  }

  // saveAll saves every editor with changes, in turn, as one batch: Commander
  // reloads or writes to the keyboard once, after the last. The first editor
  // that does not go through stops the way out, and says why in its tab.
  function saveAll() {
    var list = dirtyEditors();
    if (app.savingAll || list.length === 0) {
      return;
    }
    var go = app.leaving;
    var failed = null;
    var quiet = function () {};
    // Only what the KB7 tabs save goes on the keyboard.
    var forKeyboard = list.some(function (e) {
      return !!e.tab || e.ed === places;
    });
    app.savingAll = true;
    app.afterSave = app.leaving;
    app.savedAtRest = false;
    render();
    var begun = false;
    var unsent = false;
    call("saveBegin", {}).then(function () {
      begun = true;
    }, quiet).then(function () {
      return list.reduce(function (p, e) {
        return p.then(function () {
          if (failed) {
            return null;
          }
          return e.ed.save().then(function (ok) {
            if (!ok) {
              failed = e;
            }
          }, function () {
            failed = e;
          });
        });
      }, Promise.resolve());
    }).then(function () {
      return call("saveEnd", {}).then(quiet, function () {
        unsent = begun && !workDialog.connectionLost() && failed !== list[0] && list.some(function (e) {
          return !!e.tab || e.ed === places || e.ed === game;
        });
      });
    }).then(function () {
      app.savingAll = false;
      app.leaving = null;
      go = closing.end() ? closeWindow : go && app.afterSave;
      if (!failed && forKeyboard && keyboard().rest) {
        app.savedAtRest = true;
      }
      if (!failed && go) {
        whenSaved(go);
      }
      setUnsent(unsent);
      if (failed && failed.tab) {
        app.tab = failed.tab;
      }
      if (failed && failed.page) {
        app.page = failed.page;
      }
      render();
      if (failed) {
        showErrorLine(failed.panel || failed.ed.node || main);
      }
    });
  }

  // firstShownError is the first error line inside within that is shown, as
  // one in a hidden panel has no place to scroll to: the first one in the
  // page's open tab panel if there is one, else the first one anywhere.
  function firstShownError(within) {
    if (!within || !within.querySelectorAll) {
      return null;
    }
    var shown = Array.prototype.filter.call(within.querySelectorAll(".note.error:not([hidden])"), function (n) {
      return n.getClientRects().length > 0;
    });
    var panel = within.querySelector('[role="tabpanel"]:not([hidden])') || (within.closest ? within.closest('[role="tabpanel"]') : null);
    var inPanel = panel ? shown.filter(function (n) {
      return panel.contains(n);
    }) : [];
    return inPanel[0] || shown[0] || null;
  }

  function shownNotice(within) {
    return within && within.querySelectorAll ? Array.prototype.filter.call(within.querySelectorAll(".mpproblem, .banner"), function (n) {
      return n.getClientRects().length > 0;
    })[0] || null : null;
  }

  // showErrorLine scrolls the first error line of the page that did not save,
  // or without one the notice that says why it can't be used now,
  // into view, clear of the save bar (savebar.js). It holds for every page
  // with a save bar, as they all save through it.
  function showErrorLine(within) {
    var line = firstShownError(within) || shownNotice(within);
    if (!line || !line.scrollIntoView) {
      return;
    }
    measureBar();
    line.scrollIntoView({ block: "nearest" });
  }

  function discardAll() {
    if (app.savingAll) {
      return;
    }
    var go = app.leaving;
    var list = dirtyEditors();
    app.leaving = null;
    list.forEach(function (e) {
      e.ed.discard();
    });
    if (go) {
      go();
      return;
    }
    render();
  }

  function drawSaveBar() {
    var dirty = dirtyEditors().length > 0;
    closing.tell(false);
    var asking = !!app.leaving && dirty;
    var state = window.CommanderSaveBar.actions(editors(), undoBtn, dirty, asking, app.savingAll);
    saveBar.hidden = !dirty && !state.says;
    saveBar.classList.toggle("asking", asking);
    var text = state.says || unsavedText(asking);
    if (saveBarText.textContent !== text) {
      saveBarText.textContent = text;
    }
    if (asking || state.says) {
      saveBarText.setAttribute("role", "alert");
    } else {
      saveBarText.removeAttribute("role");
    }
    saveAllBtn.hidden = discardAllBtn.hidden = !dirty;
    keepBtn.hidden = !asking;
    saveAllBtn.textContent = app.savingAll ? "Saving" : "Save";
    window.CommanderSaveBar.busy([saveAllBtn, discardAllBtn, keepBtn, undoBtn], app.savingAll);
  }

  // shownProfile is the KB7 profile for the Buttons tab: one just made or
  // gone to (until the state lists it), else the one picked, else the one on
  // the keyboard, else the lowest.
  function shownProfile() {
    var list = profiles();
    var has = function (n) {
      return list.some(function (p) {
        return p.number === n;
      });
    };
    if (app.kb7Want >= 0) {
      if (!has(app.kb7Want)) {
        return app.kb7Want;
      }
      app.kb7Want = -1;
    }
    if (has(app.kb7Profile)) {
      return app.kb7Profile;
    }
    var kb = keyboard();
    if (kb.connected && has(kb.profile)) {
      return kb.profile;
    }
    var low = -1;
    list.forEach(function (p) {
      if (typeof p.number === "number" && (low < 0 || p.number < low)) {
        low = p.number;
      }
    });
    return low;
  }

  var tabRow = window.CommanderTabs.create({ el: el, triangleMark: triangleMark });
  var ADVANCED = tabRow.ADVANCED;
  var advancedTab = tabRow.advancedTab;
  var tabBar = tabRow.tabBar;

  var tabs = [
    { id: "buttons", label: "Buttons" },
    { id: "lighting", label: "Lighting" },
    { id: "mixer", label: "Mixer" },
    { id: "screen", label: "Screen" },
    ADVANCED
  ];

  // refreshDefaults has the Advanced tab read the defaults again while it
  // shows: when it is selected, and after every state event.
  function refreshDefaults() {
    if (defaultsTab && app.page === "kb7" && app.tab === ADVANCED.id) {
      defaultsTab.refresh();
    }
  }

  var kb7Notices = window.CommanderKB7Notices.create({
    el: el, deviceAtStart: deviceAtStart, working: working, moved: moved, mark: mark, call: call,
    SETTLE_MS: SETTLE_MS, noticeFail: noticeFail, deviceInSentence: deviceInSentence,
    TRY_AGAIN: TRY_AGAIN, saveFailLead: saveFailLead, plainError: plainError, keyboard: keyboard,
    owedLine: owedLine, str: str, stateNow: stateNow, kb7Mark: kb7Mark, oneSentence: oneSentence,
    capitalFirst: capitalFirst, deviceName: deviceName, ERROR: ERROR, refusedLines: refusedLines,
    noAnswerText: noAnswerText, replugHelp: replugHelp,
    render: render
  });
  var noticeState = kb7Notices.noticeState;
  var owedState = kb7Notices.owedState;
  var noticeChoice = kb7Notices.noticeChoice;
  var drawNotice = kb7Notices.drawNotice;
  var drawOwed = kb7Notices.drawOwed;
  var notice = kb7Notices.notice;
  var owed = kb7Notices.owed;
  var kb7Problem = kb7Notices.kb7Problem;

  var notices = window.CommanderNotices.create({ el: el, triangle: triangleMark });

  function refusedNotice(id) {
    return notices.problem(id, refusedLines(id));
  }

  function failedLines(id) {
    var d = device(id) || {};
    if (d.unanswered) {
      return [noAnswerText(id)];
    }
    return d.failed ? ["Commander can't use " + deviceInSentence(id) + ".", IN_LOG] : [];
  }

  function awayNotice(id, advice) {
    return notices.problem(id, failedLines(id)) || notices.away(id, [notConnectedText(id) + "."].concat(advice || []));
  }

  function stateNotice(id, lines, isAway) {
    return notices.problem(id, lines) || (isAway ? awayNotice(id) : null);
  }

  function folderBanner(error) {
    var banner = el("div", "banner");
    banner.appendChild(el("strong", "", "Could not read the configuration folder"));
    banner.appendChild(el("span", "", error));
    return banner;
  }

  // kb7Page is the KB7's page: its heading with the keyboard's name and the
  // product's line, Rename as on every device's page, then the page.
  function kb7Page() {
    var st = stateNow() || {};
    var out = head(deviceName("kb7"), "Turtle Beach Command Series \u00b7 touchscreen, per-key lighting, volume mixer");
    if (moduleOf("kb7")) {
      out.push(rename.row("kb7"));
    }
    out = rename.beside(out);
    if (drawNotice()) {
      out.push(notice);
    } else if (drawOwed()) {
      out.push(owed);
    }
    if (str(st.loadError)) {
      out.push(folderBanner(st.loadError));
    }
    if (!str(st.loadError)) {
      // While the folder does not load the list is empty; keep the profile
      // (and a draft in it) until it loads again.
      var shown = shownProfile();
      if (!((dirtyEditors().length > 0 || closing.popupChanged()) && app.kb7Profile >= 0)) {
        app.kb7Profile = shown;
      }
      kb7Editors().forEach(function (e) {
        e.ed.show(app.kb7Profile);
      });
    }
    var kb = keyboard();
    if (profiles().length > 0 && !str(st.loadError)) {
      var landed = app.kb7Free < 0 ? -1 : places.lands(app.kb7Free);
      if (landed >= 0) {
        showProfile(landed);
      }
      out = out.concat(places.draw());
      kb7Buttons.sayCounts(out[0].querySelector(".lead") || out[1], window.CommanderGames.logic.inUseLine(st.kb7.inUse, st.kb7.places), editor, el);
    } else if (!str(st.loadError)) {
      out.push(el("p", "lead", "There are no profiles in the configuration folder yet."));
    }
    var problem = stateNotice("kb7", kb7Problem(), kb.waiting === "keyboard" && !kb.rest);
    if (app.kb7Free >= 0 && !str(st.loadError)) {
      return out.concat(problem || [], places.card());
    }
    var bar = el("div", "tabs");
    bar.setAttribute("role", "tablist");
    bar.setAttribute("aria-label", deviceName("kb7"));
    // One tab stop for the row; the arrow keys move between the tabs.
    function selectTab(id, focus) {
      app.tab = id;
      render();
      refreshDefaults();
      if (focus) {
        var b = document.getElementById("tab-" + id);
        if (b) {
          b.focus();
        }
      }
    }
    // The Screen tab is there when its script loaded.
    var shownTabs = tabs.filter(function (t) {
      return t.id !== "screen" || !!screenEd;
    });
    if (app.tab === "screen" && !screenEd) {
      app.tab = "buttons";
    }
    shownTabs.forEach(function (t, i) {
      var b = el("button", "tab", t.label);
      var selected = app.tab === t.id;
      b.type = "button";
      b.id = "tab-" + t.id;
      b.setAttribute("role", "tab");
      b.setAttribute("data-key", "tab:" + t.id);
      b.setAttribute("aria-controls", "tabpanel");
      b.setAttribute("aria-selected", selected ? "true" : "false");
      b.tabIndex = selected ? 0 : -1;
      b.addEventListener("click", function () {
        selectTab(t.id, false);
      });
      b.addEventListener("keydown", function (e) {
        var to = -1;
        if (e.key === "ArrowRight") {
          to = (i + 1) % shownTabs.length;
        } else if (e.key === "ArrowLeft") {
          to = (i + shownTabs.length - 1) % shownTabs.length;
        } else if (e.key === "Home") {
          to = 0;
        } else if (e.key === "End") {
          to = shownTabs.length - 1;
        }
        if (to >= 0) {
          e.preventDefault();
          selectTab(shownTabs[to].id, true);
        }
      });
      bar.appendChild(b);
    });
    out.push(bar);
    // What the KB7's row in the sidebar warns about, on top of every tab.
    if (problem) {
      out.push(problem);
    }
    var panel;
    var shownEditor = null;
    kb7Editors().forEach(function (e) {
      if (e.tab === app.tab) {
        shownEditor = e;
      }
    });
    var what = { buttons: "buttons", lighting: "lighting" }[app.tab];
    if (app.tab === "mixer") {
      // The mixer follows Windows, not the configuration folder.
      if (mixer) {
        panel = mixerPanel;
        if (panel.firstChild !== mixer.node) {
          panel.replaceChildren(mixer.node);
        }
      } else {
        panel = el("div", "tabpanel");
        panel.appendChild(el("p", "note error", "Could not load the Mixer tab."));
      }
    } else if (app.tab === "screen" && screenEd) {
      // The screen timeout is the KB7's, not a profile's: the tab shows also
      // without profiles. While the folder does not load, a save says which
      // file to fix.
      panel = screenPanel;
      if (panel.firstChild !== screenEd.node) {
        panel.replaceChildren(screenEd.node);
      }
      // Drawn with the page, so its explanation names the KB7 by the name
      // it has now.
      screenEd.refresh();
    } else if (app.tab === ADVANCED.id) {
      // The defaults are the keyboard's, not the configuration's: the tab
      // shows also without profiles and while the folder does not load.
      if (defaultsTab) {
        panel = defaultsPanel;
        if (panel.firstChild !== defaultsTab.node) {
          panel.replaceChildren(defaultsTab.node);
        }
      } else {
        panel = el("div", "tabpanel");
        panel.appendChild(el("p", "note error", "Could not load the Advanced tab."));
      }
    } else if (str(st.loadError)) {
      panel = el("div", "tabpanel");
      panel.appendChild(el("p", "note error", "Could not show the " + what + ". Commander can't read the configuration folder."));
      panel.appendChild(el("p", "note error", st.loadError));
    } else if (!shownEditor || app.kb7Profile < 0) {
      panel = el("div", "tabpanel", "There are no profiles to show.");
    } else {
      panel = shownEditor.panel;
      if (panel.firstChild !== shownEditor.ed.node) {
        panel.replaceChildren(shownEditor.ed.node);
      }
    }
    panel.id = "tabpanel";
    panel.setAttribute("role", "tabpanel");
    panel.setAttribute("aria-labelledby", "tab-" + app.tab);
    out.push(panel);
    return out;
  }

  // mousePage is the G703's page: its heading with the mouse's name and
  // the line the page gives, Rename as on every device module's page, then
  // the page.
  function mousePage() {
    var out = head(deviceName("g703"), mousePg ? mousePg.lead() : "");
    if (!mousePg) {
      out.push(el("p", "note error", "Could not load " + deviceInSentence("g703") + " page."));
      return out;
    }
    if (moduleOf("g703")) {
      out.push(rename.row("g703"));
    }
    out = rename.beside(out);
    if (!mousePg.node.isConnected) {
      mousePg.draw();
    }
    out.push(mousePg.node);
    return out;
  }

  var rename = window.CommanderRename.create({
    el: el, str: str, button: button, noteLine: noteLine, run: run, render: render, moduleOf: moduleOf,
    deviceName: deviceName,
    busy: requests.isBusy, clearNote: requests.clearNote, setLead: requests.setLead,
    onModules: told.takeModules,
    onTyped: function () {
      if (app.leaving && !app.savingAll && dirtyEditors().length === 0) {
        app.leaving = null;
      }
      drawSaveBar();
    }
  });

  // modulePg is the page of the device module with this id, made the
  // first time it is asked for; null when no page script registered it.
  function modulePg(id) {
    var pages = window.CommanderPages || {};
    if (!modulePgs[id] && pages.hasOwnProperty(id)) {
      modulePgs[id] = pages[id].create(pageApi());
    }
    return modulePgs[id] || null;
  }

  // pageApi is what a device module's page gets from the window.
  function pageApi() {
    return {
      call: call, save: calls.save, readState: readState, el: el, plainError: plainError, onDirtyChange: onDirtyChange,
      tabBar: tabBar, advancedTab: advancedTab, whenSaved: whenSaved, buttons: window.CommanderButtonPage,
      names: NAMES, noAnswer: noAnswerText,
      savedLater: savedLaterText, folderBanner: folderBanner, problemNotice: notices.problem, refusedNotice: refusedNotice, awayNotice: awayNotice,
      state: stateNow,
      takeZones: told.takeZones, takeLighting: told.takeLighting, takeDockSettings: told.takeDockSettings,
      active: activeGameId, onPopup: closing.onPopup, keepEditing: keepEditing,
      profiles: deviceProfiles, targets: buttonTargets,
      plugins: plugins,
      games: gameProfileNames
    };
  }

  // modulePage is a device module's page: its heading with the device's
  // name and the page's line, then the page.
  function modulePage(id) {
    var m = moduleOf(id);
    var name = m ? str(m.name) : id;
    var pg = modulePg(id);
    if (!pg) {
      return head(name);
    }
    var out = head(name, pg.lead());
    out.push(rename.row(id));
    out = rename.beside(out);
    pg.draw();
    out.push(pg.node);
    return out;
  }

  // pageOf is the page of the game with this id: "desktop", a game's id,
  // or "" for a new one.
  function pageOf(id) {
    if (id === "desktop") {
      return "desktop";
    }
    return id === "" ? "new" : "game:" + id;
  }

  // gameIdOf is the id of the game a page shows, or null when it shows
  // none. A game's page stays while the editor holds that game, so a save
  // that gives it a new id, or a state event that has not caught up, does
  // not close it.
  function gameIdOf(page) {
    if (page === "desktop") {
      return "desktop";
    }
    if (page === "new") {
      return "";
    }
    if (page.indexOf("game:") !== 0) {
      return null;
    }
    var id = page.slice(5);
    var known = games().some(function (g) {
      return str(g.id) === id;
    });
    return known || (game && game.shows() === id) ? id : null;
  }

  function gamePage(id) {
    if (!game) {
      return [el("p", "note error", "Could not load the game profiles.")];
    }
    game.show(id);
    var out = [game.head];
    out.push(game.node);
    return out;
  }

  // openProfile opens the KB7 page on the Buttons tab of profile n, for
  // the Edit link of a game profile.
  function openProfile(n) {
    whenSaved(function () {
      app.page = "kb7";
      app.tab = "buttons";
      app.kb7Want = app.kb7Free = -1;
      app.kb7Profile = n;
      main.scrollTop = 0;
      render();
    });
  }

  // gameSaved follows a game whose save gave it another id.
  function gameSaved(oldId, newId) {
    if (app.page === pageOf(oldId)) {
      app.page = pageOf(newId);
    }
    render();
  }

  function gameCopied(oldId, newId) {
    if (app.page === pageOf(oldId)) {
      app.page = pageOf(newId);
      main.scrollTop = 0;
    }
    render();
  }

  function showProfile(n) {
    app.kb7Want = app.kb7Free = -1;
    app.kb7Profile = n;
    kb7Editors().forEach(function (e) {
      e.ed.show(n);
    });
  }

  // profileMade shows the KB7 profile just made, on the tab that is open.
  function profileMade(n, stayed) {
    app.kb7Added = "profile:" + n;
    if (stayed && dirtyEditors().length === 0) {
      showProfile(n);
      app.kb7Want = n;
    }
    render();
  }

  function copyFailed(id, text) {
    app.copyFailed = gameIdOf(app.page) === id ? null : { page: app.page, text: text };
    render();
  }

  function drawCopyFailed() {
    if (app.copyFailed && app.copyFailed.page !== app.page) {
      app.copyFailed = null;
    }
    var text = app.copyFailed ? app.copyFailed.text : "";
    if (copyFailedLine.textContent !== text) {
      copyFailedLine.textContent = text;
    }
    copyFailedLine.hidden = !text;
  }

  function gameDeleted() {
    app.leaving = null;
    app.page = "desktop";
    main.scrollTop = 0;
    render();
  }

  function shows(page) {
    var started = visit;
    return function () {
      return app.page === page && visit === started;
    };
  }

  function receivePlugins(list) {
    told.takePlugins(list);
    requests.forget(function (key) {
      return key.startsWith("plugin:") && !stateNow().plugins.some(function (p) { return p && "plugin:" + p.id === key; });
    });
  }

  var settingsPage = window.CommanderSettings.create({
    el: el, str: str, call: call, render: render, requests: requests, plainError: plainError, plainText: plainText,
    names: NAMES, moduleOf: moduleOf, head: head, tabBar: tabBar, attention: attention, sidebarDevices: sidebarDevices,
    takeLogPath: settingsState.takeLogPath,
    setSettings: setSettings, loadSettings: function () { return loadSettings(shows("settings")); }, failEnd: failEnd,
    plugins: plugins, receivePlugins: receivePlugins, takeModules: told.takeModules, takePluginUpdates: told.takePluginUpdates, pluginUpdates: window.CommanderPluginUpdates, deviceUpdates: window.CommanderDeviceUpdates,
    state: stateNow,
    settings: settingsNow, settingsError: settingsState.settingsError,
    askDialog: function (by) { return window.CommanderGames.askDialog(by); }
  });

  function updatesPage() {
    return window.CommanderUpdates.page({
      el: el, str: str, head: head, button: button, run: run, noteLine: noteLine, setNote: setNote, notes: requests.notes,
      state: stateNow, update: updateNow, updateError: updateState.updateError, listed: listed, plugins: plugins, setUpdate: setUpdate, notChecked: NOT_CHECKED, call: call, render: render,
      current: function () { return stateNow().pluginUpdates; },
      receive: told.takePluginUpdates, takeDeviceUpdate: told.takeDeviceUpdate
    });
  }

  function renderMain() {
    var page = app.page;
    var out;
    if (!stateNow()) {
      out = [el("p", "note error", app.stateError ? plainError(NO_COMMANDER, app.stateError) : "Connecting to Commander")];
    } else if (gameIdOf(page) !== null) {
      out = gamePage(gameIdOf(page));
    } else if (page === "settings") {
      out = settingsPage.draw();
    } else if (page === "updates") {
      out = updatesPage();
    } else if (page === "kb7" && listed("kb7")) {
      out = kb7Page();
    } else if (page === "g703" && mouseListed()) {
      out = mousePage();
    } else if (moduleOf(page) && listed(page)) {
      out = modulePage(page);
    } else {
      // The page cannot show (its device is off or not known): the page
      // the window opens on, which always can.
      goHome();
      renderMain();
      return;
    }
    drawCopyFailed();
    out.unshift(copyFailedLine);
    // First what the user has to know when the work dialog gave up.
    drawWorkSilent();
    out.unshift(workSilent);
    // The save bar comes last in every page and sticks to its bottom.
    drawRestSaved();
    out.push(restSaved);
    var asks = app.leaving === closeWindow && closing.popupChanged();
    if (!asks) {
      out.push(saveBar);
    }
    var top = main.scrollTop;
    window.CommanderCommon.replaceKeeping(main, out);
    drawSaveBar();
    main.scrollTop = top;
    // Keys are recorded only while their tab is shown.
    kb7Editors().forEach(function (e) {
      if (out.indexOf(e.panel) < 0) {
        e.ed.stopRecording();
      }
    });
    if (mousePg && out.indexOf(mousePg.node) < 0) {
      mousePg.stopRecording();
    }
    // A question in a dialog over the window goes with the page it asks
    // about, as a box in that page did.
    if (mousePg && !mousePg.node.isConnected) {
      mousePg.leave();
    }
    if (defaultsTab && !defaultsTab.node.isConnected) {
      defaultsTab.leave();
    }
    if (game && !game.node.isConnected) {
      game.leave();
    }
    settingsPage.drawn();
    Object.keys(modulePgs).forEach(function (id) {
      var pg = modulePgs[id];
      if (out.indexOf(pg.node) < 0) {
        pg.stopRecording();
      }
    });
    closing.askIn(asks ? saveBar : null);
    pollMixer(out.indexOf(mixerPanel) >= 0);
  }

  // pollMixer lets the Mixer tab ask for the volumes while it shows and the
  // window can be seen.
  function pollMixer(shown) {
    if (!mixer) {
      return;
    }
    if (shown && document.visibilityState === "visible") {
      mixer.start();
    } else {
      mixer.stop();
    }
  }

  // A drag in progress is canceled by the browser when the element being
  // dragged, or the one it is over, leaves the page; a redraw replaces
  // both. While a drag runs, redraws wait and one follows when it ends
  // (seen 2026-12-02: dragging a button on the KB7 and the DisplayPad did
  // nothing, as state events redrew the page every few seconds).
  document.addEventListener("dragstart", function () {
    app.dragging = true;
  }, true);
  document.addEventListener("dragend", function () {
    app.dragging = false;
    if (app.renderLater) {
      app.renderLater = false;
      render();
    }
  }, true);
  // A drag with the pointer on a preview (a title, a picture) loses the
  // pointer when a redraw moves the preview: it says when it starts and
  // ends (buttons/crop.js dragSignal), and redraws wait for it the same way.
  document.addEventListener("previewdragstart", function () {
    app.dragging = true;
  });
  document.addEventListener("previewdragend", function () {
    app.dragging = false;
    if (app.renderLater) {
      app.renderLater = false;
      render();
    }
  });

  frame.refuseFiles();

  function render() {
    if (!app.started) {
      return;
    }
    if (app.dragging) {
      app.renderLater = true;
      return;
    }
    // Keep the focus on the same control across a redraw.
    var focused = document.activeElement;
    var key = focused && focused.getAttribute ? focused.getAttribute("data-key") : null;
    var removeIndex = key && key.startsWith("removePlugin:") ?
      Array.from(document.querySelectorAll('[data-key^="removePlugin:"]')).indexOf(focused) : -1;
    if (key !== "profile:use") {
      app.kb7Added = "";
    }
    renderTop();
    renderMain();
    syncNotes();
    renderNav();
    attention.look();
    watchHeight();
    if (app.kb7Added && document.querySelector('[data-key="' + app.kb7Added + '"]')) {
      key = app.kb7Added;
      app.kb7Added = "";
    }
    if (key) {
      var again = document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
      if (!again && key.indexOf("notice:") === 0) {
        // The notice went away with the choice: the focus goes to the tabs.
        again = document.getElementById("tab-" + app.tab);
      }
      if (!again && key.startsWith("installPlugin:")) {
        again = document.querySelector('[data-key="plugin:' + CSS.escape(key.split(":")[1]) + '"]');
      }
      if (!again && removeIndex >= 0) {
        again = document.querySelectorAll('[data-key^="removePlugin:"]')[removeIndex] ||
          document.querySelector('.get-plugins [data-key="checkPluginUpdates"]');
      }
      if (!again && key.startsWith("pluginUpdate:")) {
        again = document.getElementById("plugin-version-" + key.split(":")[2]) ||
          document.querySelector('[data-key="checkPluginUpdates"]');
      }
      if (!again && key.startsWith("nav:")) {
        again = nav.querySelector('[data-key="nav:' + CSS.escape(sidebarDevices.beside(key.slice(4))) + '"]');
      }
      if (again) {
        again.focus({ preventScroll: !/^(installPlugin|removePlugin):/.test(key) || key === again.getAttribute("data-key") });
      }
    }
    keepBarFocus(focused);
    places.hold(main);
  }

  // Start

  if (!view) {
    statusText.textContent = "Open this page from Commander";
    main.replaceChildren(el("p", "note error", "This page only works in Commander's window."));
    return;
  }
  view.addEventListener("message", onMessage);
  // Ctrl+S saves, as everywhere, but not behind the work dialog.
  document.addEventListener("keydown", function (e) {
    if (e.ctrlKey && !e.altKey && !e.shiftKey && (e.key === "s" || e.key === "S") && !e.defaultPrevented) {
      e.preventDefault();
      if (workDialog.up()) {
        return;
      }
      saveAll();
    }
  });
  frame.followWindows();
  applyTheme();
  if (kb7Buttons) {
    editor = kb7Buttons.create({
      call: call, save: calls.save, el: el, plainError: plainError, onDirtyChange: onDirtyChange,
      atRest: atRest, targets: buttonTargets, plugins: plugins, games: gameProfileNames, names: NAMES, onPopup: closing.onPopup, keepEditing: keepEditing,
      savedNow: function () {
        app.savedAtRest = atRest();
        render();
      },
      // A button moved or copied to another KB7 profile: the page goes to
      // that profile, unless another tab has unsaved changes, which a
      // switch would drop (its Buttons editor keeps its own). Says whether
      // it went.
      onPlaced: function (p) {
        if (dirtyEditors().some(function (e) { return e.ed !== editor; })) {
          return false;
        }
        showProfile(p);
        render();
        return true;
      }
    });
  }
  if (window.CommanderLighting) {
    lighting = window.CommanderLighting.create({
      call: call, save: calls.save, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
      atRest: atRest, plugins: plugins, names: NAMES
    });
  }
  if (window.CommanderGames) {
    game = window.CommanderGames.create({
      call: call, save: calls.save, el: el, plainError: plainError, onDirtyChange: onDirtyChange,
      onSaved: gameSaved, onCopied: gameCopied, onCopyFailed: copyFailed, onDeleted: gameDeleted, openProfile: openProfile,
      whenSaved: whenSaved, listed: listed, names: NAMES, devices: shownDevices,
      // Desktop's name as the sidebar shows it, for its page's heading.
      desktopName: function () {
        return gameProfileNames()[0];
      }
    });
  }
  if (window.CommanderMixer) {
    mixer = window.CommanderMixer.create({ call: call, el: el, plainError: plainError, names: NAMES });
  }
  if (window.CommanderScreen) {
    screenEd = window.CommanderScreen.create({
      call: call, save: calls.save, el: el, plainError: plainError, onDirtyChange: onDirtyChange, names: NAMES, savedLater: savedLaterText,
      state: stateNow
    });
  }
  if (window.CommanderMouse) {
    mousePg = window.CommanderMouse.create({
      call: call, save: calls.save, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
      tabBar: tabBar, advancedTab: advancedTab, setWork: setMouseWork, keys: window.CommanderKeys,
      names: NAMES, problemNotice: notices.problem, refusedNotice: refusedNotice, awayNotice: awayNotice,
      state: stateNow
    });
  }
  if (window.CommanderDefaults) {
    defaultsTab =window.CommanderDefaults.create({
      call: call, el: el, plainError: plainError, sentences: sentences, names: NAMES, capital: capital,
      state: stateNow,
      mark: mark,
      moved: moved,
      settleMs: SETTLE_MS
    });
  }
  frame.watchLists();
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "visible") {
      wakeCheck();
    }
    if (app.started) {
      pollMixer(app.page === "kb7" && app.tab === "mixer" && mixerPanel.isConnected);
    }
  });
  window.addEventListener("focus", function () {
    if (app.started) {
      refreshEditors();
      if (mousePg && app.page === "g703") {
        mousePg.refresh();
      }
      refreshDefaults();
    }
  });

  var gotState = readState();
  var gotSettings = loadSettings();
  Promise.all([gotState, gotSettings]).then(function () {
    app.started = true;
    if (stateNow()) {
      goHome();
    }
    render();
    syncWork();
  });
  loadUpdate();
})();
