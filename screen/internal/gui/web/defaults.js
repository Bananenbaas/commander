/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The KB7 page's Advanced tab: the keyboard defaults (the keyboard as it was
// before Commander was used), restoring them, and putting the Commander
// profiles on the keyboard again. Under those it offers the keyboard's own
// factory reset, which erases everything and is asked for only after a
// question. The tab edits nothing and has nothing to save: it reads the
// defaults with one call and hands every request to Commander, which does
// the work and reports how it ended with the state.
// Built with createElement and textContent only.

(function () {
  var DEVICE = "kb7";
  var MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  // How long a request may take to show up in the state as work on the
  // keyboard before the tab stops waiting for its outcome.
  var START_MS = 10000;

  // The texts name the KB7 by the name it has now, through the window's
  // naming functions (api.names), which create takes.
  var names = null;

  // the is the KB7's name inside a sentence, The at its start.
  function the() {
    return names.inSentence(DEVICE);
  }

  function The() {
    return names.atStart(DEVICE);
  }

  function noneText() {
    return "Commander saves the default settings right before its first change to " + the() + ".";
  }

  function builtinText() {
    return "Commander has no copy of " + names.possessive(DEVICE) + " settings from before its first change, so the factory settings are the default settings.";
  }

  // A question in the dialog over the window has its first sentence as the
  // title and the sentences after it as the body.
  function askRestore() {
    return "Restore the default settings of " + the() + "?";
  }

  function askRestoreMore() {
    return "This replaces the buttons, names, and stored lighting on " + the() + " with its default settings. Pictures and backgrounds stay as they are. Commander then stops using " + the() + " until you restore your Commander settings.";
  }

  function askSave() {
    return "Save " + names.possessive(DEVICE) + " current settings as its default settings?";
  }

  var ASK_SAVE_MORE = "Your previous default settings are kept in the configuration folder.";

  function hasProfiles() {
    return The() + " has your Commander settings now.";
  }

  function resetButton() {
    return "Factory reset " + the();
  }

  function askReset() {
    return "Factory reset " + the() + "?";
  }

  function askResetMore() {
    return "This erases everything stored on " + the() + ", including what other software put on it. This can't be undone. Commander then stops using " + the() + " until you restore your Commander settings.";
  }

  // The line while Commander leaves the keyboard alone: after the defaults
  // were restored, after the keyboard was kept as it is, and after a factory
  // reset.
  function onDefaults() {
    return The() + " is on its default settings. Commander is not using it.";
  }

  function notInUse() {
    return "Commander is not using " + the() + ".";
  }

  function onFactory() {
    return The() + " is on factory settings. Commander is not using it.";
  }

  // Plain functions, no page involved.

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // dateLine turns "2026-11-29" into "29 Nov 2026"; anything else gives "".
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

  // kindLine says in words what kind of defaults they are; start: the words
  // begin the line.
  function kindLine(kind, start) {
    if (kind === "factory" || kind === "builtin") {
      return start ? "Factory settings" : "factory settings";
    }
    if (kind === "found") {
      return (start ? "The" : "the") + " settings Commander found on " + the();
    }
    return "";
  }

  // savedLine is the status line of the tab for the answer of the defaults
  // call.
  function savedLine(info) {
    if (!info || typeof info !== "object" || !info.exists) {
      return noneText();
    }
    if (info.kind === "builtin") {
      return builtinText();
    }
    var parts = [];
    var date = dateLine(info.taken);
    if (date) {
      parts.push("Saved " + date);
    }
    var kind = kindLine(info.kind, parts.length === 0);
    if (kind) {
      parts.push(kind);
    }
    if (parts.length === 0) {
      return "Commander has saved the default settings of " + the() + ".";
    }
    return parts.join(" \u00b7 ");
  }

  // restLine says what is on the keyboard while Commander leaves it alone;
  // kind is "factory" after a factory reset and "asis" when the keyboard was
  // kept as it is, and the defaults were restored otherwise.
  function restLine(rest, kind) {
    if (!rest) {
      return "";
    }
    if (kind === "factory") {
      return onFactory();
    }
    return kind === "asis" ? notInUse() : onDefaults();
  }

  var logic = {
    savedLine: savedLine,
    kindLine: kindLine,
    restLine: restLine,
    dateLine: dateLine
  };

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
    n.hidden = !text;
  }

  // The Advanced tab. api: call, el, plainError, and state() for the state
  // as Commander last gave it. refresh reads the defaults again; the page
  // calls it when the tab is selected and after every state event while the
  // tab shows. What Commander is doing on the keyboard is not said here:
  // the window shows that in its dialog over the page.

  function createDefaults(api) {
    var el = api.el;
    names = api.names;
    // capital starts a line of Commander's with a capital letter, by the
    // window's one rule: a name a user gave stays as typed.
    var capital = api.capital;

    var sd = {
      info: null, // the answer of the defaults call
      loadError: "",
      asked: null, // the button whose question is open in the dialog
      running: "", // the request whose call runs
      error: "", // why the last request did not go through
      // A request Commander took: its outcome comes with the state.
      sent: false,
      sentName: "", // which request that was
      sentAt: 0,
      sawBusy: false, // the state showed the work for it
      staleError: "", // the state's error when the request was made
      shown: "", // the state's error that the tab shows as a request's failure
      // The window's mark of that request, until the state shows that
      // Commander came to it: nothing else can be asked meanwhile.
      wait: null,
      waitTimer: 0,
      gen: 0 // counts reads, so an overtaken answer is ignored
    };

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

    // hold shows a button as it is while nothing can be asked: busy for the
    // one whose request runs, disabled for the others. It keeps the focus.
    function hold(b, off, busy) {
      if (busy) {
        b.setAttribute("aria-busy", "true");
      } else {
        b.removeAttribute("aria-busy");
      }
      if (off || busy) {
        b.setAttribute("aria-disabled", "true");
      } else {
        b.removeAttribute("aria-disabled");
      }
    }

    function section(title) {
      var sec = el("section", "section");
      sec.appendChild(el("h2", "", title));
      var card = el("div", "card");
      sec.appendChild(card);
      return { node: sec, card: card };
    }

    // Nodes, made once and kept: a redraw only changes them, so the focus
    // stays where it is.

    var node = el("div", "sedit");

    var problem = el("p", "note error");
    problem.hidden = true;

    var aboutSec = section("Defaults");
    var intro = el("p", "pline", "");
    var status = el("p", "pline");
    status.setAttribute("aria-live", "polite");
    add(aboutSec.card, intro, status);

    var toRow = el("div", "row sact");
    var toBtn = btn("Restore default settings", "btn", function () {
      askOver(askRestore(), askRestoreMore(), "Restore default settings", toBtn, function () {
        request("restoreDefaults", "Could not restore the default settings");
      });
    });
    var toHint = el("span", "shint", "");
    toHint.id = "sd-to-hint";
    toBtn.setAttribute("aria-describedby", "sd-to-hint");
    add(toRow, toBtn, toHint);

    var rest = el("div", "srest");
    rest.hidden = true;
    var restText = el("p", "pline");
    var onRow = el("div", "row sact");
    var onBtn = btn("Restore Commander settings", "btn primary", function () {
      if (!blocked()) {
        request("putProfilesBack", "Could not restore the Commander settings");
      }
    });
    var onHint = el("span", "shint", "");
    onHint.id = "sd-on-hint";
    onBtn.setAttribute("aria-describedby", "sd-on-hint");
    add(onRow, onBtn, onHint);
    add(rest, restText, onRow);

    var failure = el("p", "note error");
    failure.setAttribute("aria-live", "polite");
    failure.hidden = true;

    var foot = el("div", "sfoot");
    var pictures = el("p", "pline", "Pictures and backgrounds aren't part of the default settings.");
    var saveBtn = btn("Save as default settings", "linkbtn", function () {
      askOver(askSave(), saveMore(), "Save as default settings", saveBtn, function () {
        request("saveDefaultsAgain", "Could not save the default settings");
      });
    });
    add(foot, pictures, saveBtn);

    // The factory reset, under everything else: it is the keyboard's own
    // reset and erases more than Commander ever wrote. Its button only
    // opens the question, whose button that goes on is red.
    var resetSec = section("Factory reset");
    var resetIntro = el("p", "pline", "");
    var resetRow = el("div", "row sact");
    var resetBtn = btn("", "bsmall danger", function () {
      askOver(askReset(), askResetMore(), resetButton(), resetBtn, function () {
        request("factoryReset", "Could not factory reset " + the(), { confirmed: true });
      }, true);
    });
    add(resetRow, resetBtn);
    add(resetSec.card, resetIntro, resetRow);

    // Each card holds its own buttons and lines, in this order; the factory
    // reset is the card under the others.
    add(aboutSec.card, toRow, rest, failure, foot);
    add(node, problem, aboutSec.node, resetSec.node);

    // What Commander says now

    function state() {
      var st = typeof api.state === "function" ? api.state() : null;
      return st && typeof st === "object" ? st : null;
    }

    // flag is a yes or no the state carries for the keyboard; while the
    // state does not have it, the answer of the defaults call is used.
    function flag(name) {
      var st = state();
      var kb = st && st.keyboard && typeof st.keyboard === "object" ? st.keyboard : null;
      if (kb && typeof kb[name] === "boolean") {
        return kb[name];
      }
      return !!(sd.info && sd.info[name]);
    }

    // restKind is how Commander came to leave the keyboard alone, as the
    // state gives it: "defaults", "asis", "factory" or "".
    function restKind() {
      var st = state();
      var kb = st && st.keyboard && typeof st.keyboard === "object" ? st.keyboard : null;
      if (kb && typeof kb.restKind === "string") {
        return kb.restKind;
      }
      return str(sd.info && sd.info.restKind);
    }

    // busy: Commander works on the keyboard now.
    function busy() {
      var st = state();
      if (st && typeof st.phase === "string") {
        return st.phase === "applying";
      }
      return !!(sd.info && sd.info.busy);
    }

    // blocked: nothing can be asked now.
    function blocked() {
      return !!sd.running || !!sd.wait || busy();
    }

    // active is the request whose button shows as busy: the one whose call
    // runs, or the one Commander took and the state does not show yet.
    function active() {
      return sd.running || (sd.wait ? sd.sentName : "");
    }

    // settled ends the wait for the state to show a request.
    function settled() {
      sd.wait = null;
      if (sd.waitTimer) {
        clearTimeout(sd.waitTimer);
        sd.waitTimer = 0;
      }
    }

    // waitFor keeps the tab from asking anything until the state has moved
    // from the mark m of a request Commander took, or for api.settleMs when
    // it never does: Commander drops a request that no longer applies
    // without a word.
    function waitFor(m) {
      settled();
      if (!m || typeof api.moved !== "function") {
        return;
      }
      sd.wait = m;
      sd.waitTimer = setTimeout(function () {
        sd.waitTimer = 0;
        sd.wait = null;
        draw();
      }, api.settleMs || 15000);
      settle();
    }

    function settle() {
      if (sd.wait && api.moved(sd.wait)) {
        settled();
      }
    }

    // Drawing

    function draw() {
      var atRest = flag("rest");
      var off = blocked();
      // The lines and buttons that name the KB7, by the name it has now.
      setText(intro, "Default settings: what Restore default settings puts back on " + the() + ".");
      setText(toHint, "Commander stops using " + the() + " until you restore your Commander settings.");
      setText(onHint, "Restores your buttons, names, lighting, and pictures on " + the() + ".");
      setText(resetIntro, "Erases everything on " + the() + ", including buttons, names, lighting effects, pictures, and backgrounds, and restores its factory settings.");
      setText(resetBtn, resetButton());
      setText(problem, sd.loadError);
      setText(status, sd.info ? savedLine(sd.info) : (sd.loadError ? "" : "Reading the default settings"));

      // A button that opened a question is busy while its request runs, as
      // the question's own button was.
      var now = active();
      hold(toBtn, off && now !== "restoreDefaults", now === "restoreDefaults");

      // The button goes away once Commander uses the keyboard again: the
      // focus moves on rather than getting lost.
      if (!atRest && document.activeElement === onBtn) {
        toBtn.focus();
      }
      rest.hidden = !atRest;
      setText(restText, restLine(atRest, restKind()));
      hold(onBtn, off && now !== "putProfilesBack", now === "putProfilesBack");

      setText(failure, sd.error);

      hold(saveBtn, off && now !== "saveDefaultsAgain", now === "saveDefaultsAgain");
      hold(resetBtn, off && now !== "factoryReset", now === "factoryReset");
      followAsk(off);
    }

    // saveMore is what the question before saving the defaults again says
    // after it. The Commander profiles become the defaults when they are
    // what is on the keyboard: said only when that is so.
    function saveMore() {
      var has = !flag("rest") && !flag("changed") && !!(sd.info && sd.info.exists);
      return ASK_SAVE_MORE + (has ? " " + hasProfiles() : "");
    }

    // followAsk keeps an open question in step with the state, as the box
    // in the card was: its first button waits while nothing can be asked,
    // and the question before saving the defaults again is said anew.
    function followAsk(off) {
      if (!askDlg || !askDlg.isOpen()) {
        return;
      }
      askDlg.hold(off);
      if (sd.asked === saveBtn) {
        askDlg.setMore(saveMore());
      }
    }

    // Reading

    function load() {
      sd.gen += 1;
      var gen = sd.gen;
      api.call("defaults", { device: DEVICE }).then(function (res) {
        if (gen !== sd.gen) {
          return;
        }
        res = res && typeof res === "object" ? res : {};
        if (res.ok === false) {
          // Commander has no defaults to tell about.
          sd.info = null;
          sd.loadError = api.sentences("Could not read the default settings", str(res.error) || "The reason is unknown");
        } else {
          sd.info = res;
          sd.loadError = "";
        }
        draw();
      }, function (err) {
        if (gen !== sd.gen) {
          return;
        }
        sd.loadError = api.plainError("Could not read the default settings", err);
        draw();
      });
    }

    // own says whether the error the state carries is that of the request
    // the tab sent. Commander marks the error of work for the defaults;
    // putting the Commander profiles back is an apply, whose error has no
    // such mark.
    function own(st) {
      var from = str(st.errorFrom);
      return sd.sentName === "putProfilesBack" ? from !== "defaults" : from === "defaults";
    }

    // outcome looks in the state for how a request that Commander took has
    // ended. Once the work on the keyboard is over, the state's error is
    // why it failed, when it is this request's, and no error means it went
    // through. A request can also be turned down without any work (a
    // configuration that does not load): the state then carries the error
    // at once. An error that was there before the request is not its
    // outcome.
    function outcome() {
      if (!sd.sent) {
        return;
      }
      var st = state();
      if (!st) {
        return;
      }
      if (busy()) {
        // An error shown before the work began was not its outcome.
        sd.sawBusy = true;
        sd.error = "";
        return;
      }
      var error = own(st) ? str(st.error) : "";
      if (sd.sawBusy) {
        sd.sent = false;
        sd.error = capital(error);
        sd.shown = error;
        return;
      }
      if (error && error !== sd.staleError) {
        sd.error = capital(error);
        sd.shown = error;
      }
      if (Date.now() - sd.sentAt > START_MS) {
        // It ended without the tab seeing any work.
        sd.sent = false;
      }
    }

    // refresh takes what the state says now and reads the defaults again.
    function refresh() {
      settle();
      outcome();
      draw();
      load();
    }

    // Asking

    // askDlg is the dialog over the window that asks the tab's questions,
    // made the first time one is asked; the cards stay as they are.
    var askDlg = null;

    // askOver asks text, with more under it, in the dialog over the window.
    // goText is the button that goes on, onGo what it does, and danger gives
    // that button the look of an action that destroys. The focus starts on
    // Cancel and goes back to opener when the dialog closes.
    function askOver(text, more, goText, opener, onGo, danger) {
      if (blocked()) {
        return;
      }
      sd.error = "";
      draw();
      if (!askDlg) {
        askDlg = window.CommanderGames.askDialog(el);
        askDlg.node.addEventListener("close", function () {
          sd.asked = null;
        });
      }
      askDlg.open(text, goText, opener, onGo, more, danger);
      sd.asked = opener;
    }

    // request hands a request to Commander. Its answer only says that
    // Commander took it: the work shows in the state, and so does its end.
    // Until the state shows it, nothing else can be asked, so that a request
    // is not sent twice. extra goes with the call's arguments: the factory
    // reset's confirmed, which only its question's button sets.
    function request(name, lead, extra) {
      if (blocked()) {
        return;
      }
      var m = typeof api.mark === "function" ? api.mark() : null;
      sd.running = name;
      sd.error = "";
      sd.sent = false;
      draw();
      var done = function () {
        sd.running = "";
        draw();
        load();
      };
      var args = { device: DEVICE };
      Object.keys(extra || {}).forEach(function (k) {
        args[k] = extra[k];
      });
      api.call(name, args).then(function (res) {
        res = res && typeof res === "object" ? res : {};
        if (res.ok) {
          sd.sent = true;
          sd.sentName = name;
          sd.sentAt = Date.now();
          sd.sawBusy = false;
          // An error the tab shows already as a failure is its own: when
          // the same one comes again, it is said again.
          sd.staleError = m && m.error !== sd.shown ? m.error : null;
          waitFor(m);
        } else {
          sd.error = api.sentences(lead, str(res.error) || "The reason is unknown");
        }
        done();
      }, function (err) {
        sd.error = api.plainError(lead, err);
        done();
      });
    }

    draw();

    // leave closes an open question once the tab no longer shows.
    function leave() {
      if (askDlg) {
        askDlg.close();
      }
    }

    return { node: node, refresh: refresh, leave: leave };
  }

  window.CommanderDefaults = { create: createDefaults, logic: logic };
})();
