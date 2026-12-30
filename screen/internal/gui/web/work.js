/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var str = o.str;
    var progress = o.progress;
    var keyboard = o.keyboard;
    var device = o.device;
    var moduleOf = o.moduleOf;
    var working = o.working;
    var reloading = o.reloading;
    var refusedLines = o.refusedLines;
    var unanswered = o.unanswered;
    var deviceInSentence = o.deviceInSentence;
    var deviceAtStart = o.deviceAtStart;
    var devicePossessive = o.devicePossessive;
    var capital = o.capital;
    var plainText = o.plainText;
    var oneSentence = o.oneSentence;
    var call = o.call;
    var calls = o.calls;
    var settingsState = o.settingsState;
    var loadSettings = o.loadSettings;
    var updateState = o.updateState;
    var loadUpdate = o.loadUpdate;
    var SETTLE_MS = o.SETTLE_MS;
    var nav = o.nav;
    var main = o.main;
    var failedLines = o.failedLines;

    var activity = {
      lost: false, // a call failed because the connection to Commander is gone
      mouseWork: "", // the id of the device a call of the mouse page writes to; "" while none runs
      work: [], // the work that runs, as Commander's last "work" event lists it
      workSilent: "" // the line while Commander does not respond
    };

    // Progress
    //
    // While Commander works on the keyboard, the state says how far it is:
    // the line to show, and for a stage that counts, how many of how many are
    // done. One piece draws that: the line and, under it, a bar. A stage
    // without a count gets a bar that only moves, and so does work that has
    // not said how far it is.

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
      return saveFailLead(id) + ". " + why + " Your changes are saved in Commander. " + deviceAtStart(id) + " will get them when it responds again.";
    }

    function unsupportedText(why) {
      return "Could not save. " + why;
    }

    function noAnswerText(id) {
      return deviceAtStart(id) + " isn't responding.";
    }

    function owedLine(id) {
      if (refusedLines(id).length && !unanswered(id)) {
        return deviceAtStart(id) + " doesn't have your changes yet.";
      }
      return deviceAtStart(id) + " doesn't have your changes yet. It will get them when it responds again.";
    }

    function savedLaterText(id) {
      if (refusedLines(id).length || failedLines(id).length) {
        return "Saved.";
      }
      return "Saved. " + deviceAtStart(id) + " will get your changes when you connect it.";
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
    var WORK_NOTE = "Keep the keyboard plugged in. This closes when it's done.";
    var WORK_NOTE_MOUSE = "Keep the mouse turned on. This closes when it's done.";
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
      silentTimer: 0, // runs from one message of Commander's to the next while the dialog is up or a call waits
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
      if (workSilent.textContent !== activity.workSilent) {
        workSilent.textContent = activity.workSilent;
      }
      workSilent.hidden = !activity.workSilent;
    }

    // lostConnection says whether the error of a call means that the
    // connection to Commander is gone, as the window process words it.
    var LOST = ["not connected", "bridge: connection closed", "context canceled", "io: read/write on closed pipe"];

    function lostConnection(text) {
      return LOST.indexOf(text) >= 0;
    }

    // mouseWorking: a call of the mouse page that writes to the mouse runs.
    function mouseWorking() {
      return !!activity.mouseWork;
    }

    // setMouseWork is how the mouse page says that its call starts or ends,
    // with the id of the device the call is for.
    function setMouseWork(on, id) {
      activity.mouseWork = on ? str(id) : "";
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
      var list = Array.isArray(activity.work) ? activity.work : [];
      for (var i = 0; i < list.length; i++) {
        var id = list[i] && typeof list[i] === "object" ? str(list[i].device) : "";
        if (id && (moduleOf(id) || device(id))) {
          return id;
        }
      }
      if (mouseWorking()) {
        return activity.mouseWork;
      }
      if (working() || reloading()) {
        return "kb7";
      }
      return "";
    }

    // wantWork: the dialog belongs over the page now.
    function wantWork() {
      return (working() || reloading() || mouseWorking()) && !work.gaveUp && !activity.lost;
    }

    // drawWorkWho names the device worked on: the device of the mouse page's
    // call while it runs, else the KB7. Only a real change, so nothing is
    // announced twice.
    function drawWorkWho() {
      var mouse = mouseWorking();
      var title = workTitleText(mouse ? activity.mouseWork : "kb7");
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
        o.noticeChoice(again.name, again.lead);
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
          work.failed = !activity.lost;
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
      if (activity.lost) {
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
      if (work.aliveAt) {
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
      activity.workSilent = workSilentText(workDevice());
      drawWorkSilent();
      o.renderTop();
      calls.letGo(WORK_SILENT);
      syncWork();
    }

    function waits() {
      return work.up || calls.waits();
    }

    // wakeCheck: the window shows again. When the wait ran out while it was
    // hidden, the check call goes out now rather than when a slowed timer
    // ends.
    function wakeCheck() {
      if (waits() && !work.gaveUp && !work.aliveAt && Date.now() - work.waitFrom >= WORK_SILENT_MS) {
        stopTimer("silentTimer");
        checkAlive();
      }
    }

    // heard: a message of Commander's arrived (an event or the answer to a
    // call), so it is there: the check ends, the line goes, the sidebar's
    // foot is itself again, and the wait for the next message starts anew.
    function heard() {
      activity.lost = false;
      stopTimer("aliveTimer");
      work.aliveAt = 0;
      if (waits()) {
        watchSilence();
      } else {
        stopTimer("silentTimer");
      }
      if (!work.gaveUp) {
        return;
      }
      work.gaveUp = false;
      activity.workSilent = "";
      drawWorkSilent();
      o.renderTop();
      syncWork();
      o.readState();
      if (settingsState.isUnread()) {
        loadSettings();
      }
      if (updateState.isUnread()) {
        loadUpdate();
      }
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
      if (waits()) {
        watchSilence();
      }
      if (workBox.open) {
        workBox.close();
      }
      var to = work.back;
      var key = work.backKey;
      work.back = null;
      work.backKey = "";
      focusBack(to, key);
    }

    function focusBack(to, key) {
      if (!focusable(to) && key) {
        to = document.querySelector('[data-key="' + key.replace(/["\\]/g, "") + '"]');
      }
      var popup = o.popup();
      if (popup && (!focusable(to) || to.closest("[inert]"))) {
        popup.focus();
        return;
      }
      if (!focusable(to)) {
        to = document.getElementById("tab-" + o.tab());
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

    function onAsk() {
      if (work.gaveUp) {
        checkAlive();
      } else if (!work.silentTimer && !work.aliveAt) {
        watchSilence();
      }
    }

    function takeWork(m) {
      activity.work = Array.isArray(m.data.work) ? m.data.work : [];
    }

    function lost() {
      activity.lost = true;
      syncWork();
    }

    return {
      onAsk: onAsk, takeWork: takeWork, lost: lost, lostConnection: lostConnection, heard: heard,
      answered: answered, saveEnded: saveEnded, syncWork: syncWork, focusable: focusable,
      focusBack: focusBack, setMouseWork: setMouseWork, wakeCheck: wakeCheck, noticeFail: noticeFail,
      failEnd: failEnd, drawWorkSilent: drawWorkSilent, workSilent: workSilent, saveFailLead: saveFailLead,
      noAnswerText: noAnswerText, owedLine: owedLine, savedLaterText: savedLaterText, TRY_AGAIN: TRY_AGAIN,
      replugHelp: replugHelp,
      gaveUp: function () { return work.gaveUp; },
      up: function () { return work.up; },
      connectionLost: function () { return activity.lost; }
    };
  }

  window.CommanderWork = { create: create };
})();
