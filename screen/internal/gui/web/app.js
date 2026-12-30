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
    var mouseWas = mousePage.before();
    told.takeState(rowOrder.hold(state));
    kb7Page.arrived();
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
    mousePage.stateCame(mouseWas, readAll);
    var game = gamePages.editor();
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
    failedLines: function (id) { return notices.failedLines(id); }, readState: readState,
    renderTop: function () { renderTop(); },
    popup: function () { return closing.popup(); },
    tab: function () { return kb7Tabs.tab(); },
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
      savedLine.setAtRest(false);
      putSavedAway();
      render();
      refreshDefaults();
      mousePage.visited(page);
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
    settled: function () { kb7Page.offer(); }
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

  var savedLine = window.CommanderKB7Saved.create({
    el: el, str: str, keyboard: keyboard, deviceAtStart: deviceAtStart, render: render,
    dirtyEditors: function () { return unsaved.dirtyEditors(); }
  });
  var savedState = savedLine.savedState;
  var putSavedAway = savedLine.putSavedAway;

  var unsaved = window.CommanderUnsaved.create({
    main: main, el: el, str: str, call: call, render: render, editors: editors, tellWindow: tellWindow,
    focusable: focusable, focusBack: focusBack, connectionLost: workDialog.connectionLost,
    setAtRest: savedLine.setAtRest, putSavedAway: putSavedAway, setUnsent: savedLine.setUnsent,
    page: function () { return app.page; },
    setPage: function (page) { app.page = page; },
    setTab: function (tab) { kb7Tabs.openTab(tab); },
    typed: function () { return rename.typed(); },
    typedEditor: function () { return rename.editor(); },
    tellClosing: function (again) { closing.tell(again); },
    closingEnd: function () { return closing.end(); }
  });
  var dirtyEditors = unsaved.dirtyEditors;
  var onDirtyChange = unsaved.onDirtyChange;
  var whenSaved = unsaved.whenSaved;
  var closeWindow = unsaved.closeWindow;
  var saveAll = unsaved.saveAll;
  var keepEditing = unsaved.keepEditing;
  var drawSaveBar = unsaved.draw;

  // editors are all the editors there are. Only the page shown can have
  // changes: leaving a page asks first.
  function editors() {
    var out = kb7Page.editors();
    var game = gamePages.editor();
    if (game) {
      out.push({ ed: game, tab: "", panel: null, label: game.name(), isSent: true });
    }
    return out.concat(mousePage.editors(), modulePages.editors());
  }

  // refreshEditors has the editors read their data again. The mouse page
  // reads the mouse itself, which takes a moment: it is not asked here.
  function refreshEditors() {
    editors().forEach(function (e) {
      if (e.ed !== mousePage.editor()) {
        e.ed.refresh();
      }
    });
  }

  var closing = window.CommanderClosing.create({
    editors: editors, dirtyEditors: dirtyEditors, typed: function () { return rename.typed(); }, render: render, close: closeWindow,
    savingAll: unsaved.savingAll,
    tell: function (unsaved) { tellWindow("__unsaved", unsaved); },
    leave: function () { whenSaved(closeWindow); },
    changed: unsaved.dropLeaving, focusable: focusable, focusBack: focusBack
  });

  var tabRow = window.CommanderTabs.create({ el: el, triangleMark: triangleMark });
  var advancedTab = tabRow.advancedTab;
  var tabBar = tabRow.tabBar;

  var kb7Tabs = window.CommanderKB7Tabs.create({
    el: el, str: str, render: render, atRest: atRest, deviceName: deviceName, ADVANCED: tabRow.ADVANCED,
    page: function () { return app.page; },
    call: call, save: calls.save, plainError: plainError, sentences: sentences, names: NAMES, capital: capital,
    state: stateNow, plugins: plugins, targets: buttonTargets, games: gameProfileNames, mark: mark, moved: moved, SETTLE_MS: SETTLE_MS,
    savedLater: savedLaterText, onDirtyChange: onDirtyChange, dirtyEditors: dirtyEditors,
    onPopup: closing.onPopup, keepEditing: keepEditing, setAtRest: savedLine.setAtRest,
    showProfile: function (n) { kb7Page.showProfile(n); }
  });
  var refreshDefaults = kb7Tabs.refreshDefaults;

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

  var notices = window.CommanderPageNotices.create({
    el: el, triangle: triangleMark, device: device, refusedLines: refusedLines, deviceInSentence: deviceInSentence,
    notConnectedText: notConnectedText, noAnswerText: noAnswerText, IN_LOG: IN_LOG
  });
  var refusedNotice = notices.refusedNotice;
  var awayNotice = notices.awayNotice;
  var folderBanner = notices.folderBanner;

  var rename = window.CommanderRename.create({
    el: el, str: str, button: button, noteLine: noteLine, run: run, render: render, moduleOf: moduleOf,
    deviceName: deviceName,
    busy: requests.isBusy, clearNote: requests.clearNote, setLead: requests.setLead,
    onModules: told.takeModules,
    onTyped: unsaved.onTyped
  });

  var kb7Page = window.CommanderKB7Page.create({
    el: el, str: str, main: main, head: head, rename: rename, tabs: kb7Tabs, kb7Notices: kb7Notices, notices: notices,
    state: stateNow, profiles: profiles, keyboard: keyboard, moduleOf: moduleOf, deviceName: deviceName, atRest: atRest,
    call: call, save: calls.save, plainError: plainError, names: NAMES, render: render, readState: readState,
    games: deviceProfiles, takePlaces: told.takePlaces, savingAll: unsaved.savingAll,
    onDirtyChange: onDirtyChange, whenSaved: whenSaved, dirtyEditors: dirtyEditors, popupChanged: closing.popupChanged,
    setPage: function (page) { app.page = page; },
    inUseLine: function (used, all) { return window.CommanderGames.logic.inUseLine(used, all); }
  });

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

  var mousePage = window.CommanderMousePage.create({
    el: el, head: head, rename: rename, device: device, moduleOf: moduleOf, refusedLines: refusedLines,
    deviceName: deviceName, deviceInSentence: deviceInSentence,
    page: function () { return app.page; },
    api: {
      call: call, save: calls.save, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
      tabBar: tabBar, advancedTab: advancedTab, setWork: setMouseWork, keys: window.CommanderKeys,
      names: NAMES, problemNotice: notices.problem, refusedNotice: refusedNotice, awayNotice: awayNotice,
      state: stateNow
    }
  });

  var modulePages = window.CommanderModulePages.create({
    str: str, head: head, rename: rename, moduleOf: moduleOf, api: pageApi,
    pages: function () { return window.CommanderPages || {}; }
  });

  var gamePages = window.CommanderGamePage.create({
    el: el, str: str, main: main, call: call, save: calls.save, render: render, plainError: plainError, names: NAMES,
    games: games, listed: listed, devices: shownDevices, gameProfileNames: gameProfileNames,
    page: function () { return app.page; },
    setPage: function (page) { app.page = page; },
    whenSaved: whenSaved, onDirtyChange: onDirtyChange, forgetLeaving: unsaved.forgetLeaving, openProfile: kb7Page.openProfile
  });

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
    } else if (gamePages.idOf(page) !== null) {
      out = gamePages.draw(gamePages.idOf(page));
    } else if (page === "settings") {
      out = settingsPage.draw();
    } else if (page === "updates") {
      out = updatesPage();
    } else if (page === "kb7" && listed("kb7")) {
      out = kb7Page.draw();
    } else if (page === "g703" && mouseListed()) {
      out = mousePage.draw();
    } else if (moduleOf(page) && listed(page)) {
      out = modulePages.draw(page);
    } else {
      // The page cannot show (its device is off or not known): the page
      // the window opens on, which always can.
      goHome();
      renderMain();
      return;
    }
    gamePages.drawFailed();
    out.unshift(gamePages.failedLine);
    // First what the user has to know when the work dialog gave up.
    drawWorkSilent();
    out.unshift(workSilent);
    // The save bar comes last in every page and sticks to its bottom.
    savedLine.draw();
    out.push(savedLine.node);
    var asks = unsaved.isClosing() && closing.popupChanged();
    if (!asks) {
      out.push(unsaved.bar);
    }
    var top = main.scrollTop;
    window.CommanderCommon.replaceKeeping(main, out);
    drawSaveBar();
    main.scrollTop = top;
    kb7Tabs.stopRecording(out);
    mousePage.drawn(out);
    kb7Tabs.leave();
    var game = gamePages.editor();
    if (game && !game.node.isConnected) {
      game.leave();
    }
    settingsPage.drawn();
    modulePages.drawn(out);
    closing.askIn(asks ? unsaved.bar : null);
    kb7Tabs.pollMixer(out);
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
      kb7Page.setAdded("");
    }
    renderTop();
    renderMain();
    syncNotes();
    renderNav();
    attention.look();
    watchHeight();
    if (kb7Page.added() && document.querySelector('[data-key="' + kb7Page.added() + '"]')) {
      key = kb7Page.added();
      kb7Page.setAdded("");
    }
    if (key) {
      var again = document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
      if (!again && key.indexOf("notice:") === 0) {
        // The notice went away with the choice: the focus goes to the tabs.
        again = document.getElementById("tab-" + kb7Tabs.tab());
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
    unsaved.keepFocus(focused);
    kb7Page.hold(main);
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
  kb7Tabs.start();
  gamePages.start();
  mousePage.start();
  frame.watchLists();
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "visible") {
      wakeCheck();
    }
    if (app.started) {
      kb7Tabs.seen();
    }
  });
  window.addEventListener("focus", function () {
    if (app.started) {
      refreshEditors();
      mousePage.focused();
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
