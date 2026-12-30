/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var dot = o.dot;
    var statusText = o.statusText;
    var keyboard = o.keyboard;
    var listed = o.listed;
    var follower = o.follower;
    var capital = o.capital;

    var NO_COMMANDER = "Commander not responding";

    function renderTop() {
      var st = o.state();
      var kb = keyboard();
      var cls = "dot";
      var text;
      if (o.gaveUp()) {
        cls += " bad";
        text = NO_COMMANDER;
      } else if (!st) {
        text = o.stateError() ? NO_COMMANDER : "Connecting to Commander";
      } else if (!listed("kb7")) {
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
          cls = "dot";
          text = str(st.status);
        } else if (kb.connected && !st.failed) {
          var desk = st.desktop || {};
          text = "Running \u00b7 " + (str(kb.game) || str(desk.name) || "Desktop");
        } else {
          text = capital(str(st.status));
        }
      }
      if (dot.className !== cls) {
        dot.className = cls;
      }
      if (statusText.textContent !== text) {
        statusText.textContent = text;
        statusText.title = text;
      }
      statusText.parentNode.classList.toggle("sr-only", text !== NO_COMMANDER);
    }

    return { renderTop: renderTop, NO_COMMANDER: NO_COMMANDER };
  }

  window.CommanderStatus = { create: create };
})();
