/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var device = o.device;
    var refusedLines = o.refusedLines;
    var deviceInSentence = o.deviceInSentence;
    var notConnectedText = o.notConnectedText;
    var noAnswerText = o.noAnswerText;
    var IN_LOG = o.IN_LOG;

    var notices = window.CommanderNotices.create({ el: el, triangle: o.triangle });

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

    return {
      problem: notices.problem, refusedNotice: refusedNotice, failedLines: failedLines,
      awayNotice: awayNotice, stateNotice: stateNotice, folderBanner: folderBanner
    };
  }

  window.CommanderPageNotices = { create: create };
})();
