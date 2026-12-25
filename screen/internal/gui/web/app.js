/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// Commander's window. Every value from Commander is treated as text: the
// page is built with createElement and textContent only.

(function () {
  var view = window.chrome && window.chrome.webview;
  var nav = document.getElementById("nav");
  var main = document.getElementById("main");
  var statusText = document.getElementById("status");
  var dot = document.getElementById("dot");

  var app = {
    state: null,
    stateError: "",
    settings: null,
    settingsError: "",
    update: null,
    updateError: "",
    page: "kb7", // "kb7", a device module's id, "desktop", "game:<id>", "new", "settings", "updates"; homePage() while it cannot show
    tab: "buttons",
    settingsTab: "general", // the tab of the Settings page that shows
    kb7Profile: -1, // the KB7 profile the Buttons tab shows
    kb7Want: -1, // a profile just made, shown before the state lists it
    leaving: null, // what to do once the unsaved-changes question is answered
    busy: {}, // control key: true while its call runs
    notes: {}, // control key: {text, error}
    noticeRunning: "", // the call of the changed-keyboard notice that runs
    noticeAsked: false, // Commander took a choice made in the notice
    noticeWait: null, // the mark of that choice, until the state shows it
    noticeStale: "", // the state's error when the choice was made; null once its work showed
    noticeShown: "", // the state's error that shows under the notice's buttons
    owedRunning: false, // the Try again of the notice of a save not on the KB7 yet runs
    owedWait: null, // the mark of that Try again, until the state shows it
    owedError: "",
    savedAtRest: false, // the last save was made while Commander is not using the KB7
    unsent: false,
    toldUnsaved: false,
    savedOff: -1, // the state's savedCount whose line is put away; -1 before the first state
    lost: false, // a call failed because the connection to Commander is gone
    mouseWork: "", // the id of the device a call of the mouse page writes to; "" while none runs
    work: [], // the work that runs, as Commander's last "work" event lists it
    workSilent: "", // the line while Commander does not respond
    started: false // the first state and settings answers are in
  };

  // Calls

  var nextId = 0;
  var pending = {};

  function post(obj) {
    view.postMessage(JSON.stringify(obj));
  }

  function tellWindow(name, args) {
    nextId += 1;
    post({ id: nextId, call: name, args: args });
  }

  function call(name, args) {
    return new Promise(function (resolve, reject) {
      nextId += 1;
      var id = nextId;
      pending[id] = { resolve: resolve, reject: reject, name: name };
      var msg = { id: id, call: name };
      if (args !== undefined) {
        msg.args = args;
      }
      post(msg);
    });
  }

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
      whenSaved(function () {
        tellWindow("__close");
      });
      return;
    }
    if (typeof m.event === "string") {
      // Every event is a sign that Commander is there.
      if (m.event === "work" && m.data && typeof m.data === "object") {
        app.work = Array.isArray(m.data.work) ? m.data.work : [];
      }
      heard();
      if (m.event === "state" && m.data && typeof m.data === "object") {
        var before = app.state ? withoutProgress(app.state) : "";
        var mouseWas = !!(device("g703") && device("g703").connected);
        var refusedWas = refusedLines("g703").join(" ");
        app.state = m.data;
        app.stateError = "";
        noticeState();
        owedState();
        saveEnded();
        savedState();
        if (app.started) {
          if (before === withoutProgress(app.state)) {
            renderTop();
            drawNavStatus();
            syncWork();
            return;
          }
          render();
          refreshEditors();
          // The mouse page reads the mouse again when Commander has just
          // found it, or says something else about its firmware.
          var mouse = device("g703");
          var refusedNow = refusedLines("g703").join(" ") !== refusedWas;
          if (mousePg && refusedNow) {
            mousePg.draw();
          }
          if (mousePg && app.page === "g703" && (refusedNow || !mouseWas && mouse && mouse.connected)) {
            mousePg.refresh();
          }
          refreshDefaults();
          syncWork();
        }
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
    if (typeof m.id !== "number" || !Object.prototype.hasOwnProperty.call(pending, m.id)) {
      return;
    }
    var p = pending[m.id];
    delete pending[m.id];
    if (typeof m.error === "string") {
      // The error goes to whoever made the call and shows there. When it
      // says that the connection to Commander is gone, no state will end
      // the dialog over the page either.
      if (lostConnection(m.error)) {
        app.lost = true;
        syncWork();
      } else {
        answered(p.name);
      }
      p.reject(new Error(m.error));
    } else {
      answered(p.name);
      p.resolve(m.result);
    }
  }

  // Theme

  var dark = window.matchMedia("(prefers-color-scheme: dark)");
  var postedTheme = "";

  function applyTheme() {
    var choice = app.settings ? app.settings.theme : "system";
    var effective = choice === "light" || choice === "dark" ? choice : (dark.matches ? "dark" : "light");
    document.documentElement.setAttribute("data-theme", effective);
    if (effective !== postedTheme) {
      postedTheme = effective;
      // Answered by the window process itself, with no reply.
      tellWindow("__theme", effective);
    }
  }

  function titleCutList(list) {
    var chosen = list.options[list.selectedIndex];
    var text = chosen ? chosen.text : "";
    var whole = list.cloneNode(false);
    whole.removeAttribute("id");
    whole.setAttribute("aria-hidden", "true");
    whole.style.cssText = "position: fixed; visibility: hidden; width: max-content; max-width: none;";
    whole.appendChild(el("option", "", text));
    list.parentNode.appendChild(whole);
    var cut = whole.offsetWidth > list.offsetWidth;
    whole.remove();
    if (cut) {
      list.title = text;
    } else {
      list.removeAttribute("title");
    }
  }

  // Height
  //
  // The window grows to fit the page. When the page or the sidebar is taller
  // than its area, the height the window's inside needs goes to the window
  // process, which makes the window taller: never smaller, to the height of
  // the screen at most, and no more once the user has sized the window.

  var fitTimer = 0;

  function postHeight() {
    fitTimer = 0;
    if (document.visibilityState !== "visible") {
      return;
    }
    var over = Math.max(main.scrollHeight - main.clientHeight, nav.scrollHeight - nav.clientHeight);
    if (over <= 0) {
      return;
    }
    nextId += 1;
    // Answered by the window process itself, with no reply.
    post({ id: nextId, call: "__height", args: Math.ceil(window.innerHeight + over) });
  }

  // fitSoon measures once the page has been still for a moment.
  function fitSoon() {
    if (fitTimer) {
      clearTimeout(fitTimer);
    }
    fitTimer = setTimeout(postHeight, 100);
  }

  var fitWatch = view && typeof ResizeObserver === "function" ? new ResizeObserver(fitSoon) : null;

  // watchHeight follows the size of the page as it is now: the two areas
  // (the window changed) and each part of the page (the content changed).
  function watchHeight() {
    if (!fitWatch) {
      return;
    }
    fitWatch.disconnect();
    fitWatch.observe(main);
    fitWatch.observe(nav);
    Array.prototype.forEach.call(main.children, function (c) {
      fitWatch.observe(c);
    });
    fitSoon();
  }

  // Helpers

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) {
      n.className = cls;
    }
    if (text !== undefined && text !== null) {
      n.textContent = String(text);
    }
    return n;
  }

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // capital starts a line of Commander's with a capital letter: Go writes
  // its errors in lower case, and the phase names are lower case too. A
  // line that starts with the name a user gave a device ("keys not
  // connected") keeps the name as it was typed. The pages get it as
  // api.capital.
  function capital(s) {
    if (!s || startsWithGivenName(s)) {
      return s;
    }
    return capitalFirst(s);
  }

  // startsWithGivenName says whether s starts with the whole name a user
  // gave one of the devices: the name, then the end of the line or a
  // character that is no letter or digit ("Key" does not start "Keys").
  function startsWithGivenName(s) {
    var mods = app.state && Array.isArray(app.state.modules) ? app.state.modules : [];
    var ids = ["kb7"].concat(mods.map(function (m) {
      return m && typeof m === "object" ? str(m.id) : "";
    }));
    return ids.some(function (id) {
      if (!id) {
        return false;
      }
      var n = naming(id);
      return n.given && s.indexOf(n.name) === 0 && !/[\p{L}\p{N}]/u.test(s.charAt(n.name.length));
    });
  }

  // profiles are the KB7 profiles by slot, as the keyboard has them.
  function profiles() {
    var list = app.state && Array.isArray(app.state.profiles) ? app.state.profiles : [];
    return list.slice().sort(function (a, b) {
      return a.number - b.number;
    });
  }

  function games() {
    return app.state && Array.isArray(app.state.games) ? app.state.games : [];
  }

  function keyboard() {
    return (app.state && app.state.keyboard) || { connected: false, profile: -1 };
  }

  // device is the entry of the state's devices with this id, or null.
  function device(id) {
    var list = app.state && Array.isArray(app.state.devices) ? app.state.devices : [];
    for (var i = 0; i < list.length; i++) {
      if (list[i] && list[i].id === id) {
        return list[i];
      }
    }
    return null;
  }

  // listed: the device with this id has an item in the sidebar, because
  // Commander reaches it now or knows it from before. A device whose
  // module is switched off is not in the state's devices at all.
  function listed(id) {
    var d = device(id);
    return !!d && (!!d.known || !!d.connected);
  }

  function refusedLines(id) {
    var d = device(id);
    return d && !d.held && Array.isArray(d.refused) ? d.refused : [];
  }

  function unanswered(id) {
    return refusedLines(id).length > 0 && device(id).unanswered === true;
  }

  function mouseListed() {
    return listed("g703");
  }

  // moduleOf is the device module with this id from the state, or null:
  // the device is not a module yet, or not built in.
  function moduleOf(id) {
    var list = app.state && Array.isArray(app.state.modules) ? app.state.modules : [];
    for (var i = 0; i < list.length; i++) {
      if (list[i] && list[i].id === id) {
        return list[i];
      }
    }
    return null;
  }

  // moduleDevices are the devices of the sidebar that are modules and
  // listed, in the state's order: the G703, then the DisplayPad. The KB7 is
  // a module too, but its item and its page are made by hand, so it is not
  // among them.
  function moduleDevices() {
    var list = app.state && Array.isArray(app.state.devices) ? app.state.devices : [];
    return list.filter(function (d) {
      return d && str(d.id) !== "kb7" && moduleOf(str(d.id)) && listed(str(d.id));
    });
  }

  // homePage is the page the window opens on, and falls back to when the
  // page it was on cannot show: the KB7's while the sidebar lists it, else
  // the first device module's, else Settings, where the devices are
  // switched on.
  function homePage() {
    if (listed("kb7")) {
      return "kb7";
    }
    var list = moduleDevices();
    return list.length > 0 ? str(list[0].id) : "settings";
  }

  // everyDeviceOff: Commander has device modules and each is switched off.
  function everyDeviceOff() {
    var list = app.state && Array.isArray(app.state.modules) ? app.state.modules : [];
    return list.length > 0 && list.every(function (m) {
      return !(m && m.on);
    });
  }

  // activeGameId is the id of the game profile that is active now, as the
  // device pages name them: a game's id, or "desktop".
  function activeGameId() {
    var i = activeGame();
    return i >= 0 ? str(games()[i].id) : "desktop";
  }

  // atRest: Commander leaves the KB7 alone now, so a save puts nothing on it.
  function atRest() {
    return !!keyboard().rest;
  }

  // How long the buttons of a request that Commander took stay busy when
  // no state shows what became of it: Commander drops a request that no
  // longer applies without a word.
  var SETTLE_MS = 15000;

  // mark notes what the state says now. It is taken when a request is
  // made, to tell later whether the state has moved since.
  function mark() {
    var kb = keyboard();
    return {
      phase: str(app.state && app.state.phase),
      changed: !!kb.changed,
      rest: !!kb.rest,
      error: str(app.state && app.state.error)
    };
  }

  // moved says whether the state shows, against the mark m, that Commander
  // came to the request made then: it works on the keyboard or stopped
  // using it, the notice or the rest flag changed, or an error arrived.
  // Until then the buttons that made the request stay busy, so that it is
  // not sent twice in the time between Commander's answer and its work.
  function moved(m) {
    var now = mark();
    return now.phase === "applying" ||
      (now.phase === "resting" && m.phase !== "resting") ||
      now.changed !== m.changed ||
      now.rest !== m.rest ||
      (now.error !== "" && now.error !== m.error);
  }

  // profileLabel is the name of the KB7 profile with this number, or
  // "Profile N" by its slot.
  function profileLabel(n) {
    var list = profiles();
    for (var i = 0; i < list.length; i++) {
      if (list[i].number === n && str(list[i].name)) {
        return list[i].name;
      }
    }
    return "Profile " + (n + 1);
  }

  function gameName(g) {
    return str(g.name) || str(g.program) || "Game profile";
  }

  // buttonTargets are the devices a button can be copied or moved to, with
  // their game profiles, for the button editors: the KB7's profiles as its
  // row above the grid names them, and Desktop and the game profiles of
  // each device module with buttons that the sidebar lists.
  function buttonTargets() {
    var st = app.state || {};
    var out = [];
    if (listed("kb7") && !str(st.loadError) && profiles().length > 0) {
      out.push({
        id: "kb7", name: deviceName("kb7"), profiles: profiles().map(function (p) {
          return { id: p.number, name: profileLabel(p.number) };
        })
      });
    }
    var desk = st.desktop || {};
    moduleDevices().forEach(function (d) {
      if (!moduleOf(str(d.id)).buttons) {
        return;
      }
      out.push({
        id: str(d.id), name: deviceName(str(d.id)), profiles: [{ id: "desktop", name: str(desk.name) || "Desktop" }].concat(games().map(function (g) {
          return { id: str(g.id), name: gameName(g) };
        }))
      });
    });
    return out;
  }

  // follower is what the state says of the active game profile: the device
  // that follows the game profiles now and the game profile's name ("" for
  // Desktop), or null while no device follows. Commander picks the device;
  // the window does not.
  function follower() {
    var a = app.state && app.state.activeGame;
    return a && typeof a === "object" ? a : null;
  }

  // gameProfileNames are the names of the game profiles as the sidebar
  // lists them, Desktop first, for the "Switch game profile" step.
  function gameProfileNames() {
    var st = app.state || {};
    var desk = st.desktop || {};
    var names = [str(desk.name) || "Desktop"];
    games().forEach(function (g) {
      if (str(g.name)) {
        names.push(str(g.name));
      }
    });
    return names;
  }

  // activeGame is the index of the game profile that is active now, as
  // Commander reports it (the game started last, whatever a device does
  // with it), or -1 for Desktop and while no device follows.
  function activeGame() {
    var f = follower();
    var name = f ? str(f.name) : "";
    if (!name) {
      return -1;
    }
    var list = games();
    for (var i = 0; i < list.length; i++) {
      if (str(list[i].name) === name) {
        return i;
      }
    }
    return -1;
  }

  // sentences joins a lead and the reason it failed as two sentences: the
  // lead with a full stop, then the reason with its first letter capitalized
  // and one full stop. A closing ":", ";" or "," of the reason is dropped. Only
  // a first word made of lowercase letters is capitalized, so a name, a path,
  // an identifier, a number or a quote at the start keeps its case, and so
  // does the name a user gave a device ("keys is not available"). The pages
  // get it as api.sentences. It is the rule of sentence.Join in Go, whose
  // reasons never carry a device's name.
  function sentences(lead, reason) {
    var a = String(lead).trim();
    if (!/[.!?]$/.test(a)) {
      a += ".";
    }
    var b = String(reason).trim().replace(/[:;,]+$/, "").trim();
    if (!b) {
      return a;
    }
    if (/^\p{Ll}+$/u.test(b.split(/\s+/)[0].replace(/[:,]$/, ""))) {
      b = capital(b);
    }
    if (!/[.!?]$/.test(b)) {
      b += ".";
    }
    return a + " " + b;
  }

  // oneSentence makes s one sentence exactly as the notifications do
  // (sentence.One in Go): a closing ":", ";" or "," is dropped, a first word
  // made of lowercase letters only gets a capital, and a full stop ends it
  // unless it ends in ".", "!" or "?" already. An empty s stays empty.
  function oneSentence(s) {
    var b = String(s).trim().replace(/[:;,]+$/, "").trim();
    if (!b) {
      return "";
    }
    if (/^\p{Ll}+$/u.test(b.split(/\s/)[0].replace(/[:,]+$/, ""))) {
      b = capitalFirst(b);
    }
    return /[.!?]$/.test(b) ? b : b + ".";
  }

  // plainError turns an error from Commander into words for the user: the
  // call names in front ("saveSettings: ") go, a plain lead comes first, as
  // a sentence, and the reason follows as another.
  function plainError(lead, err) {
    return sentences(lead, plainText(err));
  }

  // plainText is an error from Commander without the call names in front.
  function plainText(err) {
    return String(err && err.message ? err.message : err).replace(/^([A-Za-z_]+: )+/, "");
  }

  // A device's name in a text (docs/UI-TEXT.md, "A device's name in a
  // text"), the same rule as module.DeviceName in Go. The product's name
  // keeps its article: "The KB7 isn't responding.", "Saved to the KB7.",
  // "the KB7's screen". A name the user gave stands bare, exactly as typed,
  // inside a sentence: "Saved to my board.", "my board's screen". At the
  // start of a sentence its first letter is made a capital: "My board
  // isn't responding.". Every text that names a device takes the name from these, by
  // the device's id; the pages get them as api.names.

  // naming is the device's name and whether the user gave it: from the
  // modules, which a rename's answer brings up to date at once, else from
  // the sidebar's devices. A device the state has in neither shows nowhere,
  // so its id stands in.
  function naming(id) {
    var d = moduleOf(id) || device(id);
    if (d && str(d.name)) {
      return { name: str(d.name), given: d.renamed === true };
    }
    return { name: str(id), given: false };
  }

  // deviceName is the name alone, for a heading or a label without an
  // article: "KB7", "KB7 not responding", "My board not responding".
  function deviceName(id) {
    return naming(id).name;
  }

  // deviceInSentence is the name inside a sentence: "the KB7", "My board".
  function deviceInSentence(id) {
    var n = naming(id);
    return n.given ? n.name : "the " + n.name;
  }

  // deviceAtStart is the name at the start of a sentence: "The KB7", "My
  // board". A given name gets a capital first letter; the rest stays as
  // typed, and so does the name everywhere else.
  function deviceAtStart(id) {
    var n = naming(id);
    return n.given ? capitalFirst(n.name) : "The " + n.name;
  }

  // capitalFirst upper-cases the first code point of s and nothing else. A
  // first code point that is not a lowercase letter (a capital, a digit, a
  // symbol, an emoji) leaves s unchanged.
  function capitalFirst(s) {
    if (s === "") {
      return s;
    }
    var first = String.fromCodePoint(s.codePointAt(0));
    var up = first.toUpperCase();
    if (up === first || Array.from(up).length !== 1) {
      return s;
    }
    return up + s.slice(first.length);
  }

  // devicePossessive is the name owning something inside a sentence: "the
  // KB7's", "My board's". Always "'s", also after an s.
  function devicePossessive(id) {
    return deviceInSentence(id) + "'s";
  }

  // devicePossessiveAtStart is devicePossessive at the start of a sentence:
  // "The KB7's", "My board's".
  function devicePossessiveAtStart(id) {
    return deviceAtStart(id) + "'s";
  }

  // NAMES are the functions above, as the pages get them.
  var NAMES = {
    bare: deviceName,
    inSentence: deviceInSentence,
    atStart: deviceAtStart,
    possessive: devicePossessive,
    possessiveAtStart: devicePossessiveAtStart
  };

  // leads are the words in front of an error, per control.
  var leads = {
    startWithWindows: "Could not save",
    checkUpdates: "Could not save",
    sideStatusText: "Could not save",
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

  function setNote(key, text, error) {
    app.notes[key] = { text: text, error: !!error };
  }

  // noteEls keeps one live line per control across redraws, so a screen
  // reader hears it when its text changes; syncNotes sets the texts.
  var noteEls = {};

  function noteLine(key) {
    if (!noteEls[key]) {
      var p = el("p", "note");
      p.setAttribute("aria-live", "polite");
      noteEls[key] = p;
    }
    return noteEls[key];
  }

  function syncNotes() {
    Object.keys(noteEls).forEach(function (key) {
      var p = noteEls[key];
      var n = app.notes[key];
      var text = n ? n.text : "";
      p.classList.toggle("error", !!(n && n.error));
      if (p.textContent !== text) {
        p.textContent = text;
      }
    });
  }

  // run starts a call for the control key: busy until it answers, then the
  // answer goes to done, an error to the line under the control.
  function run(key, name, args, done) {
    if (app.busy[key]) {
      return;
    }
    app.busy[key] = true;
    delete app.notes[key];
    render();
    call(name, args).then(function (result) {
      app.busy[key] = false;
      done(result);
      render();
    }, function (err) {
      app.busy[key] = false;
      setNote(key, plainError(leads[key] || "Something went wrong", err), true);
      render();
    });
  }

  function button(key, cls, label, busyLabel, onClick) {
    var b = el("button", cls, app.busy[key] ? busyLabel : label);
    b.type = "button";
    b.setAttribute("data-key", key);
    if (app.busy[key]) {
      b.setAttribute("aria-busy", "true");
      b.setAttribute("aria-disabled", "true");
    }
    b.addEventListener("click", function () {
      if (!app.busy[key]) {
        onClick();
      }
    });
    return b;
  }

  // Progress
  //
  // While Commander works on the keyboard, the state says how far it is:
  // the line to show, and for a stage that counts, how many of how many are
  // done. One piece draws that: the line and, under it, a bar. A stage
  // without a count gets a bar that only moves, and so does work that has
  // not said how far it is.

  // progress is what the state says about the work, or null: Commander is
  // not working on the keyboard, or the work has not said how far it is.
  function progress() {
    var st = app.state;
    var p = st && st.phase === "applying" ? st.progress : null;
    return p && typeof p === "object" && str(p.text) ? p : null;
  }

  // withoutProgress is the state as text, without what only tells how far
  // the work is. Two states that are the same in it differ in nothing a
  // page has to read again.
  function withoutProgress(st) {
    var rest = {};
    Object.keys(st).forEach(function (k) {
      if (k !== "progress" && k !== "status") {
        rest[k] = st[k];
      }
    });
    return JSON.stringify(rest);
  }

  // progressLine makes the line with its bar. idle is the line while
  // Commander works on the keyboard without saying how far it is. draw
  // takes what the state says now.
  function progressLine(idle) {
    var box = el("div", "progress");
    var text = el("p", "progress-text");
    text.id = "progress-text";
    text.setAttribute("aria-live", "polite");
    var bar = el("div", "progress-bar indeterminate");
    bar.setAttribute("role", "progressbar");
    bar.setAttribute("aria-labelledby", text.id);
    var fill = el("div", "progress-fill");
    bar.appendChild(fill);
    box.appendChild(text);
    box.appendChild(bar);
    var line = {
      node: box,
      text: text,
      draw: function () {
        var p = progress();
        var label = p ? p.text : str(idle);
        // Only a real change, so the line is not announced on every redraw.
        if (text.textContent !== label) {
          text.textContent = label;
        }
        var total = p && typeof p.total === "number" && p.total > 0 ? p.total : 0;
        var done = p && typeof p.done === "number" ? Math.min(Math.max(p.done, 0), total) : 0;
        bar.classList.toggle("indeterminate", total === 0);
        if (total > 0) {
          bar.setAttribute("aria-valuemin", "0");
          bar.setAttribute("aria-valuemax", String(total));
          bar.setAttribute("aria-valuenow", String(done));
          fill.style.width = (100 * done / total) + "%";
        } else {
          bar.removeAttribute("aria-valuemin");
          bar.removeAttribute("aria-valuemax");
          bar.removeAttribute("aria-valuenow");
          fill.style.width = "";
        }
      }
    };
    line.draw();
    return line;
  }

  // The work dialog
  //
  // While Commander works on the keyboard the page could still be clicked,
  // and a click made then was carried out afterward, when the user no
  // longer expected it. So the window is held for as long as the work
  // lasts: a dialog comes over the page, which is dimmed and blurred behind
  // it, and shows how far the work is. Nothing behind it can be clicked or
  // reached with the keyboard. It has nothing to press and closes by
  // itself when the work is done, also when the work failed: the error
  // shows where it always does. It follows the state, so it comes for work
  // started from the tray menu as well. It also comes while the KB7 is away
  // because Commander reloaded its configuration, as a save does that the
  // keyboard takes without sending it anything. For the mouse, which has no loop
  // that reports, it shows while the mouse page's call that writes to the
  // mouse runs, with the line that says nothing about how far it is.
  //
  // One end is said in the dialog itself: a save to the KB7 that was asked
  // for and did not reach it (the state's saveFails grew). The dialog then
  // says so, with Try again and Close, and stays until one is chosen. Try
  // again asks for the save once more and the dialog waits again; Close lets
  // go of the window, also while the KB7 is still away after the save.
  // Commander writes the save by itself once the KB7 answers, and the KB7's
  // page says it is not there yet until then.

  // The texts of a save that did not reach the KB7. id is the device's id,
  // whose name the texts take from api.names' functions, why the middle
  // sentence: noAnswerText, or the plain error. No text names the device by
  // itself.
  function saveFailLead(id) {
    return "Could not save to " + deviceInSentence(id);
  }

  function saveFailText(id, why) {
    return saveFailLead(id) + ". " + why + " Your changes are kept in Commander and go to " + deviceInSentence(id) + " when it responds again.";
  }

  function unsupportedText(why) {
    return "Could not save. " + why;
  }

  function noAnswerText(id) {
    return deviceAtStart(id) + " isn't responding.";
  }

  function owedLine(id) {
    if (refusedLines(id).length && !unanswered(id)) {
      return "Not sent to " + deviceInSentence(id) + " yet.";
    }
    return "Not sent to " + deviceInSentence(id) + " yet. It goes there when " + deviceInSentence(id) + " responds again.";
  }

  function savedLaterText(id) {
    if (refusedLines(id).length) {
      return "Saved.";
    }
    return "Saved. It goes to " + deviceInSentence(id) + " when it is connected.";
  }

  var TRY_AGAIN = "Try again";
  var CLOSE = "Close";
  // replugHelp is what to do when the KB7 does not respond, one sentence
  // each: under the end of a save that did not reach it, and in the
  // sidebar's popover.
  function replugHelp(id) {
    return ["Close the menu on " + devicePossessive(id) + " screen.", "If that doesn't help, unplug " + deviceInSentence(id) + " and plug it back in."];
  }

  function refusedAdvice(id) {
    return unanswered(id) ? refusedLines(id).slice(1).join(" ") : "";
  }

  // What to do when the save did not reach the KB7, under the end's sentences:
  // Commander's advice to unplug the KB7 when its error is one that
  // unplugging solves or a part of the KB7 is missing, nothing when
  // Commander doesn't support its firmware or no KB7 or more than one is
  // connected (the reason says what to do then), else replugHelp.
  function saveFailAdvice() {
    var kb = keyboard();
    if (str(kb.unplug)) {
      return str(kb.unplug);
    }
    if (refusedLines("kb7").length) {
      return refusedAdvice("kb7");
    }
    return kb.notConnected === true ? "" : replugHelp("kb7").join(" ");
  }

  // workTitleText is the work dialog's title for the device with this id.
  function workTitleText(id) {
    return "Working on " + deviceInSentence(id);
  }

  var WORK_IDLE = "One moment";
  var WORK_NOTE = "Keep the keyboard plugged in. This closes by itself when it is done.";
  var WORK_NOTE_MOUSE = "Keep the mouse switched on. This closes by itself when it is done.";
  // The line at the top of every page while Commander does not respond,
  // and what follows it when the device of the work is known.
  var WORK_SILENT = "Commander isn't responding.";

  function workSilentText(id) {
    return id ? WORK_SILENT + " It was working on " + deviceInSentence(id) + "." : WORK_SILENT;
  }

  // Work that is over in an instant shows no dialog, and a dialog that
  // shows stays long enough to be seen: it never blinks.
  var WORK_SHOW_MS = 150;
  var WORK_MIN_MS = 400;
  // The dialog ends with the state that says the work is over. While the
  // work runs Commander sends a "work" event every 5 s; any message counts.
  // When none comes for WORK_SILENT_MS, the window asks Commander with the
  // alive call, and when that is not answered within WORK_ALIVE_MS, the
  // dialog lets go of the window and the line says Commander isn't
  // responding.
  var WORK_SILENT_MS = 20000;
  var WORK_ALIVE_MS = 5000;
  // A timer that ends this much later than it was set for ran in a window
  // that was hidden, throttled or asleep: what it measured says nothing, so
  // the check is made again.
  var WORK_LATE_MS = 2000;

  var work = {
    up: false, // the dialog shows
    shownAt: 0,
    showTimer: 0, // runs while the work has not lasted WORK_SHOW_MS yet
    hideTimer: 0, // runs while a dialog whose work is over is kept up
    silentTimer: 0, // runs from one message of Commander's to the next while the dialog is up
    waitFrom: 0, // when that wait began: the dialog came, or Commander was last heard
    aliveTimer: 0, // runs while the alive call waits for its answer
    aliveAt: 0, // when the alive call was made; 0 while none waits
    gaveUp: false, // Commander did not answer the alive call; any message of Commander's clears it
    back: null, // what had the focus when the dialog came
    backKey: "", // its data-key, to find it again when the page was redrawn
    failed: false, // it says that a save did not reach the KB7, until Try again or Close
    again: null, // a choice of the KB7 page's notice that failed (name, lead, why): Try again repeats it; null for a failed save
    fails: -1, // the state's saveFails as last seen; -1 before the first state
    retry: false, // Try again was chosen and the state does not show the work yet
    retryTimer: 0, // ends retry after SETTLE_MS when no state shows the work
    held: false, // Close was chosen while the KB7 is still away after the save
    mode: "" // what the dialog shows: "work" or "fail"
  };

  var workBox = el("dialog", "work");
  workBox.id = "work";
  // It has nothing to press, so the focus goes to the dialog itself.
  workBox.tabIndex = -1;
  var workTitle = el("h2", "work-title", "");
  workTitle.id = "work-title";
  var workLine = progressLine(WORK_IDLE);
  workBox.setAttribute("aria-labelledby", workTitle.id);
  workBox.setAttribute("aria-describedby", workLine.text.id);
  var workNote = el("p", "work-note", WORK_NOTE);
  // The end of a save that did not reach the KB7, with its two buttons.
  var workFail = el("p", "work-fail");
  workFail.id = "work-fail";
  workFail.hidden = true;
  var workAdvice = el("p", "work-note", "");
  workAdvice.id = "work-advice";
  workAdvice.hidden = true;
  var workActs = el("div", "row work-acts");
  workActs.hidden = true;
  var workTry = el("button", "btn primary", TRY_AGAIN);
  workTry.type = "button";
  var workClose = el("button", "btn", CLOSE);
  workClose.type = "button";
  workActs.appendChild(workTry);
  workActs.appendChild(workClose);
  workBox.appendChild(workTitle);
  workBox.appendChild(workLine.node);
  workBox.appendChild(workNote);
  workBox.appendChild(workFail);
  workBox.appendChild(workAdvice);
  workBox.appendChild(workActs);
  // Escape asks a dialog to close. This one closes when the work is done.
  workBox.setAttribute("closedby", "none");
  workBox.addEventListener("cancel", function (e) {
    e.preventDefault();
  });
  workBox.addEventListener("keydown", function (e) {
    if (e.key === "Escape") {
      e.preventDefault();
      // The end of a failed save has a Close, which Escape chooses.
      if (work.failed) {
        closeFail();
      }
    }
  });
  workTry.addEventListener("click", tryAgain);
  workClose.addEventListener("click", closeFail);
  // Closed by anything but hideWork, it comes back.
  workBox.addEventListener("close", function () {
    if (work.up) {
      workBox.showModal();
      workBox.focus();
    }
  });
  document.body.appendChild(workBox);

  // The line that shows in the page while Commander does not respond. It is
  // made once, so it is announced when it comes.
  var workSilent = el("p", "note error worksilent");
  workSilent.setAttribute("aria-live", "polite");
  workSilent.hidden = true;

  function drawWorkSilent() {
    if (workSilent.textContent !== app.workSilent) {
      workSilent.textContent = app.workSilent;
    }
    workSilent.hidden = !app.workSilent;
  }

  // lostConnection says whether the error of a call means that the
  // connection to Commander is gone, as the window process words it.
  var LOST = ["not connected", "bridge: connection closed", "context canceled", "io: read/write on closed pipe"];

  function lostConnection(text) {
    return LOST.indexOf(text) >= 0;
  }

  // mouseWorking: a call of the mouse page that writes to the mouse runs.
  function mouseWorking() {
    return !!app.mouseWork;
  }

  // setMouseWork is how the mouse page says that its call starts or ends,
  // with the id of the device the call is for.
  function setMouseWork(on, id) {
    app.mouseWork = on ? str(id) : "";
    syncWork();
  }

  // answered: Commander answered a call, so it is there. The calls whose
  // names start with "__" are answered by the window itself.
  function answered(name) {
    if (str(name).indexOf("__") !== 0) {
      heard();
    }
  }

  // workDevice is the device of the oldest work that runs: from Commander's
  // last "work" event, else from the work the window knows of itself (the
  // mouse page's call, the KB7's work in the state); "" when none is known.
  // Only a device the state lists counts, as only that one has a name.
  function workDevice() {
    var list = Array.isArray(app.work) ? app.work : [];
    for (var i = 0; i < list.length; i++) {
      var id = list[i] && typeof list[i] === "object" ? str(list[i].device) : "";
      if (id && (moduleOf(id) || device(id))) {
        return id;
      }
    }
    if (mouseWorking()) {
      return app.mouseWork;
    }
    if (working() || reloading()) {
      return "kb7";
    }
    return "";
  }

  // reloading: the KB7 is away because Commander reloaded its
  // configuration, after a save here or for any other reason. Commander
  // says so only while the keyboard was in use before and until it is back,
  // has stopped answering, or did not come back in time; never at the
  // start, while the KB7 is unplugged or switched off, while Commander
  // leaves it alone, or while it is not listed.
  function reloading() {
    return !!app.state && app.state.reloading === true;
  }

  // wantWork: the dialog belongs over the page now.
  function wantWork() {
    return (working() || reloading() || mouseWorking()) && !work.gaveUp && !app.lost;
  }

  // drawWorkWho names the device worked on: the device of the mouse page's
  // call while it runs, else the KB7. Only a real change, so nothing is
  // announced twice.
  function drawWorkWho() {
    var mouse = mouseWorking();
    var title = workTitleText(mouse ? app.mouseWork : "kb7");
    var note = mouse ? WORK_NOTE_MOUSE : WORK_NOTE;
    if (workTitle.textContent !== title) {
      workTitle.textContent = title;
    }
    if (workNote.textContent !== note) {
      workNote.textContent = note;
    }
    drawWorkEnd();
  }

  // failWhy is the middle sentence of a failed save: the KB7 did not
  // answer, or the error as Commander gives it, in plain words.
  function failWhy() {
    var kb = keyboard();
    var why = capital(plainText(str(kb.saveError)).trim());
    if (kb.noAnswer || !why) {
      return noAnswerText("kb7");
    }
    return /[.!?]$/.test(why) ? why : why + ".";
  }

  // againText is the end of a choice of the KB7 page's notice that failed:
  // its sentence, then the reason as one sentence.
  function againText(a) {
    if (a.lines) {
      return a.lines.join("\n");
    }
    return a.lead() + ". " + oneSentence(plainText(a.why));
  }

  function againAdvice(a) {
    if (!a.retry && refusedLines("kb7").length) {
      return refusedAdvice("kb7");
    }
    return a.retry ? "" : replugHelp("kb7").join(" ");
  }

  // drawWorkEnd shows either the work or the end of a failed save, and
  // moves the focus when that changes while the dialog shows: to Try again
  // for a failed save, to the dialog when it waits again.
  function drawWorkEnd() {
    var fail = work.failed;
    workTitle.hidden = fail;
    workLine.node.hidden = fail;
    workNote.hidden = fail;
    workFail.hidden = !fail;
    workActs.hidden = !fail;
    var advice = fail ? (work.again ? againAdvice(work.again) : saveFailAdvice()) : "";
    workAdvice.hidden = !advice;
    if (fail) {
      var text = work.again ? againText(work.again) : keyboard().unsupported ? unsupportedText(failWhy()) : saveFailText("kb7", failWhy());
      if (workFail.textContent !== text) {
        workFail.textContent = text;
      }
      if (workAdvice.textContent !== advice) {
        workAdvice.textContent = advice;
      }
    }
    var describedBy = fail ? (advice ? workAdvice.id : "") : workLine.text.id;
    if (str(workBox.getAttribute("aria-describedby")) !== describedBy) {
      if (describedBy) {
        workBox.setAttribute("aria-describedby", describedBy);
      } else {
        workBox.removeAttribute("aria-describedby");
      }
    }
    var mode = fail ? "fail" : "work";
    if (mode === work.mode) {
      return;
    }
    work.mode = mode;
    workBox.setAttribute("aria-labelledby", fail ? workFail.id : workTitle.id);
    if (work.up && workBox.open) {
      (fail ? workTry : workBox).focus();
    }
  }

  // saveEnded looks at a state that just arrived: a save asked for that did
  // not reach the KB7 turns the dialog into its end, and the work of Try
  // again showing ends the wait for it. The first state only gives the count.
  function saveEnded() {
    var kb = keyboard();
    var n = typeof kb.saveFails === "number" ? kb.saveFails : 0;
    var grew = work.fails >= 0 && n > work.fails;
    work.fails = n;
    if (grew && kb.owed) {
      endRetry();
      work.held = false;
      work.again = null;
      work.failed = true;
      return;
    }
    if (work.retry && working()) {
      endRetry();
    }
  }

  function endRetry() {
    work.retry = false;
    stopTimer("retryTimer");
  }

  // tryAgain asks Commander for the save once more, as the tray's Save to
  // the KB7 does; the dialog waits for it as for any work.
  function tryAgain() {
    if (!work.failed) {
      return;
    }
    if (work.again) {
      // A choice of the notice: the same choice is made once more, and the
      // notice's buttons wait for it.
      var again = work.again;
      work.again = null;
      work.failed = false;
      syncWork();
      if (again.retry) {
        again.retry();
        return;
      }
      noticeChoice(again.name, again.lead);
      return;
    }
    work.failed = false;
    work.retry = true;
    stopTimer("retryTimer");
    work.retryTimer = setTimeout(function () {
      work.retryTimer = 0;
      work.retry = false;
      syncWork();
    }, SETTLE_MS);
    syncWork();
    call("saveToKB7", { device: "kb7" }).then(function (res) {
      if (!(res && res.ok) && work.retry) {
        // Nothing was asked: the save is still not on the KB7.
        endRetry();
        work.failed = true;
        syncWork();
      }
    }, function () {
      if (work.retry) {
        endRetry();
        work.failed = !app.lost;
        syncWork();
      }
    });
  }

  // closeFail lets go of the window. While the KB7 is still away after the
  // save the dialog does not come back for that; new work brings it.
  function closeFail() {
    if (!work.failed) {
      return;
    }
    work.failed = false;
    work.again = null;
    work.held = true;
    hideWork();
    syncWork();
  }

  // workWanted: the dialog belongs over the page now, for work, for the end
  // of a failed save or for Try again, and not for the KB7 being away after
  // a save whose end the user closed.
  function workWanted() {
    if (app.lost) {
      return false;
    }
    if (work.failed || work.retry) {
      return true;
    }
    return wantWork() && !(work.held && !working() && !mouseWorking());
  }

  function stopTimer(name) {
    if (work[name]) {
      clearTimeout(work[name]);
      work[name] = 0;
    }
  }

  // watchSilence starts the wait for the next message of Commander's anew.
  function watchSilence() {
    work.waitFrom = Date.now();
    waitSilence(WORK_SILENT_MS);
  }

  function waitSilence(ms) {
    stopTimer("silentTimer");
    work.silentTimer = setTimeout(silenceOver, ms);
  }

  // silenceOver: the wait's timer ended. It goes by the clock, not by the
  // timer, which a hidden or throttled window can run late: the window
  // waits on when the wait is not over yet, and otherwise asks Commander
  // first. It never decides from the timer alone.
  function silenceOver() {
    work.silentTimer = 0;
    var left = WORK_SILENT_MS - (Date.now() - work.waitFrom);
    if (left > 0) {
      waitSilence(left);
      return;
    }
    checkAlive();
  }

  // checkAlive makes the alive call, which reads nothing. Its answer, as any
  // message of Commander's, ends the check (heard); without one within
  // WORK_ALIVE_MS, aliveOver decides.
  function checkAlive() {
    if (work.aliveAt || work.gaveUp) {
      return;
    }
    work.aliveAt = Date.now();
    stopTimer("aliveTimer");
    work.aliveTimer = setTimeout(aliveOver, WORK_ALIVE_MS);
    call("alive").then(null, function () {});
  }

  // aliveOver: the alive call has no answer. When the timer ended much
  // later than it was set for, the window was hidden, throttled or asleep,
  // and the answer may not have been read yet: it asks again. Otherwise
  // Commander isn't responding: the dialog lets go of the window, the line
  // says so with the device of the work, and the sidebar's foot does too.
  function aliveOver() {
    work.aliveTimer = 0;
    var took = Date.now() - work.aliveAt;
    work.aliveAt = 0;
    if (took > WORK_ALIVE_MS + WORK_LATE_MS) {
      checkAlive();
      return;
    }
    work.gaveUp = true;
    app.workSilent = workSilentText(workDevice());
    drawWorkSilent();
    renderTop();
    syncWork();
  }

  // wakeCheck: the window shows again. When the wait ran out while it was
  // hidden, the check call goes out now rather than when a slowed timer
  // ends.
  function wakeCheck() {
    if (work.up && !work.gaveUp && !work.aliveAt && Date.now() - work.waitFrom >= WORK_SILENT_MS) {
      stopTimer("silentTimer");
      checkAlive();
    }
  }

  // heard: a message of Commander's arrived (an event or the answer to a
  // call), so it is there: the check ends, the line goes, the sidebar's
  // foot is itself again, and the wait for the next message starts anew.
  function heard() {
    app.lost = false;
    stopTimer("aliveTimer");
    work.aliveAt = 0;
    if (work.up) {
      watchSilence();
    }
    if (!work.gaveUp) {
      return;
    }
    work.gaveUp = false;
    app.workSilent = "";
    drawWorkSilent();
    renderTop();
    syncWork();
  }

  // focusable says whether the focus can go to n: it is in the page, not
  // disabled and not inside something hidden.
  function focusable(n) {
    return !!n && n !== document.body && typeof n.focus === "function" && n.isConnected && !n.disabled && !n.closest("[hidden]");
  }

  function showWork() {
    if (work.up) {
      return;
    }
    work.back = document.activeElement;
    work.backKey = work.back && work.back.getAttribute ? str(work.back.getAttribute("data-key")) : "";
    work.up = true;
    work.shownAt = Date.now();
    drawWorkWho();
    workLine.draw();
    workBox.showModal();
    if (work.failed) {
      workTry.focus();
    } else {
      workBox.focus();
    }
    watchSilence();
  }

  // hideWork closes the dialog and puts the focus back where it was: on the
  // same control, or the one that took its place in a redraw, else on the
  // selected tab.
  function hideWork() {
    if (!work.up) {
      return;
    }
    work.up = false;
    stopTimer("silentTimer");
    stopTimer("aliveTimer");
    work.aliveAt = 0;
    if (workBox.open) {
      workBox.close();
    }
    var to = work.back;
    var key = work.backKey;
    work.back = null;
    work.backKey = "";
    if (!focusable(to) && key) {
      to = document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
    }
    if (!focusable(to)) {
      to = document.getElementById("tab-" + app.tab);
    }
    if (!focusable(to)) {
      // A page with a tab row of its own, such as the G703's.
      to = main.querySelector('[role="tab"][aria-selected="true"]');
    }
    if (!focusable(to)) {
      to = nav.querySelector('[aria-current="page"]');
    }
    if (focusable(to)) {
      to.focus({ preventScroll: true });
    }
  }

  // syncWork brings the dialog in step with the state: after every state,
  // and when one of its timers ends.
  function syncWork() {
    if (work.held && !(wantWork() && !working() && !mouseWorking())) {
      // The KB7 is back, or new work began: the dialog follows it again.
      work.held = false;
    }
    if (workWanted()) {
      // The work goes on, or started again while the dialog was kept up.
      stopTimer("hideTimer");
      if (work.up) {
        drawWorkWho();
        workLine.draw();
      } else if (work.failed) {
        // The end of a failed save shows at once.
        stopTimer("showTimer");
        showWork();
      } else if (!work.showTimer) {
        work.showTimer = setTimeout(function () {
          work.showTimer = 0;
          if (workWanted()) {
            showWork();
          }
        }, WORK_SHOW_MS);
      }
      return;
    }
    stopTimer("showTimer");
    if (!work.up || work.hideTimer) {
      return;
    }
    var left = WORK_MIN_MS - (Date.now() - work.shownAt);
    if (left <= 0) {
      hideWork();
      return;
    }
    work.hideTimer = setTimeout(function () {
      work.hideTimer = 0;
      syncWork();
    }, left);
  }

  // Top strip

  // NO_COMMANDER is the sidebar's status while Commander does not answer.
  var NO_COMMANDER = "Commander not responding";

  function renderTop() {
    var st = app.state;
    var kb = keyboard();
    var cls = "dot";
    var text;
    if (work.gaveUp) {
      // Commander did not answer the window's check.
      cls += " bad";
      text = NO_COMMANDER;
    } else if (!st) {
      text = app.stateError ? NO_COMMANDER : "Connecting to Commander";
    } else if (!listed("kb7")) {
      // Without the KB7 in the window: the game profile alone, as the
      // device that follows reports it, and nothing while none does.
      var act = follower();
      text = "";
      if (act) {
        cls += " ok";
        text = str(act.name) || str((st.desktop || {}).name) || "Desktop";
      }
    } else {
      if (st.failed) {
        cls += " bad";
      } else if (kb.connected) {
        cls += " ok";
      }
      if (kb.rest && !st.failed) {
        // Commander leaves the keyboard alone: its own words ("KB7 on
        // default settings" or "KB7 not in use by Commander"), and no
        // green dot.
        cls = "dot";
        text = str(st.status);
      } else if (kb.connected && !st.failed) {
        // The game profile that is active: the game started last, else
        // Desktop.
        var desk = st.desktop || {};
        text = "Running \u00b7 " + (str(kb.game) || str(desk.name) || "Desktop");
      } else {
        text = capital(str(st.status));
      }
    }
    if (dot.className !== cls) {
      dot.className = cls;
    }
    // Only a real change, so the status is not announced on every redraw.
    if (statusText.textContent !== text) {
      statusText.textContent = text;
      statusText.title = text;
    }
  }

  // Sidebar
  //
  // Every row has one column before its name for a mark, so every name in
  // the sidebar starts on the same left edge. The devices put their mark in
  // it and "+ New" its plus; the other rows leave it empty. A row is one
  // line: a name that does not fit is cut, and its title has it whole.

  // markSlot is a row's place in that column.
  function markSlot() {
    var m = el("span", "nav-mark");
    m.setAttribute("aria-hidden", "true");
    return m;
  }

  function navItem(page, label, sub) {
    var b = el("button", "nav-item");
    b.type = "button";
    b.setAttribute("data-key", "nav:" + page);
    if (app.page === page) {
      b.setAttribute("aria-current", "page");
    }
    b.appendChild(markSlot());
    var l = el("span", "label", label);
    l.title = label;
    b.appendChild(l);
    if (sub) {
      var s = el("span", "sub", sub);
      s.title = sub;
      b.appendChild(s);
    }
    b.addEventListener("click", function () {
      if (app.page === page) {
        return;
      }
      var go = function () {
        app.page = page;
        main.scrollTop = 0;
        // Fetched anew on every visit: the tray menu and the automatic
        // check change them while the window is open.
        if (page === "settings") {
          loadSettings("settings");
          // Commander looks for plugins again: a folder added since shows.
          run("plugins", "plugins", undefined, function (res) {
            if (res && Array.isArray(res.plugins) && app.state) {
              app.state.plugins = res.plugins;
            }
          });
        } else if (page === "updates") {
          loadUpdate("updates");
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
    });
    return b;
  }

  // helpItem is the row Help, which is no page: a click makes the openHelp
  // call, and Commander opens its help address in the browser (for now the
  // chooser of a new issue on GitHub). The page shown stays as it is, and
  // the row is never the current one.
  function helpItem() {
    var b = el("button", "nav-item");
    b.type = "button";
    b.setAttribute("data-key", "nav:help");
    b.appendChild(markSlot());
    b.appendChild(el("span", "label", "Help"));
    b.addEventListener("click", function () {
      run("openHelp", "openHelp", undefined, function () {});
    });
    return b;
  }

  // The lines of the sidebar's Devices while it lists none, as approved in
  // docs/design/device-modules.md.
  var NO_DEVICES_ON = "No devices switched on. Switch one on in Settings.";
  var NO_DEVICES_FOUND = "No devices connected yet. A device shows here once it is connected.";

  // The device marks. One rule for every device, decided from the state's
  // fields and never from its words:
  //
  //   "ok"     a green dot: the device works. For the KB7 also while
  //            Commander writes to it; the work dialog shows how far.
  //   "off"    a hollow ring: the device is not in use or not connected.
  //   "alert"  a warning triangle: something is wrong and the user must
  //            act. It pulses three times when its state appears.
  //
  // The row says no words of its own, unless Settings has the status words
  // on (WORD below). Behind a ring or a triangle is the
  // explanation: the mark is a button of its own, beside the row's button,
  // and opens the sidebar's one popover. The dot is no button.
  // The first line of a popover names the device and its state:
  // "KB7 not responding", "My board error", "Desk mouse not connected".
  var NOT_RESPONDING = " not responding";
  var ERROR = " error";
  var NOT_CONNECTED = " not connected";
  var NOT_IN_USE = " not in use by Commander";
  var CONNECTED = "connected";

  // The status words a device's row shows after its name while Settings
  // has "Show device status as text in the sidebar" on: one fixed list for
  // every device, each picked with the mark from the same fields. A green
  // dot has no word.
  var WORD = {
    notResponding: "not responding",
    error: "error",
    waiting: "waiting",
    notConnected: "not connected",
    notInUse: "not in use",
    starting: "starting",
    stopped: "stopped"
  };

  function refusedMark(id) {
    var lines = refusedLines(id);
    if (!lines.length) {
      return null;
    }
    if (unanswered(id)) {
      return { kind: "alert", lines: [deviceName(id) + NOT_RESPONDING].concat(lines.slice(1)), word: WORD.notResponding };
    }
    return { kind: "alert", lines: [deviceName(id) + NOT_IN_USE].concat(lines), word: WORD.notInUse };
  }

  // kb7Mark is the KB7's mark from the state: its kind and, for a ring or a
  // triangle, the popover's lines, the first of which names the state, and
  // the row's status word.
  function kb7Mark() {
    var st = app.state || {};
    var kb = keyboard();
    var status = capital(str(st.status));
    // An error that unplugging the KB7 solves ends with Commander's advice
    // to do so, also while the loop runs.
    var unplug = str(kb.unplug);
    if (st.failed || unplug) {
      var reason = capital(str(st.error));
      var lines = reason ? [deviceName("kb7") + ERROR, reason] : [deviceName("kb7") + ERROR];
      return { kind: "alert", lines: unplug ? lines.concat([unplug]) : lines, word: WORD.error };
    }
    if (st.phase === "applying" || st.reloading) {
      return { kind: "ok" };
    }
    if (kb.rest) {
      // On default settings, on factory settings, not in use by Commander.
      return { kind: "off", lines: [status], word: WORD.notInUse };
    }
    if (st.phase === "running") {
      var refused = refusedMark("kb7");
      if (refused) {
        return refused;
      }
      if (kb.waiting === "replug") {
        return { kind: "alert", lines: [deviceName("kb7") + NOT_RESPONDING].concat(replugHelp("kb7")), word: WORD.notResponding };
      }
      if (kb.waiting === "keyboard") {
        return { kind: "off", lines: [status], word: WORD.notConnected };
      }
      if (str(kb.waiting)) {
        // Another program has the KB7: Swarm II, or the one named.
        return { kind: "alert", lines: [status], word: WORD.waiting };
      }
      if (kb.connected) {
        return { kind: "ok" };
      }
    }
    // Stopped; a rest Commander has not yet named; else Starting.
    if (st.phase === "stopped") {
      return { kind: "off", lines: [status], word: WORD.stopped };
    }
    if (st.phase === "resting") {
      return { kind: "off", lines: [status], word: WORD.notInUse };
    }
    return { kind: "off", lines: [status], word: WORD.starting };
  }

  function notConnectedText(id) {
    return deviceName(id) + NOT_CONNECTED;
  }

  // moduleMark is a device module's mark: connected or not, with the name
  // the sidebar shows. A device another program holds (the entry's "held")
  // is a triangle with the lines its page registered in window.CommanderHeld.
  function moduleMark(d) {
    if (d.connected) {
      return { kind: "ok" };
    }
    var held = d.held && window.CommanderHeld ? window.CommanderHeld[str(d.id)] : null;
    if (typeof held === "function") {
      held = held(NAMES);
    }
    if (held && held.length) {
      return { kind: "alert", lines: held, word: WORD.waiting };
    }
    var refused = refusedMark(str(d.id));
    if (refused) {
      return refused;
    }
    return { kind: "off", lines: [notConnectedText(str(d.id))], word: WORD.notConnected };
  }

  // showWords: Settings has "Show device status as text in the sidebar" on.
  function showWords() {
    return !!(app.settings && app.settings.sideStatusText === true);
  }

  var SVG_NS = "http://www.w3.org/2000/svg";

  function svgEl(tag, attrs) {
    var n = document.createElementNS(SVG_NS, tag);
    Object.keys(attrs).forEach(function (k) {
      n.setAttribute(k, attrs[k]);
    });
    return n;
  }

  function markSvg() {
    return svgEl("svg", { viewBox: "0 0 16 16", width: "16", height: "16", "aria-hidden": "true", focusable: "false" });
  }

  // The plus of "+ New", in the column.
  function plusMark() {
    var s = markSvg();
    s.appendChild(svgEl("path", { d: "M8 3.5v9M3.5 8h9", fill: "none", stroke: "currentColor", "stroke-width": "1.5", "stroke-linecap": "round" }));
    return s;
  }

  // The warning triangle with its exclamation mark cut out, so the row's
  // own background shows through it on every row and in both themes. The
  // cut has an id per device: one triangle per row.
  function triangleMark(page) {
    var id = "nav-cut-" + page.replace(/[^a-z0-9]/gi, "");
    var s = markSvg();
    var mask = svgEl("mask", { id: id, maskUnits: "userSpaceOnUse", x: "0", y: "0", width: "16", height: "16" });
    mask.appendChild(svgEl("rect", { x: "0", y: "0", width: "16", height: "16", fill: "#fff" }));
    mask.appendChild(svgEl("rect", { x: "7.05", y: "5.2", width: "1.9", height: "4.9", rx: "0.95", fill: "#000" }));
    mask.appendChild(svgEl("circle", { cx: "8", cy: "12.15", r: "1.1", fill: "#000" }));
    s.appendChild(mask);
    s.appendChild(svgEl("path", { "class": "sign", d: "M8 2.1 L14.6 13.9 H1.4 Z", fill: "currentColor", stroke: "currentColor", "stroke-width": "1.6", "stroke-linejoin": "round", mask: "url(#" + id + ")" }));
    return s;
  }

  // Since when each device shows its triangle, by the state it names: the
  // pulses run from then, so a redraw of the sidebar goes on where they are
  // instead of starting them again.
  var PULSE_MS = 3 * 1600;
  var alertSince = {};

  // deviceRow is a device's row: one button with its mark and its name.
  // The mark is part of the row, as every row's column is: clicking it is
  // clicking the row. The state's words follow the name for a screen
  // reader. With the status words on, the mark's word follows the name,
  // muted and hidden from a screen reader, which hears the state once, as
  // without the words.
  function deviceRow(page, name, mark) {
    var item = navItem(page, name, "");
    var slot = item.firstChild;
    if (mark.word && showWords()) {
      var word = el("span", "sub", mark.word);
      word.title = mark.word;
      word.setAttribute("aria-hidden", "true");
      item.appendChild(word);
    }
    if (mark.kind === "ok") {
      delete alertSince[page];
      slot.appendChild(el("span", "pip"));
      slot.classList.add("ok");
      item.appendChild(el("span", "sr-only", " " + CONNECTED));
      return item;
    }
    slot.classList.add(mark.kind);
    if (mark.kind === "alert") {
      slot.appendChild(triangleMark(page));
      var seen = alertSince[page];
      if (!seen || seen.label !== mark.lines[0]) {
        seen = alertSince[page] = { label: mark.lines[0], at: Date.now() };
      }
      var gone = Date.now() - seen.at;
      if (gone < PULSE_MS) {
        slot.classList.add("pulse");
        slot.style.setProperty("--pulse-at", "-" + gone + "ms");
      }
    } else {
      delete alertSince[page];
      slot.appendChild(el("span", "pip ring"));
    }
    var said = el("span", "sr-only", spoken(name, mark.lines[0]));
    item.appendChild(said);
    markTip(item, slot, said, name, mark.lines);
    return item;
  }

  // spoken is what follows the row's name for a screen reader: the state,
  // without the device's name when the line starts with it ("not
  // responding" after "KB7"), else the whole line ("Stopped").
  function spoken(name, line) {
    if (line.indexOf(name + " ") === 0) {
      return " " + line.slice(name.length + 1);
    }
    return " " + line;
  }

  // The popover: one element for the whole window. It shows for the row
  // whose mark the pointer is over, else for the row the keyboard brought
  // the focus to, unless Escape dismissed it there; never because of a
  // click. It stands to the right of the sidebar over the page, centered
  // on the row.
  var tip = el("div", "nav-tip");
  tip.id = "nav-tip";
  tip.setAttribute("role", "tooltip");
  tip.hidden = true;
  document.body.appendChild(tip);
  var tipKey = ""; // the row the popover shows for
  var hoverKey = ""; // the row whose mark the pointer opened it for
  var kbKey = ""; // the row the keyboard brought the focus to
  var dismissed = ""; // the row whose popover Escape closed, until it loses the focus
  var refocusKey = ""; // the row a redraw of the sidebar gives the focus back to
  var redrawing = false;
  var tipTimer = 0;

  function rowOf(key) {
    return key ? nav.querySelector('[data-key="' + key + '"]') : null;
  }

  // syncTip shows the popover for the row that should have it now, with
  // that row's lines, or closes it. It never cancels a pending close.
  function syncTip() {
    // Escape's dismissal lasts while its row has the focus, or gets it back
    // from a redraw.
    if (dismissed && refocusKey !== dismissed && document.activeElement !== rowOf(dismissed)) {
      dismissed = "";
    }
    if (hoverKey) {
      var h = rowOf(hoverKey);
      if (h && h.tipLines) {
        showTip(h);
        return;
      }
      hoverKey = "";
    }
    var k = kbKey && kbKey !== dismissed ? rowOf(kbKey) : null;
    if (k && k.tipLines && document.activeElement === k) {
      showTip(k);
      return;
    }
    hideTip();
  }

  // closeLater ends what the pointer opened, after a moment in which the
  // pointer can move onto the popover.
  function closeLater() {
    if (!hoverKey || tipTimer) {
      return;
    }
    tipTimer = setTimeout(function () {
      tipTimer = 0;
      hoverKey = "";
      syncTip();
    }, 300);
  }

  function keepOpen() {
    clearTimeout(tipTimer);
    tipTimer = 0;
  }

  // markTip makes the row open the popover with its lines, which a redraw
  // of the status alone may change (drawNavStatus).
  function markTip(row, slot, said, name, lines) {
    row.tipLines = lines;
    row.tipSaid = said;
    row.tipName = name;
    var key = row.getAttribute("data-key");
    row.addEventListener("focus", function () {
      if (refocusKey === key) {
        // The redraw gives the focus back: it stays as it was.
        refocusKey = "";
      } else {
        kbKey = row.matches(":focus-visible") ? key : "";
      }
      syncTip();
    });
    row.addEventListener("blur", function () {
      if (redrawing || !row.isConnected) {
        return;
      }
      if (kbKey === key) {
        kbKey = "";
      }
      if (dismissed === key) {
        dismissed = "";
      }
      syncTip();
    });
    row.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && !tip.hidden) {
        e.preventDefault();
        e.stopPropagation();
        dismissTip();
      }
    });
    slot.addEventListener("mouseenter", function () {
      keepOpen();
      hoverKey = key;
      syncTip();
    });
    slot.addEventListener("mouseleave", function () {
      if (hoverKey === key) {
        closeLater();
      }
    });
  }

  // dismissTip is Escape: the popover closes, and when it was the keyboard's
  // row's, that row keeps it closed until it loses the focus.
  function dismissTip() {
    keepOpen();
    if (kbKey && tipKey === kbKey) {
      // The popover closed was the keyboard's row's.
      dismissed = kbKey;
    }
    hoverKey = "";
    syncTip();
  }

  function showTip(row) {
    var lines = row.tipLines;
    var was = rowOf(tipKey);
    if (was && was !== row) {
      was.removeAttribute("aria-describedby");
    }
    var kids = [el("strong", "", lines[0])];
    lines.slice(1).forEach(function (l) {
      kids.push(el("span", "", l));
    });
    tip.replaceChildren.apply(tip, kids);
    tipKey = row.getAttribute("data-key");
    row.setAttribute("aria-describedby", tip.id);
    tip.hidden = false;
    placeTip(row);
  }

  // placeTip puts the popover beside the sidebar, never over it, with its
  // middle on the row's where the window has the room.
  function placeTip(row) {
    var side = document.querySelector(".side").getBoundingClientRect();
    var box = row.getBoundingClientRect();
    var left = side.right + 12;
    tip.style.left = left + "px";
    tip.style.maxWidth = Math.max(160, Math.min(380, window.innerWidth - left - 12)) + "px";
    var h = tip.offsetHeight;
    var mid = box.top + box.height / 2;
    var top = Math.max(8, Math.min(mid - h / 2, window.innerHeight - h - 8));
    tip.style.top = top + "px";
    tip.style.setProperty("--tip-y", (mid - top) + "px");
  }

  function hideTip() {
    var row = rowOf(tipKey);
    if (row) {
      row.removeAttribute("aria-describedby");
    }
    tipKey = "";
    tip.hidden = true;
  }

  tip.addEventListener("mouseenter", function () {
    if (hoverKey) {
      keepOpen();
    }
  });
  tip.addEventListener("mouseleave", closeLater);
  // A redraw puts a new mark under a pointer that has not moved, which
  // then may not hear the pointer leave: the pointer's moves say it.
  document.addEventListener("mousemove", function (e) {
    if (!hoverKey || tipTimer) {
      return;
    }
    var t = e.target;
    var over = t && t.closest && t.closest(".nav-mark");
    var row = over && over.parentNode;
    if (tip.contains(t) || (row && row.getAttribute && row.getAttribute("data-key") === hoverKey)) {
      return;
    }
    closeLater();
  });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && !tip.hidden) {
      dismissTip();
    }
  });
  nav.addEventListener("scroll", function () {
    var row = rowOf(tipKey);
    if (row && !tip.hidden) {
      placeTip(row);
    }
  });
  window.addEventListener("resize", function () {
    var row = rowOf(tipKey);
    if (row && !tip.hidden) {
      placeTip(row);
    }
  });

  // replaceNav makes the sidebar anew. The row with the focus is given it
  // back by render: that is no blur and no new focus for the popover.
  function replaceNav(kids) {
    var had = document.activeElement;
    refocusKey = had && nav.contains(had) ? had.getAttribute("data-key") || "" : "";
    redrawing = true;
    nav.replaceChildren.apply(nav, kids);
    redrawing = false;
    if (refocusKey) {
      setTimeout(function () {
        // The row did not come back: its focus is gone.
        refocusKey = "";
        var row = rowOf(kbKey);
        if (kbKey && document.activeElement !== row) {
          kbKey = "";
        }
        syncTip();
      }, 0);
    }
    syncTip();
  }

  function renderNav() {
    var st = app.state || {};
    var kids = [];
    kids.push(el("h2", "", "Game profiles"));
    var desk = st.desktop || {};
    var active = activeGame();
    var onDesktop = !!follower() && active < 0;
    kids.push(profileRow("desktop", str(desk.name) || "Desktop", onDesktop));
    games().forEach(function (g, i) {
      kids.push(profileRow("game:" + str(g.id), gameName(g), i === active));
    });
    kids.push(iconRow(navItem("new", "New", ""), plusMark()));

    kids.push(el("h2", "", "Devices"));
    var others = moduleDevices();
    // The KB7 only while it is switched on and Commander knows it.
    if (listed("kb7")) {
      kids.push(deviceRow("kb7", deviceName("kb7"), kb7Mark()));
    } else if (app.state && others.length === 0) {
      kids.push(el("p", "nav-note", everyDeviceOff() ? NO_DEVICES_ON : NO_DEVICES_FOUND));
    }
    // The device modules that are on, the G703 first: their name comes
    // with the state.
    others.forEach(function (d) {
      kids.push(deviceRow(str(d.id), deviceName(str(d.id)), moduleMark(d)));
    });

    kids.push(el("h2", "", "Commander"));
    kids.push(iconRow(navItem("settings", "Settings", ""), gearMark()));
    kids.push(iconRow(navItem("updates", "Updates", ""), updatesMark(updateOffered())));
    kids.push(iconRow(helpItem(), helpMark()));
    kids.push(noteLine("openHelp"));
    replaceNav(kids);
    renderFoot();
  }

  // drawNavStatus brings the KB7's popover and the state's words in its row
  // up to date where they are Commander's status, without making the
  // sidebar anew: for a state that only tells how far the work on the
  // keyboard is. The kind of mark comes from fields such a state does not
  // change.
  function drawNavStatus() {
    var row = nav.querySelector('[data-key="nav:kb7"]');
    if (!row || !row.tipLines) {
      return;
    }
    var mark = kb7Mark();
    if (!mark.lines || mark.lines.join("\n") === row.tipLines.join("\n")) {
      return;
    }
    row.tipLines = mark.lines;
    row.tipSaid.textContent = spoken(row.tipName, mark.lines[0]);
    if (tipKey === "nav:kb7" && !tip.hidden) {
      showTip(row);
    }
  }

  // The game profile that is active: a bar in the column of the marks, a
  // shape of its own so the dot keeps its one meaning. The word "active"
  // follows the name for a screen reader, and is the bar's title on hover.
  var ACTIVE = "active";

  function profileRow(page, name, isActive) {
    var item = navItem(page, name, "");
    if (isActive) {
      var slot = item.firstChild;
      slot.title = ACTIVE;
      slot.appendChild(el("span", "bar"));
      item.appendChild(el("span", "sr-only", " " + ACTIVE));
    }
    return item;
  }

  // The icons of the rows Settings, Updates and Help, in the column of the
  // marks as the plus of "+ New": a gear, a download arrow, a question mark,
  // each drawn with a 1.5 px line. An update on offer puts a warm dot on the
  // arrow's corner; it does not move.

  // iconRow puts an icon in a row's column.
  function iconRow(item, icon) {
    item.firstChild.classList.add("icon");
    item.firstChild.appendChild(icon);
    return item;
  }

  function strokeMark(paths) {
    var s = markSvg();
    var g = svgEl("g", { fill: "none", stroke: "currentColor", "stroke-width": "1.5", "stroke-linecap": "round", "stroke-linejoin": "round" });
    paths.forEach(function (p) {
      g.appendChild(svgEl(p[0], p[1]));
    });
    s.appendChild(g);
    return s;
  }

  // The gear: eight teeth around a hole, worked out so every tooth is the
  // same.
  function gearPath() {
    var d = "";
    var teeth = 8, ro = 7, ri = 5.35, half = Math.PI / teeth;
    for (var i = 0; i < teeth; i++) {
      var a = (i / teeth) * Math.PI * 2 - Math.PI / 2;
      [[ri, a - half * 0.95], [ro, a - half * 0.42], [ro, a + half * 0.42], [ri, a + half * 0.95]].forEach(function (p, j) {
        var x = (8 + p[0] * Math.cos(p[1])).toFixed(2);
        var y = (8 + p[0] * Math.sin(p[1])).toFixed(2);
        d += (i === 0 && j === 0 ? "M" : "L") + x + " " + y + " ";
      });
    }
    return d + "Z";
  }

  function gearMark() {
    return strokeMark([["path", { d: gearPath() }], ["circle", { cx: "8", cy: "8", r: "2.1" }]]);
  }

  function updatesMark(offer) {
    var s = strokeMark([
      ["path", { d: "M8 2.25v7.5" }],
      ["path", { d: "M4.75 6.75 8 10l3.25-3.25" }],
      ["path", { d: "M2.25 10.5v2.25a.75.75 0 0 0 .75.75h10a.75.75 0 0 0 .75-.75V10.5" }]
    ]);
    if (offer) {
      s.appendChild(svgEl("circle", { "class": "offer-dot", cx: "13.4", cy: "2.9", r: "2.9" }));
    }
    return s;
  }

  function helpMark() {
    var s = strokeMark([
      ["circle", { cx: "8", cy: "8", r: "6.5" }],
      ["path", { d: "M6.15 6.3a1.9 1.9 0 0 1 3.7.55c0 1.25-1.85 1.6-1.85 2.75" }]
    ]);
    s.appendChild(svgEl("circle", { cx: "8", cy: "11.55", r: "0.85", fill: "currentColor" }));
    return s;
  }

  // Whether an update is on offer: asked when the window opens and again
  // on every visit of Updates.
  function updateOffered() {
    return !!(app.update && str(app.update.available));
  }

  // The foot of the sidebar: GitHub's mark in the column of the marks, which
  // opens Commander's page on GitHub (the openProject call; Commander has
  // the address; its name is its hover text too, as the "+" of the
  // profiles has), and Commander's version where the names start, with
  // "update ready" beside it while an update is on offer. What does not fit
  // is cut, and its title has it whole. Its nodes are made once, so a
  // redraw keeps the focus on the mark.
  var GITHUB_MARK = "M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0 0 16 8c0-4.42-3.58-8-8-8z";
  var UPDATE_READY = "update available";
  var ON_GITHUB = "Commander on GitHub";
  var foot = document.getElementById("foot");
  var footLink = el("button", "foot-link");
  footLink.type = "button";
  footLink.setAttribute("aria-label", ON_GITHUB);
  footLink.title = ON_GITHUB;
  footLink.setAttribute("data-key", "foot:github");
  footLink.appendChild(markSvg()).appendChild(svgEl("path", { d: GITHUB_MARK, fill: "currentColor" }));
  footLink.addEventListener("click", function () {
    run("openProject", "openProject", undefined, function () {});
  });
  var footVersion = el("span", "foot-version");
  var footUpdate = el("span", "foot-update", UPDATE_READY);
  footUpdate.title = UPDATE_READY;
  if (foot) {
    foot.appendChild(footLink);
    foot.appendChild(footVersion);
    foot.after(noteLine("openProject"));
  }

  // The sidebar's width, as the side panes of VS Code and Explorer: its
  // right edge is a separator that the pointer drags and the arrow keys
  // move (Home and End: the limits), and a double click puts the default
  // back. Commander keeps the width (saveSettings), saved when the drag or
  // the key is let go, never on every pixel. The limits come with the
  // settings; the window also keeps PAGE_ROOM for the page, so the width
  // shown can be less than the width kept. The width kept is there before
  // the first paint: the window serves it as start.css, which sets --side-w
  // on the root, and the page starts from that.
  var SIDE_GRIP_NAME = "Sidebar width";
  var sideGrip = document.getElementById("side-grip");
  if (sideGrip) {
    sideGrip.setAttribute("aria-label", SIDE_GRIP_NAME);
  }
  var sideW = { want: 232, def: 232, min: 180, max: 480, shown: 232, saved: 232, dragging: false, failed: false, keyed: false };
  var SIDE_STEP = 8;
  var PAGE_ROOM = 600;
  var startSide = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--side-w"), 10);
  if (isFinite(startSide) && startSide > 0) {
    sideW.want = sideW.saved = sideW.shown = startSide;
  }

  function sideMax() {
    return Math.max(sideW.min, Math.min(sideW.max, window.innerWidth - PAGE_ROOM));
  }

  function clampSide(w) {
    return Math.round(Math.min(Math.max(w, sideW.min), sideMax()));
  }

  // showSide shows want, held to the limits and the window.
  function showSide() {
    sideW.shown = clampSide(sideW.want);
    document.documentElement.style.setProperty("--side-w", sideW.shown + "px");
    if (sideGrip) {
      sideGrip.setAttribute("aria-valuemin", String(sideW.min));
      sideGrip.setAttribute("aria-valuemax", String(sideMax()));
      sideGrip.setAttribute("aria-valuenow", String(sideW.shown));
    }
  }

  // sideFromSettings takes the width Commander keeps, unless a drag runs.
  function sideFromSettings(s) {
    if (!s || typeof s.sideWidth !== "number" || sideW.dragging) {
      return;
    }
    if (typeof s.sideWidthMin === "number" && typeof s.sideWidthMax === "number" && s.sideWidthMin <= s.sideWidthMax) {
      sideW.min = s.sideWidthMin;
      sideW.max = s.sideWidthMax;
    }
    if (typeof s.sideWidthDefault === "number") {
      sideW.def = s.sideWidthDefault;
    }
    sideW.want = sideW.saved = s.sideWidth;
    showSide();
  }

  // saveSide keeps the width shown, when it changed. A save that fails
  // leaves the width as it is for this window and is tried again at the
  // next release, also of the same width: the window has no words for it.
  function saveSide() {
    sideW.want = sideW.shown;
    sideW.keyed = false;
    if (sideW.shown === sideW.saved && !sideW.failed) {
      return;
    }
    sideW.saved = sideW.shown;
    sideW.failed = false;
    call("saveSettings", { sideWidth: sideW.shown }).then(function (result) {
      setSettings(result);
    }, function () {
      sideW.failed = true;
    });
  }

  // While a drag runs the whole document has the resize cursor and selects
  // no text; dragStyle(false) gives both back.
  function dragStyle(on) {
    var s = document.documentElement.style;
    s.cursor = on ? "col-resize" : "";
    s.userSelect = on ? "none" : "";
  }

  if (sideGrip) {
    var dragFrom = 0;
    var dragWidth = 0;
    var dragWant = 0;
    sideGrip.addEventListener("pointerdown", function (e) {
      if (e.button !== 0) {
        return;
      }
      e.preventDefault();
      sideGrip.setPointerCapture(e.pointerId);
      sideW.dragging = true;
      dragStyle(true);
      dragFrom = e.clientX;
      dragWidth = sideW.shown;
      dragWant = sideW.want;
    });
    sideGrip.addEventListener("pointermove", function (e) {
      if (!sideW.dragging) {
        return;
      }
      sideW.want = dragWidth + e.clientX - dragFrom;
      showSide();
    });
    var endDrag = function () {
      if (!sideW.dragging) {
        return;
      }
      sideW.dragging = false;
      dragStyle(false);
      saveSide();
    };
    sideGrip.addEventListener("pointerup", endDrag);
    sideGrip.addEventListener("pointercancel", endDrag);
    sideGrip.addEventListener("lostpointercapture", endDrag);
    // Escape during a drag puts back the width it started from and saves
    // nothing, as in VS Code.
    window.addEventListener("keydown", function (e) {
      if (!sideW.dragging || e.key !== "Escape") {
        return;
      }
      e.preventDefault();
      e.stopPropagation();
      sideW.dragging = false;
      dragStyle(false);
      sideW.want = dragWant;
      sideW.keyed = false;
      showSide();
    }, true);
    sideGrip.addEventListener("dblclick", function () {
      sideW.want = sideW.def;
      showSide();
      saveSide();
    });
    sideGrip.addEventListener("keydown", function (e) {
      if (e.ctrlKey || e.altKey || e.metaKey) {
        return;
      }
      var to = { ArrowLeft: sideW.shown - SIDE_STEP, ArrowRight: sideW.shown + SIDE_STEP, Home: sideW.min, End: sideMax() }[e.key];
      if (to === undefined) {
        return;
      }
      e.preventDefault();
      sideW.keyed = true;
      sideW.want = to;
      showSide();
    });
    sideGrip.addEventListener("keyup", function (e) {
      if (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "Home" || e.key === "End") {
        saveSide();
      }
    });
    // A width the keys changed is kept also when the focus leaves first. A
    // focus that only passes by keeps nothing: in a narrow window the width
    // shown is below the width kept, and saving it would lose the kept one.
    sideGrip.addEventListener("focus", function () {
      sideW.keyed = false;
    });
    sideGrip.addEventListener("blur", function () {
      if (!sideW.dragging && sideW.keyed) {
        saveSide();
      }
    });
    window.addEventListener("resize", showSide);
    showSide();
  }

  function renderFoot() {
    if (!foot) {
      return;
    }
    var version = str((app.state || {}).version);
    if (footVersion.textContent !== version) {
      footVersion.textContent = version;
      footVersion.title = version;
    }
    var offer = updateOffered();
    if (offer && !footUpdate.isConnected) {
      foot.appendChild(footUpdate);
    } else if (!offer && footUpdate.isConnected) {
      footUpdate.remove();
    }
  }
  // Pages

  function head(title, lead) {
    var out = [el("h1", "", title)];
    if (lead) {
      out.push(el("p", "lead", lead));
    }
    return out;
  }

  // The Buttons and Lighting tabs: one editor each for the window's life.
  // Its node is put back in the page on every redraw, never rebuilt, so a
  // field being typed in keeps its focus and text.
  var editor = null;
  var buttonsPanel = el("div", "tabpanel");
  var lighting = null;
  var lightingPanel = el("div", "tabpanel");
  var profileEd = null;
  var profilePanel = el("div", "tabpanel");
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
    if (profileEd) {
      out.push({ ed: profileEd, tab: "profile", panel: profilePanel, label: "Profile" });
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
    if (game) {
      out.push({ ed: game, tab: "", panel: null, label: "Game profile" });
    }
    if (mousePg) {
      out.push({ ed: mousePg, tab: "", panel: null, label: deviceName("g703") });
    }
    Object.keys(modulePgs).forEach(function (id) {
      var m = moduleOf(id);
      out.push({ ed: modulePgs[id], tab: "", panel: null, label: m ? str(m.name) : id });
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

  function dirtyEditors() {
    return editors().filter(function (e) {
      return e.ed.dirty();
    });
  }

  // onDirtyChange can come in the middle of a redraw (render shows the
  // editor a profile), so the redraw it asks for waits for that one.
  function onDirtyChange(dirty) {
    // The question stays while another tab still has changes.
    if (!dirty && dirtyEditors().length === 0) {
      app.leaving = null;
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
    if (dirtyEditors().length === 0) {
      app.leaving = null;
      go();
      return;
    }
    app.leaving = go;
    render();
    saveAllBtn.focus();
  }

  // unsavedText names the editors with changes, so Discard says what it
  // drops.
  function unsavedText() {
    var names = dirtyEditors().map(function (e) {
      return e.label;
    });
    if (names.length === 0) {
      return "You have unsaved changes.";
    }
    var list = names.length === 1 ? names[0] :
      names.slice(0, -1).join(", ") + " and " + names[names.length - 1];
    return "You have unsaved changes in " + list + ".";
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
  function barButton(key, cls, label, onClick) {
    var b = el("button", cls, label);
    b.type = "button";
    b.setAttribute("data-key", key);
    b.addEventListener("click", onClick);
    saveBarActs.appendChild(b);
    return b;
  }
  var saveAllBtn = barButton("save:all", "btn primary", "Save", saveAll);
  var discardAllBtn = barButton("save:discard", "btn", "Discard", discardAll);
  var keepBtn = barButton("save:keep", "btn", "Keep editing", function () {
    if (!app.savingAll) {
      app.leaving = null;
      render();
    }
  });
  saveBar.appendChild(saveBarText);
  saveBar.appendChild(saveBarActs);

  // The line after a save made while Commander is not using the KB7: the
  // files are written, the keyboard is left alone.
  function restSavedText() {
    return "Saved. It goes to " + deviceInSentence("kb7") + " when you restore your Commander settings.";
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
    app.unsent = false;
    app.savedOff = savedCount();
  }

  function savedText() {
    var text = str(keyboard().saved);
    return text && savedCount() !== app.savedOff ? text : "";
  }

  var UNSENT = "Could not send the changes to your devices yet. Commander tries again within a minute.";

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
      return !!e.tab;
    });
    app.savingAll = true;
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
        unsent = begun && !app.lost && failed !== list[0] && list.some(function (e) {
          return !!e.tab || e.ed === game;
        });
      });
    }).then(function () {
      app.savingAll = false;
      app.leaving = null;
      if (!failed && forKeyboard && keyboard().rest) {
        app.savedAtRest = true;
      }
      if (!failed && go) {
        whenSaved(go);
      }
      app.unsent = unsent;
      if (failed && failed.tab) {
        app.tab = failed.tab;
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
  // into view, clear of the save bar: the line keeps a margin below it as high
  // as the part of the window the bar and the band of the page's color around
  // it cover, measured now, as the bar's height follows its text and the
  // theme's font. It holds for every page with a save bar, as they all save
  // through it.
  function showErrorLine(within) {
    var line = firstShownError(within) || shownNotice(within);
    if (!line || !line.scrollIntoView) {
      return;
    }
    var cover = 0;
    if (!saveBar.hidden) {
      var view = window.innerHeight || document.documentElement.clientHeight;
      var band = (getComputedStyle(saveBar).boxShadow.match(/-?[\d.]+px/g) || [])[3];
      cover = Math.max(0, Math.ceil(view - saveBar.getBoundingClientRect().top + (parseFloat(band) || 0)));
    }
    line.style.scrollMarginBottom = cover + "px";
    line.scrollIntoView({ block: "nearest" });
  }

  function discardAll() {
    if (app.savingAll) {
      return;
    }
    var go = app.leaving;
    app.leaving = null;
    dirtyEditors().forEach(function (e) {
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
    if (dirty !== app.toldUnsaved) {
      app.toldUnsaved = dirty;
      tellWindow("__unsaved", dirty);
    }
    var asking = !!app.leaving && dirty;
    saveBar.hidden = !dirty;
    saveBar.classList.toggle("asking", asking);
    var text = unsavedText() + (asking ? " Save or discard them to go on." : "");
    if (saveBarText.textContent !== text) {
      saveBarText.textContent = text;
    }
    if (asking) {
      saveBarText.setAttribute("role", "alert");
    } else {
      saveBarText.removeAttribute("role");
    }
    keepBtn.hidden = !asking;
    saveAllBtn.textContent = app.savingAll ? "Saving" : "Save";
    [saveAllBtn, discardAllBtn, keepBtn].forEach(function (b) {
      if (app.savingAll) {
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-disabled");
      }
    });
    if (app.savingAll) {
      saveAllBtn.setAttribute("aria-busy", "true");
    } else {
      saveAllBtn.removeAttribute("aria-busy");
    }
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

  var ADVANCED = { id: "advanced", label: "Advanced" };

  var tabs = [
    { id: "buttons", label: "Buttons" },
    { id: "lighting", label: "Lighting" },
    { id: "mixer", label: "Mixer" },
    { id: "profile", label: "Profile" },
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

  // The notice that the keyboard no longer has the Commander profiles: a bar
  // at the top of the KB7 page, on every tab, until the user has chosen.
  // Its node is made once, so it is announced when it comes and not again
  // on every redraw. Nothing is written to the keyboard before the choice.
  var notice = el("div", "banner notice");
  notice.setAttribute("role", "alert");
  var noticeText = el("p", "");
  var noticeActs = el("div", "row");

  // The notice says that the keyboard does not have the profiles, and then
  // why, as Commander gives it with the state.
  function noticeLead() {
    return deviceAtStart("kb7") + " no longer has your Commander settings.";
  }
  var NOTICE_WHY = {
    found: "Other software changed it, or it was reset.",
    unfinished: "Commander's last change to it did not finish."
  };

  function noticeLine(by) {
    if (Object.prototype.hasOwnProperty.call(NOTICE_WHY, by)) {
      return noticeLead() + " " + NOTICE_WHY[by];
    }
    return noticeLead();
  }

  var noticeTimer = 0;
  // The choice made last: what Try again in the dialog repeats, and what the
  // state's error after a choice Commander took is told for.
  var noticeLast = null;

  // noticeFail shows that a choice failed in the dialog that ends a failed
  // save, with its sentence and the reason as one sentence.
  function noticeFail(name, lead, why) {
    work.again = { name: name, lead: lead, why: why };
    work.failed = true;
    work.held = false;
    syncWork();
  }

  function failEnd(lines, retry) {
    work.again = { lines: lines, retry: retry };
    work.failed = true;
    work.held = false;
    syncWork();
  }

  // noticeSettled ends the wait for the state to show a choice.
  function noticeSettled() {
    app.noticeWait = null;
    if (noticeTimer) {
      clearTimeout(noticeTimer);
      noticeTimer = 0;
    }
  }

  // noticeState looks at a state that just arrived, or at the state as it
  // is when Commander has answered: the work for a choice shows, and the
  // wait for it ends once the state has moved.
  function noticeState() {
    if ((app.noticeRunning || app.noticeAsked) && working()) {
      // What the state says about an error from here on is the outcome of
      // this work, not a leftover.
      app.noticeStale = null;
    }
    if (app.noticeWait && moved(app.noticeWait)) {
      noticeSettled();
    }
  }

  // noticeChoice hands the user's choice to Commander; how it ends comes
  // with the state. Once Commander took it, the buttons stay busy until
  // the state shows it, or for SETTLE_MS when it never does.
  function noticeChoice(name, lead) {
    if (app.noticeRunning || app.noticeWait || working()) {
      return;
    }
    var m = mark();
    noticeLast = { name: name, lead: lead };
    app.noticeRunning = name;
    app.noticeAsked = false;
    // An error that shows under the buttons already is this notice's own:
    // when the same one comes again, it is said again.
    app.noticeStale = m.error === app.noticeShown ? null : m.error;
    render();
    call(name, { device: "kb7" }).then(function (res) {
      app.noticeRunning = "";
      if (res && res.ok) {
        app.noticeAsked = true;
        app.noticeWait = m;
        noticeTimer = setTimeout(function () {
          noticeTimer = 0;
          app.noticeWait = null;
          render();
        }, SETTLE_MS);
        noticeState();
      } else {
        noticeFail(name, lead, (res && res.error) || "Commander did not say why");
      }
      render();
    }, function (err) {
      app.noticeRunning = "";
      noticeFail(name, lead, err);
      render();
    });
  }

  // noticeButton is a button of the notice. label and lead are functions,
  // as they name the KB7: drawNotice gives the button its label.
  function noticeButton(key, cls, label, name, lead) {
    var b = el("button", cls, label());
    b.noticeLabel = label;
    b.type = "button";
    b.setAttribute("data-key", key);
    b.addEventListener("click", function () {
      noticeChoice(name, lead);
    });
    noticeActs.appendChild(b);
    return b;
  }
  notice.appendChild(noticeText);
  var noticeBtns = [
    noticeButton("notice:putProfilesBack", "btn primary", function () {
      return "Restore Commander settings";
    }, "putProfilesBack", function () {
      return "Could not restore the Commander settings";
    }),
    noticeButton("notice:keepAsIs", "btn", function () {
      return "Keep " + deviceInSentence("kb7") + " as it is";
    }, "keepAsIs", function () {
      return "Could not keep " + deviceInSentence("kb7") + " as it is";
    })
  ];
  notice.appendChild(noticeActs);

  // The notice that a save did not reach the KB7 yet: the same bar, at the
  // same place, until Commander has written it (the state's owed). Its Try
  // again asks for the save as the tray's Save to the KB7 does, and waits
  // for the state as the other notice's buttons do. When the KB7 no longer
  // has the Commander settings at all, that notice shows and this one not.
  var owed = el("div", "banner notice");
  owed.setAttribute("role", "alert");
  var owedText = el("p", "");
  var owedActs = el("div", "row");
  var owedNote = el("p", "note error");
  owedNote.hidden = true;
  var owedBtn = el("button", "btn primary", TRY_AGAIN);
  owedBtn.type = "button";
  owedBtn.setAttribute("data-key", "notice:saveToKB7");
  owedBtn.addEventListener("click", owedChoice);
  owedActs.appendChild(owedBtn);
  owed.appendChild(owedText);
  owed.appendChild(owedActs);
  owed.appendChild(owedNote);

  var owedTimer = 0;

  // owedChoice hands Try again to Commander; how it ends comes with the
  // state. Once Commander took it, the button stays busy until the state
  // shows it, or for SETTLE_MS when it never does.
  function owedChoice() {
    if (app.owedRunning || app.owedWait || working()) {
      return;
    }
    var m = mark();
    var lead = saveFailLead("kb7");
    app.owedRunning = true;
    app.owedError = "";
    render();
    call("saveToKB7", { device: "kb7" }).then(function (res) {
      app.owedRunning = false;
      if (res && res.ok) {
        app.owedWait = m;
        owedTimer = setTimeout(function () {
          owedTimer = 0;
          app.owedWait = null;
          render();
        }, SETTLE_MS);
      } else {
        app.owedError = plainError(lead, (res && res.error) || "Commander did not say why");
      }
      render();
    }, function (err) {
      app.owedRunning = false;
      app.owedError = plainError(lead, err);
      render();
    });
  }

  // owedState ends the wait for Try again once the state has moved.
  function owedState() {
    if (app.owedWait && moved(app.owedWait)) {
      app.owedWait = null;
      if (owedTimer) {
        clearTimeout(owedTimer);
        owedTimer = 0;
      }
    }
  }

  // drawOwed brings the bar up to date and says whether it shows.
  function drawOwed() {
    var kb = keyboard();
    if (!kb.owed || kb.rest || kb.changed) {
      app.owedError = "";
      return false;
    }
    // Only a real change, so the notice is not announced on every redraw.
    var line = owedLine("kb7");
    if (owedText.textContent !== line) {
      owedText.textContent = line;
    }
    if (app.owedRunning || app.owedWait || working()) {
      owedBtn.setAttribute("aria-busy", "true");
      owedBtn.setAttribute("aria-disabled", "true");
    } else {
      owedBtn.removeAttribute("aria-busy");
      owedBtn.removeAttribute("aria-disabled");
    }
    var text = str(app.owedError);
    if (owedNote.textContent !== text) {
      owedNote.textContent = text;
    }
    owedNote.hidden = !text;
    return true;
  }

  // working: Commander works on the keyboard now.
  function working() {
    return !!app.state && app.state.phase === "applying";
  }

  // drawNotice brings the bar up to date and says whether it shows.
  function drawNotice() {
    var kb = keyboard();
    if (!kb.changed || kb.rest) {
      app.noticeAsked = false;
      app.noticeShown = "";
      return false;
    }
    // Only a real change, so the notice is not announced on every redraw.
    var line = noticeLine(str(kb.changedBy));
    if (noticeText.textContent !== line) {
      noticeText.textContent = line;
    }
    var off = !!app.noticeRunning || !!app.noticeWait || working();
    noticeBtns.forEach(function (b) {
      var label = b.noticeLabel();
      if (b.textContent !== label) {
        b.textContent = label;
      }
      if (off) {
        b.setAttribute("aria-busy", "true");
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-busy");
        b.removeAttribute("aria-disabled");
      }
    });
    // After a choice Commander took, its error says why the keyboard still
    // does not have the profiles; it shows in the dialog that ends a failed
    // save. An error that was there before the choice and is still the same
    // is not the outcome of it.
    if (app.noticeAsked && !off && noticeLast) {
      var error = str(app.state && app.state.error);
      if (error && error !== app.noticeStale) {
        app.noticeShown = error;
        app.noticeAsked = false;
        noticeFail(noticeLast.name, noticeLast.lead, error);
      }
    }
    return true;
  }

  // onNow follows the name of the KB7 profile that is on the KB7 now, in
  // its chip's hover text and for a screen reader.
  function onNow() {
    return ", on " + deviceInSentence("kb7") + " now";
  }

  // The problem notice
  //
  // While a device's row in the sidebar shows the warning triangle, the
  // device's page shows the same problem in words, with the advice written
  // out, because the page has more room than the popover. The notice looks
  // like the service notice (service.js): one card under the page's tabs,
  // shown on every tab, or under the heading of a page without tabs. It has
  // the orange edge that the service notice uses when Commander can't use
  // the device. The sidebar's warning triangle
  // stands before the text, and each sentence is on its own line. It is not
  // a live region, because the sidebar's status line already announces the
  // state.

  // RELOAD_ADVICE is what to do when Commander can't use the KB7 because
  // of an error, as the notification says it (failedAdvice in
  // cmd/commander).
  var RELOAD_ADVICE = "Fix the configuration, then choose Reload configuration.";

  // kb7Problem is what the KB7's page says while the KB7's row has the
  // triangle (kb7Mark), as sentences; none while the row has a dot or a
  // ring. Which triangle it is comes from the fields kb7Mark reads, in its
  // order. The sentences are the window's own: the error with the advice
  // the notification gives for it; the one for a device that isn't
  // responding and the popover's advice; the status that names the program
  // that has the KB7. Those about its firmware are Commander's.
  function kb7Problem() {
    var mark = kb7Mark();
    if (mark.kind !== "alert") {
      return [];
    }
    var st = app.state || {};
    var kb = keyboard();
    var unplug = str(kb.unplug);
    if (st.failed || unplug) {
      if (!unplug && str(st.loadError)) {
        // The page's banner about the configuration folder says it.
        return [];
      }
      // The error as the notification writes it; without one, the
      // device's name and "error", with a capital.
      var reason = oneSentence(str(st.error)) || capitalFirst(deviceName("kb7")) + ERROR;
      return [reason, unplug || RELOAD_ADVICE];
    }
    if (refusedLines("kb7").length) {
      return refusedLines("kb7");
    }
    if (kb.waiting === "replug") {
      return [noAnswerText("kb7")].concat(replugHelp("kb7"));
    }
    return mark.lines;
  }

  // problemNotice is the notice for the device with this id that says
  // lines, or null when there are none. A line of more than one sentence
  // is split as the service notice splits its text.
  function problemNotice(id, lines) {
    if (!lines.length) {
      return null;
    }
    var box = el("div", "card mpservice mpservicewarn mpproblem");
    var mark = el("span", "nav-mark alert");
    mark.setAttribute("aria-hidden", "true");
    mark.appendChild(triangleMark("problem-" + id));
    var line = el("p", "pline");
    lines.forEach(function (text) {
      text.split(/(?<=\.) /).forEach(function (s) {
        if (line.firstChild) {
          line.appendChild(document.createTextNode(" "));
        }
        line.appendChild(el("span", "mpservicesent", s));
      });
    });
    box.appendChild(mark);
    box.appendChild(line);
    return box;
  }

  function refusedNotice(id) {
    return problemNotice(id, refusedLines(id));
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
    var st = app.state || {};
    var out = head(deviceName("kb7"), "Turtle Beach Command Series \u00b7 touchscreen, per-key lighting, volume mixer");
    if (moduleOf("kb7")) {
      out.push(renameRow("kb7"));
    }
    out = besideHead(out);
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
      if (!(dirtyEditors().length > 0 && app.kb7Profile >= 0)) {
        app.kb7Profile = shown;
      }
      kb7Editors().forEach(function (e) {
        e.ed.show(app.kb7Profile);
      });
    }
    var chips = el("div", "chips");
    var kb = keyboard();
    profiles().forEach(function (p) {
      var live = kb.connected && p.number === kb.profile;
      var c = el("button", "chip" + (live ? " live" : ""));
      c.type = "button";
      c.setAttribute("data-key", "profile:" + p.number);
      c.setAttribute("aria-pressed", p.number === app.kb7Profile ? "true" : "false");
      var name = str(p.name) || "Profile " + (p.number + 1);
      var n = el("span", "name", name);
      n.title = live ? name + onNow() : name;
      c.appendChild(n);
      if (live) {
        c.appendChild(el("span", "sr-only", onNow()));
      }
      // A button dragged from the grid onto the chip moves there.
      if (editor) {
        editor.dropOn(c, p.number);
      }
      c.addEventListener("click", function () {
        if (p.number === app.kb7Profile) {
          return;
        }
        whenSaved(function () {
          app.kb7Want = -1;
          app.kb7Profile = p.number;
          kb7Editors().forEach(function (e) {
            e.ed.show(p.number);
          });
          render();
        });
      });
      chips.appendChild(c);
    });
    // The game profiles on the KB7 and how many of its places are in use
    // (text 8 of docs/design/one-profile.md), as Commander counts them.
    var places = st.kb7 && typeof st.kb7.places === "number" ? st.kb7.places : 0;
    var inUse = st.kb7 && typeof st.kb7.inUse === "number" ? st.kb7.inUse : 0;
    var gamesLogic = window.CommanderGames && window.CommanderGames.logic;
    if (profiles().length > 0 && inUse < places && !str(st.loadError)) {
      var plus = el("button", "chip", app.making ? "Adding" : "+");
      plus.type = "button";
      plus.disabled = !!app.making;
      plus.setAttribute("data-key", "profile:new");
      plus.setAttribute("aria-label", "Add a profile");
      plus.title = "Add a profile";
      plus.addEventListener("click", function () {
        whenSaved(function () {
          app.making = true;
          app.makeError = "";
          render();
          call("newProfile", {}).then(function (res) {
            app.making = false;
            if (res && res.ok) {
              profileMade(res.newProfile);
              return;
            }
            app.makeError = plainError("Could not add a profile", (res && res.error) || "Commander did not say why");
            render();
          }, function (err) {
            app.making = false;
            app.makeError = plainError("Could not add a profile", err);
            render();
          });
        });
      });
      chips.appendChild(plus);
    }
    if (app.makeError) {
      out.push(el("p", "note error", app.makeError));
    }
    if (chips.childNodes.length > 0) {
      chips.setAttribute("role", "group");
      chips.setAttribute("aria-label", "Profiles on " + deviceInSentence("kb7"));
      out.push(chips);
      if (places > 0 && gamesLogic) {
        out.push(el("p", "gcount kb7count", gamesLogic.inUseLine(inUse, places)));
      }
    } else if (!str(st.loadError)) {
      out.push(el("p", "lead", "There are no profiles in the configuration folder yet."));
    }

    var bar = el("div", "tabs");
    bar.setAttribute("role", "tablist");
    bar.setAttribute("aria-label", deviceName("kb7"));
    // One tab stop for the row; the arrow keys move between the tabs.
    function selectTab(id, focus) {
      app.tab = id;
      // The Profile tab shows the file as it is now: a save on another tab
      // changes it.
      if (id === "profile" && profileEd) {
        profileEd.refresh();
      }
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
    var problem = problemNotice("kb7", kb7Problem());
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
    var what = { buttons: "buttons", lighting: "lighting", profile: "profile" }[app.tab];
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
      panel.appendChild(el("p", "note error", "Could not show the " + what + ". Commander could not read the configuration folder."));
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

  function advancedTab(name, notice, cards) {
    return {
      id: ADVANCED.id,
      tabs: function (list) {
        return cards || (notice && notice.installed()) ? list.concat([ADVANCED]) : list;
      },
      node: function () {
        var box = el("div", "sedit");
        var list = cards ? cards() : [];
        var service = notice ? notice.card() : null;
        (service ? list.concat([service]) : list).forEach(function (c) {
          box.appendChild(c);
        });
        return box;
      },
      refocus: function (node, key) {
        var service = name + ":service:";
        var to = null;
        if (key.indexOf(service) === 0) {
          to = node.querySelector('[data-key="' + service + 'off"], [data-key="' + service + 'on"]');
        } else if (key.indexOf("tab:" + name + ":") !== 0) {
          return;
        }
        to = to || node.querySelector('[role="tab"][aria-selected="true"]');
        if (to) {
          to.focus({ preventScroll: true });
        }
      }
    };
  }

  // tabBar makes a row of tabs for a page: list holds {id, label}, selected
  // is the id of the tab that shows, and onSelect gets the id of a tab
  // chosen. The row has one tab stop; the arrow keys, Home and End move
  // between the tabs, as on the KB7's row. Each tab controls the panel with
  // the id "tabpanel-" + name.
  function tabBar(name, list, selected, onSelect) {
    var bar = el("div", "tabs");
    bar.setAttribute("role", "tablist");
    bar.setAttribute("aria-label", name);
    var buttons = [];
    function choose(i, focus) {
      buttons.forEach(function (b, j) {
        b.setAttribute("aria-selected", i === j ? "true" : "false");
        b.tabIndex = i === j ? 0 : -1;
      });
      if (focus) {
        buttons[i].focus();
      }
      onSelect(list[i].id);
    }
    list.forEach(function (t, i) {
      var b = el("button", "tab", t.label);
      var on = t.id === selected;
      b.type = "button";
      b.id = "tab-" + name + "-" + t.id;
      b.setAttribute("role", "tab");
      b.setAttribute("data-key", "tab:" + name + ":" + t.id);
      b.setAttribute("aria-controls", "tabpanel-" + name);
      b.setAttribute("aria-selected", on ? "true" : "false");
      b.tabIndex = on ? 0 : -1;
      if (t.problem) {
        // The sidebar's warning triangle, in its color; its words are the
        // note's own: on hover from the mark, which is hidden from a screen
        // reader, and for a screen reader from the text after it, once.
        var mark = el("span", "nav-mark alert tab-mark");
        mark.setAttribute("aria-hidden", "true");
        mark.appendChild(triangleMark("tab-" + name + "-" + t.id));
        mark.title = t.problem;
        b.appendChild(mark);
        b.appendChild(el("span", "sr-only", " " + t.problem));
      }
      b.addEventListener("click", function () {
        choose(i, false);
      });
      b.addEventListener("keydown", function (e) {
        var to = -1;
        if (e.key === "ArrowRight") {
          to = (i + 1) % list.length;
        } else if (e.key === "ArrowLeft") {
          to = (i + list.length - 1) % list.length;
        } else if (e.key === "Home") {
          to = 0;
        } else if (e.key === "End") {
          to = list.length - 1;
        }
        if (to >= 0) {
          e.preventDefault();
          choose(to, true);
        }
      });
      buttons.push(b);
      bar.appendChild(b);
    });
    return bar;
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
      out.push(renameRow("g703"));
    }
    out = besideHead(out);
    out.push(mousePg.node);
    return out;
  }

  // besideHead puts Rename on the right of the head, where the skeleton
  // of a device page has the device's own action. The open field stays
  // under the head.
  function besideHead(out) {
    var last = out[out.length - 1];
    if (!last || !last.classList || !last.classList.contains("rename-row")) {
      return out;
    }
    var box = el("div", "phead");
    var text = el("div", "phead-text");
    out.slice(0, -1).forEach(function (n) {
      text.appendChild(n);
    });
    box.appendChild(text);
    box.appendChild(last);
    return [box];
  }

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
      call: call, el: el, plainError: plainError, onDirtyChange: onDirtyChange,
      tabBar: tabBar, advancedTab: advancedTab, whenSaved: whenSaved, buttons: window.CommanderButtons || null,
      names: NAMES, noAnswer: noAnswerText,
      notConnected: function (id) {
        return notConnectedText(id) + ".";
      },
      savedLater: savedLaterText, folderBanner: folderBanner, problemNotice: problemNotice, refusedNotice: refusedNotice,
      state: function () {
        return app.state;
      },
      active: activeGameId,
      targets: buttonTargets,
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
    out.push(renameRow(id));
    out = besideHead(out);
    pg.draw();
    out.push(pg.node);
    return out;
  }

  // Renaming the device of a module: "Rename" under the page's heading
  // and, while it is open, the field "Name" with Save, Cancel and "Use the
  // product name". The field is made once per device and kept across
  // redraws, so what is typed and its focus stay.
  var MAX_NAME = 32;
  var renameEls = {};

  function renameBox(id) {
    var r = renameEls[id];
    if (r) {
      return r;
    }
    var key = "rename:" + id;
    r = { node: el("div", "field rename"), input: el("input", "binput") };
    r.input.type = "text";
    r.input.maxLength = MAX_NAME;
    r.input.setAttribute("data-key", key + ":name");
    r.input.setAttribute("aria-label", "Name");
    r.input.addEventListener("keydown", function (e) {
      if (e.key === "Enter") {
        e.preventDefault();
        renameSave(id, r.input.value);
      } else if (e.key === "Escape") {
        e.preventDefault();
        renameClose(id);
      }
    });
    r.save = el("button", "btn primary", "Save");
    r.cancel = el("button", "btn", "Cancel");
    r.product = el("button", "bsmall", "Use the product name");
    [r.save, r.cancel, r.product].forEach(function (b) {
      b.type = "button";
    });
    r.save.addEventListener("click", function () {
      renameSave(id, r.input.value);
    });
    r.cancel.addEventListener("click", function () {
      renameClose(id);
    });
    r.product.addEventListener("click", function () {
      renameSave(id, "");
    });
    var row = el("div", "row");
    row.appendChild(r.save);
    row.appendChild(r.cancel);
    row.appendChild(r.product);
    r.node.appendChild(el("p", "label-caps", "Name"));
    r.node.appendChild(r.input);
    r.node.appendChild(row);
    r.node.appendChild(noteLine(key));
    renameEls[id] = r;
    return r;
  }

  function renameOpen(id) {
    var m = moduleOf(id);
    var r = renameBox(id);
    r.input.value = m && m.renamed ? str(m.name) : "";
    r.input.placeholder = m ? str(m.product) : "";
    delete app.notes["rename:" + id];
    app.renaming = id;
    render();
    r.input.focus();
  }

  function renameClose(id) {
    app.renaming = "";
    render();
    var b = document.querySelector('[data-key="rename:' + id.replace(/["\\]/g, "") + '"]');
    if (b) {
      b.focus();
    }
  }

  function renameSave(id, name) {
    var key = "rename:" + id;
    leads[key] = "Could not save";
    run(key, "renameDevice", { id: id, name: name }, function (res) {
      if (res && Array.isArray(res.modules) && app.state) {
        app.state.modules = res.modules;
      }
      app.renaming = "";
    });
  }

  // renameRow is what a device module's page shows under its heading:
  // the Rename button, or the open field.
  function renameRow(id) {
    var key = "rename:" + id;
    if (app.renaming !== id) {
      var row = el("div", "rename-row");
      row.appendChild(button(key, "bsmall", "Rename", "Rename", function () {
        renameOpen(id);
      }));
      row.appendChild(noteLine(key));
      return row;
    }
    var m = moduleOf(id);
    var r = renameBox(id);
    r.product.hidden = !(m && m.renamed);
    [r.save, r.cancel, r.product].forEach(function (b) {
      if (app.busy[key]) {
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-disabled");
      }
    });
    return r.node;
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
      app.kb7Want = -1;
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

  // profileMade shows the profile a duplicate made, on the Profile tab.
  function profileMade(n) {
    app.kb7Want = n;
    app.kb7Profile = n;
    app.tab = "profile";
    kb7Editors().forEach(function (e) {
      e.ed.show(n);
    });
    render();
  }

  // profileGone goes to the lowest profile left after profile n was
  // deleted; what was unsaved in n went with it.
  function profileGone(n, id) {
    var low = -1;
    profiles().forEach(function (p) {
      if (typeof p.number === "number" && p.number !== n && (low < 0 || p.number < low)) {
        low = p.number;
      }
    });
    app.leaving = null;
    editor.drop(id);
    lighting.discard();
    app.kb7Want = low;
    app.kb7Profile = low;
    kb7Editors().forEach(function (e) {
      e.ed.show(low);
    });
    render();
  }

  function gameDeleted() {
    app.leaving = null;
    app.page = "desktop";
    main.scrollTop = 0;
    render();
  }

  // settingsGen and updateGen count the answers that set app.settings and
  // app.update, so a fetch that was overtaken by a newer answer is ignored.
  var settingsGen = 0;
  var updateGen = 0;

  function setSettings(result) {
    if (result && typeof result === "object") {
      settingsGen += 1;
      app.settings = result;
      app.settingsError = "";
      applyTheme();
      sideFromSettings(result);
    }
  }

  // loadSettings fetches the settings. With onPage, the answer counts only
  // while that page is still open.
  function loadSettings(onPage) {
    var gen = settingsGen;
    return call("settings").then(function (result) {
      if ((onPage && app.page !== onPage) || gen !== settingsGen) {
        return;
      }
      setSettings(result);
      render();
    }, function (err) {
      if ((onPage && app.page !== onPage) || gen !== settingsGen) {
        return;
      }
      app.settingsError = err.message;
      render();
    });
  }

  function saveSetting(key, args) {
    run(key, "saveSettings", args, function (result) {
      setSettings(result);
      setNote(key, "Saved", false);
    });
  }

  function toggle(key, label, on, field) {
    var b = el("button", "toggle");
    b.type = "button";
    b.setAttribute("role", "switch");
    b.setAttribute("data-key", key);
    b.setAttribute("aria-checked", on ? "true" : "false");
    if (app.busy[key]) {
      b.setAttribute("aria-busy", "true");
      b.setAttribute("aria-disabled", "true");
    }
    var track = el("span", "track");
    track.appendChild(el("span", "knob"));
    b.appendChild(track);
    b.appendChild(el("span", "", label));
    b.addEventListener("click", function () {
      if (app.busy[key] || !app.settings) {
        return;
      }
      var args = {};
      args[field] = !app.settings[field];
      saveSetting(key, args);
    });
    var f = el("div", "field");
    f.appendChild(b);
    f.appendChild(noteLine(key));
    return f;
  }

  var BATTERY_HEADING = "System tray";
  var BATTERY_LABEL = "Battery";
  var BATTERY_SHOW = "Show it as";
  var BATTERY_MAIN_NOTE = "Commander's icon turns into a battery. When something is wrong, the helmet comes back with its warning. Point at it for the exact level.";
  var BATTERY_OWN_NOTE = "Shows a battery icon next to Commander's icon. Windows puts a new icon behind the arrow at first: drag it to the taskbar once. Point at it for the exact level.";

  // batterySection is the block "System tray" with its setting
  // "Battery": Off
  // or one of the wireless devices with a battery that Commander offers. It
  // is left out while Commander offers none and none is chosen.
  function batterySection(s) {
    var devices = (Array.isArray(s.batteryDevices) ? s.batteryDevices : []).filter(function (d) {
      return d && typeof d === "object" && str(d.id) && str(d.name);
    });
    var chosen = str(s.batteryTray);
    if (devices.length === 0 && !chosen) {
      return null;
    }
    var sec = el("section", "section half");
    sec.appendChild(el("h2", "", BATTERY_HEADING));
    var card = el("div", "card");
    card.appendChild(el("p", "label-caps", BATTERY_LABEL));
    var seg = el("div", "seg names");
    seg.setAttribute("role", "group");
    seg.setAttribute("aria-label", BATTERY_LABEL);
    if (app.busy.batteryTray) {
      seg.setAttribute("aria-busy", "true");
    }
    // A device is named as the sidebar names it, so a rename shows at once;
    // one the window has no module for keeps the name Commander gave.
    var choices = [["", "Off"]].concat(devices.map(function (d) {
      return [d.id, moduleOf(d.id) ? deviceName(d.id) : d.name];
    }));
    choices.forEach(function (o) {
      var b = el("button", "", o[1]);
      if (o[0]) {
        b.title = o[1];
      }
      b.type = "button";
      b.setAttribute("data-key", "batteryTray:" + (o[0] || "off"));
      b.setAttribute("aria-pressed", chosen === o[0] ? "true" : "false");
      if (app.busy.batteryTray) {
        b.setAttribute("aria-disabled", "true");
      }
      b.addEventListener("click", function () {
        if (!app.busy.batteryTray && str(app.settings.batteryTray) !== o[0]) {
          saveSetting("batteryTray", { batteryTray: o[0] });
        }
      });
      seg.appendChild(b);
    });
    card.appendChild(seg);
    if (chosen) {
      // "Show it as": Commander's icon turns into the battery, or the
      // battery has an icon of its own next to it.
      var own = s.batteryOwnIcon === true;
      card.appendChild(el("p", "pline", BATTERY_SHOW));
      var how = el("div", "seg");
      how.setAttribute("role", "group");
      how.setAttribute("aria-label", BATTERY_SHOW);
      if (app.busy.batteryTray) {
        how.setAttribute("aria-busy", "true");
      }
      [[false, "Commander's icon"], [true, "Separate icon"]].forEach(function (o) {
        var b = el("button", "", o[1]);
        b.type = "button";
        b.setAttribute("data-key", "batteryOwnIcon:" + (o[0] ? "own" : "commander"));
        b.setAttribute("aria-pressed", own === o[0] ? "true" : "false");
        if (app.busy.batteryTray) {
          b.setAttribute("aria-disabled", "true");
        }
        b.addEventListener("click", function () {
          if (!app.busy.batteryTray && (app.settings.batteryOwnIcon === true) !== o[0]) {
            saveSetting("batteryTray", { batteryOwnIcon: o[0] });
          }
        });
        how.appendChild(b);
      });
      card.appendChild(how);
      card.appendChild(el("p", "note", own ? BATTERY_OWN_NOTE : BATTERY_MAIN_NOTE));
    }
    card.appendChild(noteLine("batteryTray"));
    sec.appendChild(card);
    return sec;
  }

  // The texts of "Switching game profiles", as approved in
  // docs/design/switching-game-profiles.md.
  var FOLLOW_EXPLAINED = "When you change the profile on that device itself, Commander switches to the game profile that uses it, and the other devices follow.";
  // In its place while Commander has no device to offer, so that None is
  // the one choice.
  var FOLLOW_NO_DEVICE = "None of the devices that are switched on has profiles of its own.";

  // switchingSection is the choice of the device whose own profile changes
  // switch the game profile: none (as before) or one of the devices
  // Commander offers for it, which are those that are switched on and have
  // profiles of their own.
  function switchingSection(s) {
    var devices = (Array.isArray(s.followDevices) ? s.followDevices : []).filter(function (d) {
      return d && typeof d === "object" && str(d.id) && str(d.name);
    });
    var sec = el("section", "section half");
    sec.appendChild(el("h2", "", "Switching game profiles"));
    var card = el("div", "card");
    var f = el("div", "field");
    f.appendChild(el("p", "label-caps", "Follow the profile of"));
    var seg = el("div", "seg");
    seg.setAttribute("role", "group");
    seg.setAttribute("aria-label", "Follow the profile of");
    if (app.busy.follow) {
      seg.setAttribute("aria-busy", "true");
    }
    var follow = str(s.follow) || "none";
    [["none", "None"]].concat(devices.map(function (d) {
      // Named as the sidebar names it, so a rename shows at once.
      return [d.id, moduleOf(d.id) ? deviceName(d.id) : d.name];
    })).forEach(function (o) {
      var b = el("button", "", o[1]);
      b.type = "button";
      b.setAttribute("data-key", "follow:" + o[0]);
      b.setAttribute("aria-pressed", follow === o[0] ? "true" : "false");
      if (app.busy.follow) {
        b.setAttribute("aria-disabled", "true");
      }
      b.addEventListener("click", function () {
        if (!app.busy.follow && (str(app.settings.follow) || "none") !== o[0]) {
          saveSetting("follow", { follow: o[0] });
        }
      });
      seg.appendChild(b);
    });
    f.appendChild(seg);
    f.appendChild(el("p", "note", devices.length > 0 ? FOLLOW_EXPLAINED : FOLLOW_NO_DEVICE));
    f.appendChild(noteLine("follow"));
    card.appendChild(f);
    sec.appendChild(card);
    return sec;
  }

  // plugins are the plugins Commander found, with their status, as the
  // state says.
  function plugins() {
    var list = app.state && Array.isArray(app.state.plugins) ? app.state.plugins : [];
    return list.filter(function (p) {
      return p && typeof p === "object" && str(p.id);
    });
  }

  // The texts of the Plugins section, as approved in docs/design/plugins.md.
  var NO_PLUGINS = "No plugins found. A plugin is a folder in plugins\\ in the configuration folder.";

  // The question before a plugin is switched on: its first sentence is the
  // dialog's title, the two after it its body, with PLUGIN_CHANGED before
  // them when the user allowed other files of the plugin before.
  function pluginQuestion(name) {
    return "Switch on the plugin \"" + name + "\"?";
  }

  var PLUGIN_CHANGED = "The plugin's files changed since you switched it on.";
  var PLUGIN_QUESTION_MORE = "It is a program that runs on this PC with your rights, started by Commander. Only switch on plugins you trust.";

  // pluginAskDlg is the dialog over the window that asks the question, made
  // the first time it is needed; the tiles stay as they are.
  var pluginAskDlg = null;
  // The data-key of the switch that opened it: a redraw while it is open
  // replaces the switch, so the focus goes to the one in the page then.
  var pluginAskKey = "";
  var pluginAsks = [];

  function askPlugin(id, question) {
    if (pluginAskDlg && pluginAskDlg.isOpen()) {
      pluginAsks.push({ id: id, question: question });
      return;
    }
    var back = document.querySelector('[data-key="plugin:' + id + '"]');
    if (!back) {
      return;
    }
    var name = id;
    plugins().forEach(function (p) {
      if (p.id === id) {
        name = str(p.name) || id;
      }
    });
    if (!pluginAskDlg) {
      pluginAskDlg = window.CommanderGames.askDialog(el);
      pluginAskDlg.node.addEventListener("close", function () {
        var key = pluginAskKey;
        pluginAskKey = "";
        var now = key ? document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]') : null;
        if (now && document.activeElement !== now) {
          now.focus();
        }
        while (pluginAsks.length > 0 && !pluginAskDlg.isOpen()) {
          var next = pluginAsks.shift();
          askPlugin(next.id, next.question);
        }
      });
    }
    pluginAskKey = str(back.getAttribute("data-key"));
    pluginAskDlg.open(pluginQuestion(name), "Switch on", back, function () {
      setPlugin(id, true, str(question.files));
    }, [question.changed === true ? PLUGIN_CHANGED : "", PLUGIN_QUESTION_MORE]);
  }

  // setPlugin switches the plugin on or off; files is the files of the
  // question the user answered just now, "" without an answer. Commander
  // answers with a question when it has no yes for the plugin's files.
  function setPlugin(id, on, files) {
    var key = "plugin:" + id;
    leads[key] = "Could not save";
    run(key, "setPlugin", { id: id, on: on, files: files }, function (res) {
      if (res && Array.isArray(res.plugins) && app.state) {
        app.state.plugins = res.plugins;
      }
      if (res && res.question) {
        askPlugin(id, res.question);
      }
    });
  }

  // pluginsSection is each plugin found with its switch, its status and its
  // last log line.
  function pluginsSection() {
    var sec = el("section", "section cols");
    sec.appendChild(el("h2", "", "Plugins"));
    var card = el("div", "card");
    var list = plugins();
    if (list.length === 0) {
      card.appendChild(el("p", "note", NO_PLUGINS));
    }
    list.forEach(function (p) {
      var key = "plugin:" + p.id;
      var name = str(p.name) || p.id;
      var f = el("div", "field plugin");
      var row = el("div", "row");
      var sw = el("button", "toggle");
      sw.type = "button";
      sw.setAttribute("role", "switch");
      sw.setAttribute("data-key", key);
      sw.setAttribute("aria-checked", p.on ? "true" : "false");
      sw.setAttribute("aria-label", name);
      if (app.busy[key]) {
        sw.setAttribute("aria-busy", "true");
        sw.setAttribute("aria-disabled", "true");
      }
      var track = el("span", "track");
      track.appendChild(el("span", "knob"));
      sw.appendChild(track);
      sw.appendChild(el("span", "", p.on ? "On" : "Off"));
      sw.addEventListener("click", function () {
        if (app.busy[key]) {
          return;
        }
        setPlugin(p.id, !p.on, "");
      });
      var pname = el("span", "plugin-name", name);
      pname.title = name;
      row.appendChild(pname);
      row.appendChild(sw);
      f.appendChild(row);
      f.appendChild(el("p", "note", str(p.status)));
      if (str(p.log)) {
        f.appendChild(el("p", "note muted plugin-log", p.log));
      }
      f.appendChild(noteLine(key));
      card.appendChild(f);
    });
    sec.appendChild(card);
    sec.appendChild(noteLine("plugins"));
    return sec;
  }

  function settingsPage() {
    // The line under the configuration folder of a portable Commander, as
    // approved in docs/design/installer-portable.md.
    var PORTABLE_NOTE = "Portable: Commander keeps its settings in this folder.";
    var out = head("Settings");
    var s = app.settings;
    if (!s) {
      var p = el("p", "note error", app.settingsError ? plainError("Could not read the settings", app.settingsError) : "Loading the settings");
      out.push(p);
      return out;
    }

    var general = el("section", "section half");
    general.appendChild(el("h2", "", "General"));
    var card = el("div", "card");
    card.appendChild(toggle("startWithWindows", "Start with Windows", !!s.startWithWindows, "startWithWindows"));
    card.appendChild(toggle("checkUpdates", "Check for updates automatically", !!s.checkUpdates, "checkUpdates"));
    card.appendChild(toggle("sideStatusText", "Show device status as text in the sidebar", !!s.sideStatusText, "sideStatusText"));
    general.appendChild(card);

    var look = el("section", "section half");
    look.appendChild(el("h2", "", "Theme"));
    var lc = el("div", "card");
    var seg = el("div", "seg");
    seg.setAttribute("role", "group");
    seg.setAttribute("aria-label", "Theme");
    if (app.busy.theme) {
      seg.setAttribute("aria-busy", "true");
    }
    [["system", "Follow Windows"], ["light", "Light"], ["dark", "Dark"]].forEach(function (o) {
      var b = el("button", "", o[1]);
      b.type = "button";
      b.setAttribute("data-key", "theme:" + o[0]);
      b.setAttribute("aria-pressed", s.theme === o[0] ? "true" : "false");
      if (app.busy.theme) {
        b.setAttribute("aria-disabled", "true");
      }
      b.addEventListener("click", function () {
        if (!app.busy.theme && app.settings.theme !== o[0]) {
          saveSetting("theme", { theme: o[0] });
        }
      });
      seg.appendChild(b);
    });
    lc.appendChild(seg);
    lc.appendChild(noteLine("theme"));
    look.appendChild(lc);

    var files = el("section", "section");
    files.appendChild(el("h2", "", "Files"));
    var fc = el("div", "card");
    var folder = el("div", "field");
    folder.appendChild(el("p", "label-caps", "Configuration folder"));
    var row = el("div", "row");
    row.appendChild(el("span", "path", str(s.folder)));
    row.appendChild(button("openFolder", "bsmall", "Open folder", "Opening", function () {
      run("openFolder", "openFolder", undefined, function () {});
    }));
    if (s.portable !== true) {
      row.appendChild(changeButton("changeFolder", changeFolder));
    }
    folder.appendChild(row);
    if (s.portable === true) {
      folder.appendChild(el("p", "note", PORTABLE_NOTE));
    }
    folder.appendChild(noteLine("openFolder"));
    if (s.portable !== true) {
      folder.appendChild(noteLine("changeFolder"));
    }
    fc.appendChild(folder);

    var log = el("div", "field");
    log.appendChild(el("p", "label-caps", "Log"));
    var lrow = el("div", "row");
    lrow.appendChild(el("span", "path", str(s.logPath)));
    lrow.appendChild(button("openLog", "bsmall", "Open log", "Opening", function () {
      run("openLog", "openLog", undefined, function () {});
    }));
    lrow.appendChild(changeButton("changeLog", changeLog));
    log.appendChild(lrow);
    if (str(s.logError)) {
      log.appendChild(el("p", "note error", str(s.logError)));
    }
    log.appendChild(el("p", "note", LOG_FOLDER_NOTE));
    log.appendChild(noteLine("openLog"));
    log.appendChild(noteLine("changeLog"));
    fc.appendChild(log);
    fc.appendChild(logDetailField(s));
    fc.appendChild(logLimitField(s));
    files.appendChild(fc);

    // The cards of each tab, in the order they show. A card left out today
    // (the battery while no device offers one, Devices while Commander has
    // no device module) stays out; a tab left without cards is not shown,
    // as the KB7's Screen tab without its script.
    var blocks = {
      general: [general, look, batterySection(s)],
      devices: [devicesSection()],
      games: [switchingSection(s)],
      plugins: [pluginsSection()],
      files: [files]
    };
    var shown = SETTINGS_TABS.filter(function (t) {
      blocks[t.id] = blocks[t.id].filter(Boolean);
      return blocks[t.id].length > 0;
    });
    if (!shown.some(function (t) {
      return t.id === app.settingsTab;
    })) {
      app.settingsTab = shown[0].id;
    }
    // A tab whose cards hold an error note shows the problem mark after its
    // name, so a failure is seen from the other tabs too.
    shown = shown.map(function (t) {
      return { id: t.id, label: t.label, problem: problemIn(blocks[t.id]) };
    });
    // The title, the row of tabs as on a device page, then the cards of the
    // tab that shows in rows.
    out.push(tabBar("Settings", shown, app.settingsTab, function (id) {
      app.settingsTab = id;
      render();
    }));
    var panel = settingsGrid(blocks[app.settingsTab]);
    panel.classList.add("tabpanel");
    panel.id = "tabpanel-Settings";
    panel.setAttribute("role", "tabpanel");
    panel.setAttribute("aria-labelledby", "tab-Settings-" + app.settingsTab);
    out.push(panel);
    return out;
  }

  var FOLDER_QUESTION = "Use this folder for Commander's settings?";
  var FOLDER_COPY = ["Commander copies its current settings to this folder and then restarts."];
  var FOLDER_HAS = [
    "This folder already has Commander settings.",
    "Commander switches to them and then restarts.",
    "Your current settings stay in the old folder."
  ];
  var FOLDER_RESTART = "Restart Commander";
  var FOLDER_FAIL = "Could not copy Commander's settings to this folder.";
  var LOG_FOLDER_FAIL = "Could not use this folder for the log.";
  var RESTART_FAIL = "Could not restart Commander.";
  var OLD_FOLDER = "Commander keeps using the old folder.";
  var FOLDER_REASONS = {
    denied: "Windows doesn't let Commander write to this folder.",
    gone: "This folder doesn't exist anymore.",
    full: "The drive is full.",
    exists: "This folder already has a file with one of Commander's file names.",
    inside: "This folder is inside Commander's current configuration folder.",
    same: "This is already Commander's configuration folder.",
    inUse: "Another program has one of Commander's files open.",
    restart: "Windows didn't let Commander start again."
  };
  var FOLDER_UNEXPECTED = "Something unexpected went wrong. Commander's log has the details.";
  var LOG_FOLDER_NOTE = "New log entries go to the folder you choose. The old log stays where it is.";

  var folderAskDlg = null;

  function sameFolder(a, b) {
    function norm(p) {
      return str(p).replace(/[\\/]+$/, "").toLowerCase();
    }
    return norm(a) === norm(b);
  }

  function folderOf(path) {
    return str(path).replace(/[\\/][^\\/]*$/, "");
  }

  function changeButton(key, onClick) {
    var b = button(key, "bsmall", "Change", "Choosing", onClick);
    if (app.busy[key + ":run"]) {
      b.setAttribute("aria-busy", "true");
      b.setAttribute("aria-disabled", "true");
    }
    return b;
  }

  function pickFolder(key, then) {
    if (app.busy[key] || app.busy[key + ":run"]) {
      return;
    }
    app.busy[key] = true;
    delete app.notes[key];
    render();
    call("__pickFolder").then(function (res) {
      app.busy[key] = false;
      render();
      var dir = str(res && res.path);
      if (dir) {
        then(dir);
      }
    }, function (err) {
      app.busy[key] = false;
      setNote(key, plainError("Could not open the file dialog", err), true);
      render();
    });
  }

  function folderFail(lead, err, retry) {
    var code = plainText(err);
    var reason = Object.prototype.hasOwnProperty.call(FOLDER_REASONS, code) ? FOLDER_REASONS[code] : FOLDER_UNEXPECTED;
    failEnd([code === "restart" ? RESTART_FAIL : lead, reason, OLD_FOLDER], retry);
  }

  function changeFolder() {
    pickFolder("changeFolder", function (dir) {
      if (app.settings && sameFolder(dir, app.settings.folder)) {
        folderFail(FOLDER_FAIL, "same", changeFolder);
        return;
      }
      askFolder(dir);
    });
  }

  function askFolder(dir) {
    call("folderInfo", { dir: dir }).then(function (res) {
      if (!folderAskDlg) {
        folderAskDlg = window.CommanderGames.askDialog(el);
      }
      var back = document.querySelector('[data-key="changeFolder"]');
      folderAskDlg.open(FOLDER_QUESTION, FOLDER_RESTART, back, function () {
        useFolder(dir);
      }, [dir].concat(res && res.hasSettings === true ? FOLDER_HAS : FOLDER_COPY));
    }, function (err) {
      folderFail(FOLDER_FAIL, err, changeFolder);
    });
  }

  function useFolder(dir) {
    app.busy["changeFolder:run"] = true;
    render();
    call("changeFolder", { dir: dir }).then(function () {
      app.busy["changeFolder:run"] = false;
    }, function (err) {
      app.busy["changeFolder:run"] = false;
      render();
      folderFail(FOLDER_FAIL, err, changeFolder);
    });
  }

  function changeLog() {
    pickFolder("changeLog", useLogFolder);
  }

  function useLogFolder(dir) {
    if (!app.settings || sameFolder(dir, folderOf(app.settings.logPath))) {
      return;
    }
    app.busy["changeLog:run"] = true;
    render();
    call("changeLogFolder", { dir: dir }).then(function (result) {
      app.busy["changeLog:run"] = false;
      if (result && result.folder === undefined && app.settings) {
        app.settings.logPath = str(result.logPath);
      } else {
        setSettings(result);
      }
      render();
    }, function (err) {
      app.busy["changeLog:run"] = false;
      render();
      folderFail(LOG_FOLDER_FAIL, err, changeLog);
    });
  }

  // problemIn is the text of the first error note that the cards hold, by
  // its line or by the control it belongs to, or "" when they hold none.
  function problemIn(cards) {
    var found = "";
    Object.keys(app.notes).forEach(function (key) {
      var n = app.notes[key];
      if (found || !n || !n.error || !n.text) {
        return;
      }
      var line = noteEls[key];
      var held = cards.some(function (c) {
        if (line && c.contains(line)) {
          return true;
        }
        return Array.prototype.some.call(c.querySelectorAll("[data-key]"), function (e) {
          return e.getAttribute("data-key") === key;
        });
      });
      if (held) {
        found = n.text;
      }
    });
    return found;
  }

  // The tabs of the Settings page, in their order.
  var SETTINGS_TABS = [
    { id: "general", label: "General" },
    { id: "devices", label: "Devices" },
    { id: "games", label: "Game profiles" },
    { id: "plugins", label: "Plugins" },
    { id: "files", label: "Logging and files" }
  ];

  // The texts of the log settings in the Files card, as approved for "Log
  // detail" and "Maximum log size".
  var LOG_DETAIL = "Log detail";
  var LOG_DETAIL_NOTE = "Detailed also writes what was saved and what was sent to each device. Choose it when something goes wrong, so the log shows what happened.";
  var LOG_LIMIT = "Maximum log size";
  var LOG_LIMIT_NOTE = "When the logs reach this size, Commander deletes the oldest part.";
  var LOG_NO_LIMIT = "No limit";
  var LOG_USED_LESS = "Less than 1 MB used for logs";

  function logMB(n) {
    return n + " MB";
  }

  function logUsed(n) {
    return n > 0 ? n + " MB used for logs" : LOG_USED_LESS;
  }

  // The range of "Maximum log size" in whole MB, as Commander takes it.
  var LOG_MIN = 2;
  var LOG_MAX = 128;

  // logDetailField is the choice of the log's level, as the Theme's.
  function logDetailField(s) {
    var f = el("div", "field");
    var label = el("p", "label-caps", LOG_DETAIL);
    label.id = "log-detail-label";
    f.appendChild(label);
    var seg = el("div", "seg");
    seg.setAttribute("role", "group");
    seg.setAttribute("aria-labelledby", "log-detail-label");
    seg.setAttribute("aria-describedby", "log-detail-hint");
    if (app.busy.logDetail) {
      seg.setAttribute("aria-busy", "true");
    }
    var level = s.logDetail === "detailed" ? "detailed" : "normal";
    [["normal", "Normal"], ["detailed", "Detailed"]].forEach(function (o) {
      var b = el("button", "", o[1]);
      b.type = "button";
      b.setAttribute("data-key", "logDetail:" + o[0]);
      b.setAttribute("aria-pressed", level === o[0] ? "true" : "false");
      if (app.busy.logDetail) {
        b.setAttribute("aria-disabled", "true");
      }
      b.addEventListener("click", function () {
        var now = app.settings && app.settings.logDetail === "detailed" ? "detailed" : "normal";
        if (!app.busy.logDetail && now !== o[0]) {
          saveSetting("logDetail", { logDetail: o[0] });
        }
      });
      seg.appendChild(b);
    });
    f.appendChild(seg);
    var hint = el("p", "note", LOG_DETAIL_NOTE);
    hint.id = "log-detail-hint";
    f.appendChild(hint);
    f.appendChild(noteLine("logDetail"));
    return f;
  }

  // saveLogLimit saves the limit; a value chosen while the last one is
  // still being saved goes once that answered, so arrow keys pressed in a
  // row end at the last one.
  function saveLogLimit(v) {
    app.logLimitDraft = v;
    if (app.busy.logLimit) {
      return;
    }
    run("logLimit", "saveSettings", { logLimitMB: v }, function (result) {
      setSettings(result);
      setNote("logLimit", "Saved", false);
      var next = app.logLimitDraft;
      app.logLimitDraft = undefined;
      if (typeof next === "number" && result && next !== result.logLimitMB) {
        saveLogLimit(next);
      }
    });
  }

  // logLimitField is the slider of the logs' limit, "No limit" under it,
  // the hint and what the logs take now.
  function logLimitField(s) {
    var f = el("div", "field");
    var label = el("p", "label-caps", LOG_LIMIT);
    label.id = "log-limit-label";
    f.appendChild(label);
    var saved = typeof s.logLimitMB === "number" ? s.logLimitMB : 4;
    var v = app.busy.logLimit && typeof app.logLimitDraft === "number" ? app.logLimitDraft : saved;
    var row = el("div", "row");
    var range = el("input", "brange");
    range.type = "range";
    range.min = String(LOG_MIN);
    range.max = String(LOG_MAX);
    range.step = "1";
    range.value = String(v);
    range.id = "log-limit";
    range.setAttribute("data-key", "logLimit");
    range.setAttribute("aria-labelledby", "log-limit-label");
    range.setAttribute("aria-describedby", "log-limit-hint");
    range.setAttribute("aria-valuetext", logMB(v));
    range.disabled = s.logNoLimit === true;
    if (app.busy.logLimit) {
      range.setAttribute("aria-busy", "true");
    }
    var val = el("span", "bconfirm-val", logMB(v));
    range.addEventListener("input", function () {
      var n = parseInt(range.value, 10);
      if (n >= LOG_MIN && n <= LOG_MAX) {
        val.textContent = logMB(n);
        range.setAttribute("aria-valuetext", logMB(n));
      }
    });
    range.addEventListener("change", function () {
      var n = parseInt(range.value, 10);
      if (n >= LOG_MIN && n <= LOG_MAX && app.settings && !app.settings.logNoLimit) {
        saveLogLimit(n);
      }
    });
    row.appendChild(range);
    row.appendChild(val);
    f.appendChild(row);
    var check = el("label", "bcheck");
    var box = el("input");
    box.type = "checkbox";
    box.id = "log-no-limit";
    box.checked = s.logNoLimit === true;
    box.setAttribute("data-key", "logNoLimit");
    box.setAttribute("aria-describedby", "log-limit-hint");
    if (app.busy.logNoLimit) {
      box.setAttribute("aria-busy", "true");
    }
    box.addEventListener("change", function () {
      if (app.busy.logNoLimit || !app.settings) {
        box.checked = !!(app.settings && app.settings.logNoLimit);
        return;
      }
      saveSetting("logNoLimit", { logNoLimit: box.checked });
    });
    check.appendChild(box);
    check.appendChild(el("span", "", LOG_NO_LIMIT));
    f.appendChild(check);
    var hint = el("p", "note", LOG_LIMIT_NOTE);
    hint.id = "log-limit-hint";
    f.appendChild(hint);
    f.appendChild(el("p", "note", logUsed(typeof s.logUsedMB === "number" ? s.logUsedMB : 0)));
    f.appendChild(noteLine("logLimit"));
    f.appendChild(noteLine("logNoLimit"));
    return f;
  }

  // settingsGrid puts the cards of the Settings page in rows, in the order
  // they come, which is also the order of the focus: two short cards (class
  // half) beside each other, every other card over the full width. A short
  // card without a partner has the row to itself.
  function settingsGrid(cards) {
    var grid = el("div", "sgrid");
    var pair = null;
    cards.forEach(function (c) {
      if (!c.classList.contains("half")) {
        pair = null;
        grid.appendChild(c);
        return;
      }
      if (!pair || pair.children.length === 2) {
        pair = el("div", "spair");
        grid.appendChild(pair);
      }
      pair.appendChild(c);
    });
    return grid;
  }

  var DEVICES_NOTE = "Commander only looks for the devices switched on here. A device switched off is not used and does not appear anywhere else in the window.";

  // switchedOffLine is the line under the switch of a device module that
  // is off, naming the device as the sidebar does: "the G703", "My board".
  function switchedOffLine(id) {
    return "Switched off. Commander does not look for " + deviceInSentence(id) + ".";
  }

  // The question before the KB7 is switched off, as approved in
  // docs/design/device-modules.md. The other devices have none. Its first
  // sentence is the dialog's title, the one after it its body.
  function kb7OffQuestion() {
    return "Switch off " + deviceInSentence("kb7") + "?";
  }
  var KB7_OFF_QUESTION_MORE = "Commander stops using it, and it shows its stored lighting.";

  // deviceAskDlg is the dialog over the window that asks the question, made
  // the first time it is needed; the section stays as it is.
  var deviceAskDlg = null;
  // The data-key of the switch that opened it: a redraw while it is open
  // replaces the switch, so the focus goes to the one in the page then.
  var deviceAskKey = "";

  function askDevice(m, back) {
    if (!deviceAskDlg) {
      deviceAskDlg = window.CommanderGames.askDialog(el);
      deviceAskDlg.node.addEventListener("close", function () {
        var key = deviceAskKey;
        deviceAskKey = "";
        var now = key ? document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]') : null;
        if (now && document.activeElement !== now) {
          now.focus();
        }
      });
    }
    deviceAskKey = str(back.getAttribute("data-key"));
    deviceAskDlg.open(kb7OffQuestion(), "Switch off", back, function () {
      setDevice(m, false);
    }, KB7_OFF_QUESTION_MORE);
  }

  // followDeviceAsk keeps the question in step with the page after a
  // redraw, as the box under the switch was: it goes once the KB7's switch
  // is not in the page or reads Off, and Switch off waits while the switch
  // is busy.
  function followDeviceAsk() {
    if (!deviceAskDlg || !deviceAskDlg.isOpen()) {
      return;
    }
    var sw = deviceAskKey ? document.querySelector('[data-key="' + deviceAskKey.replace(/["\\]/g, "") + '"]') : null;
    if (!sw || sw.getAttribute("aria-checked") !== "true") {
      deviceAskDlg.close();
      return;
    }
    deviceAskDlg.hold(sw.getAttribute("aria-busy") === "true");
  }

  // setDevice switches the device module m on or off.
  function setDevice(m, on) {
    var key = "device:" + m.id;
    leads[key] = "Could not save";
    run(key, "setDevice", { id: m.id, on: on }, function (res) {
      if (res && Array.isArray(res.modules) && app.state) {
        app.state.modules = res.modules;
      }
      if (res && res.ok === false) {
        setNote(key, str(res.error), true);
      }
      // What the battery setting and "Follow the profile of" offer comes
      // from the devices that are switched on.
      loadSettings("settings");
    });
  }

  // devicesSection is a switch per device module built in, labeled with
  // the device's name as the sidebar shows it (cut with "..." when it does
  // not fit, in full on hover), with the device page's lead line under it,
  // which names the product, or the line that it is off. Left out while
  // Commander has no device module.
  function devicesSection() {
    var list = app.state && Array.isArray(app.state.modules) ? app.state.modules : [];
    if (list.length === 0) {
      return null;
    }
    var sec = el("section", "section cols");
    sec.appendChild(el("h2", "", "Devices"));
    var card = el("div", "card");
    card.appendChild(el("p", "note", DEVICES_NOTE));
    list.forEach(function (m) {
      var key = "device:" + m.id;
      var name = deviceName(m.id);
      var f = el("div", "field plugin");
      var row = el("div", "row");
      var sw = el("button", "toggle");
      sw.type = "button";
      sw.setAttribute("role", "switch");
      sw.setAttribute("data-key", key);
      sw.setAttribute("aria-checked", m.on ? "true" : "false");
      sw.setAttribute("aria-label", name);
      if (app.busy[key]) {
        sw.setAttribute("aria-busy", "true");
        sw.setAttribute("aria-disabled", "true");
      }
      var track = el("span", "track");
      track.appendChild(el("span", "knob"));
      sw.appendChild(track);
      sw.appendChild(el("span", "", m.on ? "On" : "Off"));
      sw.addEventListener("click", function () {
        if (app.busy[key]) {
          return;
        }
        if (m.on && m.id === "kb7") {
          delete app.notes[key];
          render();
          askDevice(m, sw);
          return;
        }
        setDevice(m, !m.on);
      });
      var label = el("span", "plugin-name device-name", name);
      label.title = name;
      row.appendChild(label);
      row.appendChild(sw);
      f.appendChild(row);
      f.appendChild(el("p", "note", m.on ? str(m.lead) : switchedOffLine(m.id)));
      f.appendChild(noteLine(key));
      card.appendChild(f);
    });
    sec.appendChild(card);
    return sec;
  }

  function setUpdate(result) {
    if (result && typeof result === "object") {
      updateGen += 1;
      app.update = result;
      app.updateError = "";
    }
  }

  // loadUpdate fetches what is on offer. With onPage, the answer counts
  // only while that page is still open.
  function loadUpdate(onPage) {
    var gen = updateGen;
    call("update").then(function (result) {
      if ((onPage && app.page !== onPage) || gen !== updateGen) {
        return;
      }
      setUpdate(result);
      render();
    }, function (err) {
      if ((onPage && app.page !== onPage) || gen !== updateGen) {
        return;
      }
      app.updateError = err.message;
      render();
    });
  }

  function updatesPage() {
    var st = app.state || {};
    var u = app.update;
    var version = (u && str(u.current)) || str(st.version);
    var out = head("Updates");
    var sec = el("section", "section");
    var card = el("div", "card");
    card.appendChild(el("p", "version", "Commander " + version));
    if (u && str(u.updated)) {
      card.appendChild(el("p", "", str(u.updated)));
    }

    var dev = u && u.current === "dev";
    if (dev) {
      card.appendChild(el("p", "", "This is a development build; it does not look for updates."));
    }
    if (!dev) {
      card.appendChild(button("checkUpdate", "bsmall", "Check now", "Checking", function () {
        run("checkUpdate", "checkUpdate", undefined, function (result) {
          setUpdate(result);
          if (!(result && str(result.available)) && !(result && result.current === "dev")) {
            setNote("checkUpdate", "Commander is up to date.", false);
          }
        });
      }));
      card.appendChild(noteLine("checkUpdate"));
    }
    if (app.updateError) {
      card.appendChild(el("p", "note error", plainError("Could not check for updates", app.updateError)));
    }

    if (u && str(u.available)) {
      var offer = el("div", "offer");
      offer.appendChild(el("p", "", "Commander " + u.available + " is available"));
      offer.appendChild(button("installUpdate", "btn primary", "Update", "Updating", function () {
        run("installUpdate", "installUpdate", undefined, setUpdate);
      }));
      offer.appendChild(noteLine("installUpdate"));
      card.appendChild(offer);
    }
    sec.appendChild(card);
    out.push(sec);
    return out;
  }

  function renderMain() {
    var page = app.page;
    var out;
    if (!app.state) {
      out = [el("p", "note error", app.stateError ? plainError(NO_COMMANDER, app.stateError) : "Connecting to Commander")];
    } else if (gameIdOf(page) !== null) {
      out = gamePage(gameIdOf(page));
    } else if (page === "settings") {
      out = settingsPage();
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
      app.page = homePage();
      if (app.page === "settings") {
        // Settings is the home page while no device is listed: it opens on
        // the tab where the devices are switched on.
        app.settingsTab = "devices";
      }
      renderMain();
      return;
    }
    // First what the user has to know when the work dialog gave up.
    drawWorkSilent();
    out.unshift(workSilent);
    // The save bar comes last in every page and sticks to its bottom.
    drawRestSaved();
    out.push(restSaved);
    out.push(saveBar);
    drawSaveBar();
    var top = main.scrollTop;
    window.CommanderCommon.replaceKeeping(main, out);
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
    followDeviceAsk();
    Object.keys(modulePgs).forEach(function (id) {
      var pg = modulePgs[id];
      if (out.indexOf(pg.node) < 0) {
        pg.stopRecording();
      }
    });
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
  // ends (buttons.js dragSignal), and redraws wait for it the same way.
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

  // Files dragged in from outside are refused: dropped on the page they
  // would make the browser open them in place of Commander. Drags that
  // start on the page itself carry no files and are left alone.
  function carriesFiles(e) {
    var types = e.dataTransfer ? e.dataTransfer.types : null;
    return !!types && Array.prototype.indexOf.call(types, "Files") >= 0;
  }
  window.addEventListener("dragover", function (e) {
    if (carriesFiles(e)) {
      e.preventDefault();
      e.dataTransfer.dropEffect = "none";
    }
  });
  window.addEventListener("drop", function (e) {
    if (carriesFiles(e)) {
      e.preventDefault();
    }
  });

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
    renderTop();
    renderMain();
    syncNotes();
    renderNav();
    watchHeight();
    if (key) {
      var again = document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
      if (!again && key.indexOf("notice:") === 0) {
        // The notice went away with the choice: the focus goes to the tabs.
        again = document.getElementById("tab-" + app.tab);
      }
      if (again) {
        again.focus({ preventScroll: true });
      }
    }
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
      if (work.up) {
        return;
      }
      saveAll();
    }
  });
  dark.addEventListener("change", function () {
    applyTheme();
  });
  applyTheme();
  if (window.CommanderButtons) {
    editor = window.CommanderButtons.create({
      call: call, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
      atRest: atRest, targets: buttonTargets, plugins: plugins, games: gameProfileNames, names: NAMES,
      // A button moved or copied to another KB7 profile: the page goes to
      // that profile, unless another tab has unsaved changes, which a
      // switch would drop (its Buttons editor keeps its own). Says whether
      // it went.
      onPlaced: function (p) {
        if (dirtyEditors().some(function (e) { return e.ed !== editor; })) {
          return false;
        }
        app.kb7Want = -1;
        app.kb7Profile = p;
        kb7Editors().forEach(function (e) {
          e.ed.show(p);
        });
        render();
        return true;
      }
    });
  }
  if (window.CommanderLighting) {
    lighting = window.CommanderLighting.create({
      call: call, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
      atRest: atRest, plugins: plugins, names: NAMES
    });
  }
  if (window.CommanderGames) {
    game = window.CommanderGames.create({
      call: call, el: el, plainError: plainError, onDirtyChange: onDirtyChange,
      onSaved: gameSaved, onDeleted: gameDeleted, openProfile: openProfile,
      whenSaved: whenSaved, listed: listed, names: NAMES,
      // Desktop's name as the sidebar shows it, for its page's heading.
      desktopName: function () {
        return gameProfileNames()[0];
      }
    });
  }
  if (window.CommanderProfile) {
    mixer = window.CommanderProfile.createMixer({ call: call, el: el, plainError: plainError, names: NAMES });
    profileEd = window.CommanderProfile.create({
      call: call, el: el, plainError: plainError, sentences: sentences, onDirtyChange: onDirtyChange,
      whenSaved: whenSaved, onDuplicated: profileMade, onDeleted: profileGone,
      atRest: atRest, names: NAMES,
      state: function () {
        return app.state;
      }
    });
  }
  if (window.CommanderScreen) {
    screenEd = window.CommanderScreen.create({
      call: call, el: el, plainError: plainError, onDirtyChange: onDirtyChange, names: NAMES, savedLater: savedLaterText,
      state: function () {
        return app.state;
      }
    });
  }
  if (window.CommanderMouse) {
    mousePg = window.CommanderMouse.create({
      call: call, el: el, str: str, plainError: plainError, onDirtyChange: onDirtyChange,
      tabBar: tabBar, advancedTab: advancedTab, setWork: setMouseWork, keys: window.CommanderKeys,
      names: NAMES, refusedNotice: refusedNotice,
      state: function () {
        return app.state;
      }
    });
  }
  if (window.CommanderDefaults) {
    defaultsTab =window.CommanderDefaults.create({
      call: call, el: el, plainError: plainError, sentences: sentences, names: NAMES, capital: capital,
      state: function () {
        return app.state;
      },
      mark: mark,
      moved: moved,
      settleMs: SETTLE_MS
    });
  }
  document.addEventListener("mouseover", function (e) {
    var list = e.target && e.target.closest ? e.target.closest("select.binput") : null;
    if (list) {
      titleCutList(list);
    }
  });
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

  var gotState = call("state").then(function (result) {
    // A "state" event may have come first: it is newer than this answer.
    if (result && typeof result === "object" && !app.state) {
      app.state = result;
      saveEnded();
      savedState();
    }
  }, function (err) {
    app.stateError = err.message;
  });
  var gotSettings = loadSettings("");
  Promise.all([gotState, gotSettings]).then(function () {
    app.started = true;
    render();
    syncWork();
  });
  loadUpdate();
})();
