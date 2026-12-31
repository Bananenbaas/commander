/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var state = o.state;
    var keyboard = o.keyboard;
    var device = o.device;
    var moduleOf = o.moduleOf;
    var refusedLines = o.refusedLines;
    var unanswered = o.unanswered;
    var follower = o.follower;
    var gameProfileNames = o.gameProfileNames;
    var deviceName = o.deviceName;
    var capital = o.capital;
    var replugHelp = o.replugHelp;
    var NAMES = o.names;

    var NOT_RESPONDING = " not responding";
    var ERROR = " error";
    var IN_LOG = "The reason is in the log.";
    var FILE_MISSING = "One of Commander's files is missing.";
    var NOT_CONNECTED = " not connected";
    var NOT_IN_USE = " not in use by Commander";
    var CONNECTED = "connected";
    var PROFILE_LINE = "Game profile: ";
    var BATTERY_LINE = "Battery: ";

    function refusedMark(id) {
      var lines = refusedLines(id);
      if (!lines.length) {
        return null;
      }
      if (unanswered(id)) {
        return { kind: "alert", lines: [deviceName(id) + NOT_RESPONDING].concat(lines.slice(1)) };
      }
      return { kind: "alert", lines: [deviceName(id) + NOT_IN_USE].concat(lines) };
    }

    function kb7Mark() {
      var st = state() || {};
      var kb = keyboard();
      var status = capital(str(st.status));
      var unplug = str(kb.unplug);
      if (st.failed || unplug) {
        var reason = capital(str(st.error));
        var lines = [deviceName("kb7") + ERROR].concat(reason || []);
        return { kind: "alert", lines: unplug ? lines.concat([unplug]) : lines };
      }
      if (st.phase === "applying" || st.reloading) {
        return { kind: "ok", lines: [status] };
      }
      if (kb.rest) {
        return { kind: "off", lines: [status] };
      }
      if (st.phase === "running") {
        var refused = refusedMark("kb7");
        if (refused) {
          return refused;
        }
        if (kb.waiting === "replug") {
          return { kind: "alert", lines: [deviceName("kb7") + NOT_RESPONDING].concat(replugHelp("kb7")) };
        }
        if (kb.waiting === "keyboard") {
          return { kind: "off", lines: [status], away: true };
        }
        if (str(kb.waiting)) {
          return { kind: "alert", lines: [status] };
        }
        if (kb.connected) {
          return { kind: "ok", lines: workingLines("kb7", true) };
        }
      }
      return { kind: "off", lines: [status], isStarting: st.phase === "starting" };
    }

    function workingLines(id, hasGameProfiles) {
      var lines = [deviceName(id) + " " + CONNECTED];
      var battery = str((device(id) || {}).battery);
      if (battery) {
        return lines.concat([BATTERY_LINE + battery]);
      }
      return hasGameProfiles && follower() ? lines.concat([PROFILE_LINE + (str(follower().name) || gameProfileNames()[0])]) : lines;
    }

    function notConnectedText(id) {
      return deviceName(id) + NOT_CONNECTED;
    }

    function moduleMark(id) {
      var d = device(id);
      if (d.connected) {
        return { kind: "ok", lines: workingLines(str(d.id), moduleOf(str(d.id)).buttons) };
      }
      var held = d.held ? o.heldLines(str(d.id)) || d.heldLines : null;
      if (typeof held === "function") {
        held = held(NAMES);
      }
      if (held && held.length) {
        return { kind: "alert", lines: held };
      }
      var refused = refusedMark(str(d.id));
      if (refused) {
        return refused;
      }
      if (d.unanswered) {
        return { kind: "alert", lines: [deviceName(str(d.id)) + NOT_RESPONDING] };
      }
      if (d.failed) {
        return { kind: "alert", lines: [deviceName(str(d.id)) + ERROR, d.missing ? FILE_MISSING : IN_LOG] };
      }
      return { kind: "off", lines: [notConnectedText(str(d.id))], away: true };
    }

    function markOf(id) {
      return id === "kb7" ? kb7Mark : moduleMark;
    }

    return { markOf: markOf, kb7Mark: kb7Mark, notConnectedText: notConnectedText, ERROR: ERROR, IN_LOG: IN_LOG };
  }

  window.CommanderDeviceMarks = { create: create };
})();
