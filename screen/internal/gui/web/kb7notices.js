/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var deviceAtStart = o.deviceAtStart;
    var working = o.working;
    var moved = o.moved;
    var mark = o.mark;
    var call = o.call;
    var SETTLE_MS = o.SETTLE_MS;
    var noticeFail = o.noticeFail;
    var deviceInSentence = o.deviceInSentence;
    var TRY_AGAIN = o.TRY_AGAIN;
    var saveFailLead = o.saveFailLead;
    var plainError = o.plainError;
    var keyboard = o.keyboard;
    var owedLine = o.owedLine;
    var str = o.str;
    var stateNow = o.stateNow;
    var kb7Mark = o.kb7Mark;
    var oneSentence = o.oneSentence;
    var capitalFirst = o.capitalFirst;
    var deviceName = o.deviceName;
    var ERROR = o.ERROR;
    var refusedLines = o.refusedLines;
    var noAnswerText = o.noAnswerText;
    var replugHelp = o.replugHelp;

    var choices = {
      noticeRunning: "", // the call of the changed-keyboard notice that runs
      noticeAsked: false, // Commander took a choice made in the notice
      noticeWait: null, // the mark of that choice, until the state shows it
      noticeStale: "", // the state's error when the choice was made; null once its work showed
      noticeShown: "", // the state's error that shows under the notice's buttons
      owedRunning: false, // the Try again of the notice of a save not on the KB7 yet runs
      owedWait: null, // the mark of that Try again, until the state shows it
      owedError: ""
    };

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
      unfinished: "Commander's last change to it didn't finish."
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

    // noticeSettled ends the wait for the state to show a choice.
    function noticeSettled() {
      choices.noticeWait = null;
      if (noticeTimer) {
        clearTimeout(noticeTimer);
        noticeTimer = 0;
      }
    }

    // noticeState looks at a state that just arrived, or at the state as it
    // is when Commander has answered: the work for a choice shows, and the
    // wait for it ends once the state has moved.
    function noticeState() {
      if ((choices.noticeRunning || choices.noticeAsked) && working()) {
        // What the state says about an error from here on is the outcome of
        // this work, not a leftover.
        choices.noticeStale = null;
      }
      if (choices.noticeWait && moved(choices.noticeWait)) {
        noticeSettled();
      }
    }

    // noticeChoice hands the user's choice to Commander; how it ends comes
    // with the state. Once Commander took it, the buttons stay busy until
    // the state shows it, or for SETTLE_MS when it never does.
    function noticeChoice(name, lead) {
      if (choices.noticeRunning || choices.noticeWait || working()) {
        return;
      }
      var m = mark();
      noticeLast = { name: name, lead: lead };
      choices.noticeRunning = name;
      choices.noticeAsked = false;
      // An error that shows under the buttons already is this notice's own:
      // when the same one comes again, it is said again.
      choices.noticeStale = m.error === choices.noticeShown ? null : m.error;
      o.render();
      call(name, { device: "kb7" }).then(function (res) {
        choices.noticeRunning = "";
        if (res && res.ok) {
          choices.noticeAsked = true;
          choices.noticeWait = m;
          noticeTimer = setTimeout(function () {
            noticeTimer = 0;
            choices.noticeWait = null;
            o.render();
          }, SETTLE_MS);
          noticeState();
        } else {
          noticeFail(name, lead, (res && res.error) || "The reason is unknown");
        }
        o.render();
      }, function (err) {
        choices.noticeRunning = "";
        noticeFail(name, lead, err);
        o.render();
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
      if (choices.owedRunning || choices.owedWait || working()) {
        return;
      }
      var m = mark();
      var lead = saveFailLead("kb7");
      choices.owedRunning = true;
      choices.owedError = "";
      o.render();
      call("saveToKB7", { device: "kb7" }).then(function (res) {
        choices.owedRunning = false;
        if (res && res.ok) {
          choices.owedWait = m;
          owedTimer = setTimeout(function () {
            owedTimer = 0;
            choices.owedWait = null;
            o.render();
          }, SETTLE_MS);
        } else {
          choices.owedError = plainError(lead, (res && res.error) || "The reason is unknown");
        }
        o.render();
      }, function (err) {
        choices.owedRunning = false;
        choices.owedError = plainError(lead, err);
        o.render();
      });
    }

    // owedState ends the wait for Try again once the state has moved.
    function owedState() {
      if (choices.owedWait && moved(choices.owedWait)) {
        choices.owedWait = null;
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
        choices.owedError = "";
        return false;
      }
      // Only a real change, so the notice is not announced on every redraw.
      var line = owedLine("kb7");
      if (owedText.textContent !== line) {
        owedText.textContent = line;
      }
      if (choices.owedRunning || choices.owedWait || working()) {
        owedBtn.setAttribute("aria-busy", "true");
        owedBtn.setAttribute("aria-disabled", "true");
      } else {
        owedBtn.removeAttribute("aria-busy");
        owedBtn.removeAttribute("aria-disabled");
      }
      var text = str(choices.owedError);
      if (owedNote.textContent !== text) {
        owedNote.textContent = text;
      }
      owedNote.hidden = !text;
      return true;
    }

    // drawNotice brings the bar up to date and says whether it shows.
    function drawNotice() {
      var kb = keyboard();
      if (!kb.changed || kb.rest) {
        choices.noticeAsked = false;
        choices.noticeShown = "";
        return false;
      }
      // Only a real change, so the notice is not announced on every redraw.
      var line = noticeLine(str(kb.changedBy));
      if (noticeText.textContent !== line) {
        noticeText.textContent = line;
      }
      var off = !!choices.noticeRunning || !!choices.noticeWait || working();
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
      if (choices.noticeAsked && !off && noticeLast) {
        var error = str(stateNow() && stateNow().error);
        if (error && error !== choices.noticeStale) {
          choices.noticeShown = error;
          choices.noticeAsked = false;
          noticeFail(noticeLast.name, noticeLast.lead, error);
        }
      }
      return true;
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
    // stands before the text, or its ring while the device is not connected,
    // and each sentence is on its own line. It is not
    // a live region, because the sidebar's status line already announces the
    // state.

    // RELOAD_ADVICE is what to do when Commander can't use the KB7 because
    // of an error, as the notification says it (failedAdvice in
    // cmd/commander).
    var RELOAD_ADVICE = "Fix the error, then right-click Commander's icon in the system tray and select Reload configuration.";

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
      var st = stateNow() || {};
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

    return {
      noticeState: noticeState, owedState: owedState, noticeChoice: noticeChoice,
      drawNotice: drawNotice, drawOwed: drawOwed, notice: notice, owed: owed, kb7Problem: kb7Problem
    };
  }

  window.CommanderKB7Notices = { create: create };
})();
