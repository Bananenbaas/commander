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
    var missing = window.CommanderMissingFile.create({
      el: el, str: o.str, device: device, devices: o.devices, deviceInSentence: deviceInSentence, call: o.call, readState: o.readState,
      plainText: o.plainText, oneSentence: o.oneSentence, icon: o.downloadIcon, problem: notices.problem, help: helpButton
    });

    function helpButton(id, name, text) {
      return window.CommanderTips.help({ key: id + ":help:" + name, cls: "bsmall bicon", name: name, text: text }).node;
    }

    function besideOf(id, help) {
      return help ? { key: help.name + "\n" + help.text, nodes: function () { return [helpButton(id, help.name, help.text)]; } } : null;
    }

    function problem(id, lines, help, role) {
      return notices.problem(id, lines, besideOf(id, help), role);
    }

    function plainNotice(id, lines, help) {
      return notices.plain(id, lines, besideOf(id, help));
    }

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
      var file = missing.notice(id);
      if (file) {
        return file;
      }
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
      problem: problem, plain: plainNotice, stateCame: missing.stateCame, refusedNotice: refusedNotice, failedLines: failedLines,
      awayNotice: awayNotice, stateNotice: stateNotice, folderBanner: folderBanner
    };
  }

  window.CommanderPageNotices = { create: create };
})();
