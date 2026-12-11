/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The KB7 page's Defaults tab: the keyboard defaults (the keyboard as it was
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

  var NONE = "Commander saves the default settings the first time it saves to the KB7.";
  var BUILTIN = "Commander did not see the KB7 before it changed it. The default settings are the factory settings.";
  // A question in the dialog over the window has its first sentence as the
  // title and the sentences after it as the body.
  var ASK_RESTORE = "Restore the default settings of the KB7?";
  var ASK_RESTORE_MORE = "The buttons, names and stored lighting go back to how they were before using Commander. Pictures and backgrounds stay as they are. Commander then stops using the KB7 until you restore your Commander settings.";
  var ASK_SAVE = "Save the KB7 as it is now as its default settings? The default settings saved before are kept in the configuration folder.";
  var HAS_PROFILES = "The KB7 has your Commander settings now.";
  var ASK_RESET = "Factory reset the KB7? Everything stored on the keyboard is erased, also what other software put on it. This cannot be undone. Commander then stops using the KB7 until you restore your Commander settings.";
  // The line while Commander leaves the keyboard alone: after the defaults
  // were restored, after the keyboard was kept as it is, and after a factory
  // reset.
  var ON_DEFAULTS = "The KB7 is on its default settings. Commander is not using it.";
  var NOT_IN_USE = "Commander is not using the KB7.";
  var ON_FACTORY = "The KB7 is on factory settings. Commander is not using it.";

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

  // kindLine says in words what kind of defaults they are.
  function kindLine(kind) {
    if (kind === "factory" || kind === "builtin") {
      return "factory settings";
    }
    if (kind === "found") {
      return "the KB7 as Commander found it";
    }
    return "";
  }

  // savedLine is the status line of the tab for the answer of the defaults
  // call.
  function savedLine(info) {
    if (!info || typeof info !== "object" || !info.exists) {
      return NONE;
    }
    if (info.kind === "builtin") {
      return BUILTIN;
    }
    var parts = [];
    var date = dateLine(info.taken);
    if (date) {
      parts.push("Saved " + date);
    }
    var kind = kindLine(info.kind);
    if (kind) {
      parts.push(kind);
    }
    if (parts.length === 0) {
      return "Commander has saved the default settings of the KB7.";
    }
    var line = parts.join(" \u00b7 ");
    return line.charAt(0).toUpperCase() + line.slice(1);
  }

  // restLine says what is on the keyboard while Commander leaves it alone;
  // kind is "factory" after a factory reset and "asis" when the keyboard was
  // kept as it is, and the defaults were restored otherwise.
  function restLine(rest, kind) {
    if (!rest) {
      return "";
    }
    if (kind === "factory") {
      return ON_FACTORY;
    }
    return kind === "asis" ? NOT_IN_USE : ON_DEFAULTS;
  }

  // refusal is the line for an answer that did not go through, with
  // Commander's sentence as it is.
  function refusal(lead, res) {
    return lead + ": " + (str(res.error) || "Commander did not say why");
  }

  // capital starts a line of Commander's with a capital letter.
  function capital(s) {
    return s ? s.charAt(0).toUpperCase() + s.slice(1) : s;
  }

  var logic = {
    savedLine: savedLine,
    kindLine: kindLine,
    restLine: restLine,
    dateLine: dateLine,
    refusal: refusal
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

  // The Defaults tab. api: call, el, plainError, and state() for the state
  // as Commander last gave it. refresh reads the defaults again; the page
  // calls it when the tab is selected and after every state event while the
  // tab shows. What Commander is doing on the keyboard is not said here:
  // the window shows that in its dialog over the page.

  function createDefaults(api) {
    var el = api.el;

    var sd = {
      info: null, // the answer of the defaults call
      loadError: "",
      asking: "", // the question that shows in its card: "", "save" or "reset"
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

    // question makes an inline question: its text, the button that goes on
    // and the button that keeps things as they are. goClass is the look of
    // the button that goes on, a plain button when left out.
    function question(name, goText, keepText, onGo, onKeep, goClass) {
      var box = el("div", "banner ask");
      box.setAttribute("role", "group");
      box.setAttribute("aria-label", name);
      box.hidden = true;
      var text = el("p", "");
      text.setAttribute("role", "alert");
      var row = el("div", "row");
      var go = btn(goText, goClass || "btn", onGo);
      var keep = btn(keepText, "btn", onKeep);
      add(row, go, keep);
      add(box, text, row);
      return { box: box, text: text, go: go, keep: keep };
    }

    // Nodes, made once and kept: a redraw only changes them, so the focus
    // stays where it is.

    var node = el("div", "sedit");

    var problem = el("p", "note error");
    problem.hidden = true;

    var aboutSec = section("Defaults");
    var intro = el("p", "pline", "Default settings: the KB7 as it was before using Commander.");
    var status = el("p", "pline");
    status.setAttribute("aria-live", "polite");
    add(aboutSec.card, intro, status);

    var toRow = el("div", "row sact");
    var toBtn = btn("Restore default settings", "btn", function () {
      askOver(ASK_RESTORE, ASK_RESTORE_MORE, "Restore default settings", toBtn, function () {
        request("restoreDefaults", "Could not restore the default settings", toBtn);
      });
    });
    var toHint = el("span", "shint", "Commander stops using the KB7 until you restore your Commander settings.");
    toHint.id = "sd-to-hint";
    toBtn.setAttribute("aria-describedby", "sd-to-hint");
    add(toRow, toBtn, toHint);

    var rest = el("div", "srest");
    rest.hidden = true;
    var restText = el("p", "pline");
    var onRow = el("div", "row sact");
    var onBtn = btn("Restore Commander settings", "btn primary", function () {
      if (!blocked()) {
        sd.asking = "";
        request("putProfilesBack", "Could not restore the Commander settings", onBtn);
      }
    });
    var onHint = el("span", "shint", "Restores your buttons, names, lighting and pictures on the KB7.");
    onHint.id = "sd-on-hint";
    onBtn.setAttribute("aria-describedby", "sd-on-hint");
    add(onRow, onBtn, onHint);
    add(rest, restText, onRow);

    var failure = el("p", "note error");
    failure.setAttribute("aria-live", "polite");
    failure.hidden = true;

    var foot = el("div", "sfoot");
    var pictures = el("p", "pline", "Pictures and backgrounds are not part of the default settings.");
    var saveBtn = btn("Save the KB7 as it is now as its default settings", "linkbtn", function () {
      ask("save");
    });
    add(foot, pictures, saveBtn);

    var saveAsk = question("Save the KB7 as it is now as its default settings", "Save as default settings", "Cancel", function () {
      request("saveDefaultsAgain", "Could not save the default settings", saveBtn);
    }, function () {
      keep(saveBtn);
    });

    // The factory reset, under everything else: it is the keyboard's own
    // reset and erases more than Commander ever wrote. Its button only
    // opens the question.
    var resetSec = section("Factory reset");
    var resetIntro = el("p", "pline", "Erases everything on the KB7 and restores its factory settings: buttons, names, lighting effects, pictures and backgrounds.");
    var resetRow = el("div", "row sact");
    var resetBtn = btn("Factory reset the KB7", "bsmall danger", function () {
      ask("reset");
    });
    add(resetRow, resetBtn);
    add(resetSec.card, resetIntro, resetRow);

    var resetAsk = question("Factory reset the KB7", "Factory reset", "Cancel", function () {
      request("factoryReset", "Could not factory reset the KB7", resetBtn);
    }, function () {
      keep(resetBtn);
    }, "btn danger");

    // Each card holds its own buttons, lines and questions, in this order;
    // the factory reset is the card under the others.
    add(aboutSec.card, toRow, rest, failure, foot, saveAsk.box);
    add(resetSec.card, resetAsk.box);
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
      var changed = flag("changed");
      var off = blocked();
      setText(problem, sd.loadError);
      setText(status, sd.info ? savedLine(sd.info) : (sd.loadError ? "" : "Reading the default settings"));

      hold(toBtn, off, false);
      var now = active();

      // The button goes away once Commander uses the keyboard again: the
      // focus moves on rather than getting lost.
      if (!atRest && document.activeElement === onBtn) {
        toBtn.focus();
      }
      rest.hidden = !atRest;
      setText(restText, restLine(atRest, restKind()));
      hold(onBtn, off && now !== "putProfilesBack", now === "putProfilesBack");

      setText(failure, sd.error);

      hold(saveBtn, off, false);
      saveAsk.box.hidden = sd.asking !== "save";
      // The Commander profiles become the defaults when they are what is on
      // the keyboard: said only when that is so.
      var has = !atRest && !changed && !!(sd.info && sd.info.exists);
      setText(saveAsk.text, ASK_SAVE + (has ? " " + HAS_PROFILES : ""));
      hold(saveAsk.go, off && now !== "saveDefaultsAgain", now === "saveDefaultsAgain");
      hold(saveAsk.keep, !!sd.running, false);

      hold(resetBtn, off, false);
      resetAsk.box.hidden = sd.asking !== "reset";
      setText(resetAsk.text, ASK_RESET);
      hold(resetAsk.go, off && now !== "factoryReset", now === "factoryReset");
      hold(resetAsk.keep, !!sd.running, false);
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
          sd.loadError = refusal("Could not read the default settings", res);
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

    function ask(what) {
      if (blocked()) {
        return;
      }
      sd.asking = what;
      sd.error = "";
      draw();
      // The focus goes to the button that changes nothing.
      var keeps = { save: saveAsk.keep, reset: resetAsk.keep };
      keeps[what].focus();
    }

    // askDlg is the dialog over the window that asks the tab's questions,
    // made the first time one is asked; the cards stay as they are.
    var askDlg = null;

    // askOver asks text, with more under it, in the dialog over the window.
    // goText is the button that goes on, onGo what it does; the focus goes
    // back to opener when the dialog closes.
    function askOver(text, more, goText, opener, onGo) {
      if (blocked()) {
        return;
      }
      sd.asking = "";
      sd.error = "";
      draw();
      if (!askDlg) {
        askDlg = window.CommanderGames.askDialog(el);
      }
      askDlg.open(text, goText, opener, onGo, more);
    }

    // keep closes a question without doing anything; the focus goes back to
    // the button that opened it.
    function keep(opener) {
      if (sd.running) {
        return;
      }
      sd.asking = "";
      draw();
      opener.focus();
    }

    // request hands a request to Commander. Its answer only says that
    // Commander took it: the work shows in the state, and so does its end.
    // Until the state shows it, nothing else can be asked, so that a request
    // is not sent twice.
    function request(name, lead, opener) {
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
        if (sd.asking) {
          sd.asking = "";
          draw();
          opener.focus();
        } else {
          draw();
        }
        load();
      };
      api.call(name, { device: DEVICE }).then(function (res) {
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
          sd.error = refusal(lead, res);
        }
        done();
      }, function (err) {
        sd.error = api.plainError(lead, err);
        done();
      });
    }

    draw();

    return { node: node, refresh: refresh };
  }

  window.CommanderDefaults = { create: createDefaults, logic: logic };
})();
