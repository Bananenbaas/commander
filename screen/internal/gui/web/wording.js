/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var device = o.device;
    var moduleOf = o.moduleOf;

    function capital(s) {
      if (!s || startsWithGivenName(s)) {
        return s;
      }
      return capitalFirst(s);
    }

    function startsWithGivenName(s) {
      var mods = o.state() && Array.isArray(o.state().modules) ? o.state().modules : [];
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

    function plainError(lead, err) {
      return sentences(lead, plainText(err));
    }

    function plainText(err) {
      return String(err && err.message ? err.message : err).replace(/^([A-Za-z_]+: )+/, "");
    }

    function naming(id) {
      var d = moduleOf(id) || device(id);
      if (d && str(d.name)) {
        return { name: str(d.name), given: d.renamed === true };
      }
      return { name: str(id), given: false };
    }

    function deviceName(id) {
      return naming(id).name;
    }

    function deviceInSentence(id) {
      var n = naming(id);
      return n.given ? n.name : "the " + n.name;
    }

    function deviceAtStart(id) {
      var n = naming(id);
      return n.given ? capitalFirst(n.name) : "The " + n.name;
    }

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

    function devicePossessive(id) {
      return deviceInSentence(id) + "'s";
    }

    function devicePossessiveAtStart(id) {
      return deviceAtStart(id) + "'s";
    }

    var NAMES = {
      bare: deviceName,
      inSentence: deviceInSentence,
      atStart: deviceAtStart,
      possessive: devicePossessive,
      possessiveAtStart: devicePossessiveAtStart
    };

    return {
      NAMES: NAMES,
      capital: capital,
      capitalFirst: capitalFirst,
      sentences: sentences,
      oneSentence: oneSentence,
      plainError: plainError,
      plainText: plainText,
      deviceName: deviceName,
      deviceInSentence: deviceInSentence,
      deviceAtStart: deviceAtStart,
      devicePossessive: devicePossessive
    };
  }

  window.CommanderWording = { create: create };
})();
