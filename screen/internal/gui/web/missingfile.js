/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var ABOUT = "About this file";
  var HELP = "Commander needs this file for some devices, such as those from Razer. The download button gets it from Commander's page on GitHub. If the file goes missing again, your antivirus program may have removed it.";
  var GET = "Download the file";

  function create(o) {
    var isBusy = false;
    var error = "";
    var shown = {};

    function fileOf(id) {
      return o.str((o.device(id) || {}).missing);
    }

    function linesOf(id) {
      var what = "the missing file (" + fileOf(id) + ")";
      if (isBusy) {
        return ["Downloading " + what + "."];
      }
      return error ? ["Could not download " + what + ".", error] :
        ["Commander can't use " + o.deviceInSentence(id) + ".", "Download " + what + " to use it."];
    }

    function getButton(id) {
      var b = o.el("button", "bsmall bicon bget");
      b.type = "button";
      b.title = GET;
      b.setAttribute("aria-label", GET);
      b.setAttribute("data-key", id + ":fetchFile");
      b.appendChild(o.icon());
      b.addEventListener("click", function () {
        if (!isBusy) {
          fetchFile(id);
        }
      });
      return b;
    }

    function notice(id) {
      if (!fileOf(id)) {
        delete shown[id];
        return null;
      }
      var box = o.problem(id, linesOf(id), {
        key: "missing",
        nodes: function () { return [o.help(id, ABOUT, HELP), getButton(id)]; }
      });
      var line = box.querySelector(".pline");
      line.setAttribute("role", "status");
      line.classList.toggle("error", !isBusy && !!error);
      ["aria-disabled", "aria-busy"].forEach(function (name) {
        if (isBusy) {
          box.querySelector(".bget").setAttribute(name, "true");
        } else {
          box.querySelector(".bget").removeAttribute(name);
        }
      });
      shown[id] = true;
      return box;
    }

    function now(busy, why) {
      isBusy = busy;
      error = why;
      Object.keys(shown).forEach(notice);
    }

    function fetchFile(id) {
      now(true, "");
      o.call("fetchFile").then(function () {
        var had = o.str(document.activeElement.getAttribute("data-key")) === id + ":fetchFile";
        return o.readState().then(function () {
          now(false, "");
          if (had && document.activeElement === document.body) {
            document.querySelector('[data-key="nav:' + CSS.escape(id) + '"]').focus({ preventScroll: true });
          }
        });
      }, function (err) {
        now(false, o.oneSentence(o.plainText(err)));
      });
    }

    return {
      notice: notice,
      stateCame: function () {
        if (error && !o.devices().some(function (d) { return !!o.str(d.missing); })) {
          error = "";
        }
      }
    };
  }

  window.CommanderMissingFile = { create: create };
})();
