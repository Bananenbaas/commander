/* SPDX-License-Identifier: GPL-2.0-or-later */
(function () {
  "use strict";

  function offer(n, ui) {
    var el = ui.el;
    var box = el("div", "offer device-offer");
    box.appendChild(el("p", "", "An update for the KB7 is available"));
    box.appendChild(el("p", "note", "From Turtle Beach, " + n.date));
    var changes = el("ul");
    (n.changes || []).forEach(function (line) {
      changes.appendChild(el("li", "", line));
    });
    if (changes.firstChild) {
      box.appendChild(changes);
    }
    var row = el("div", "lkeep");
    var words = el("span", "", "Install it with Swarm II.");
    var help = window.CommanderTips.help({
      key: "deviceUpdate:how", name: "How to install it",
      text: "Commander stops using the KB7 while Swarm II is open. Install the update there, and then close Swarm II."
    });
    words.setAttribute("aria-describedby", help.id);
    row.appendChild(words);
    row.appendChild(help.node);
    box.appendChild(row);
    var hide = ui.button("hideDeviceUpdate", "bsmall", "Hide this update", "Hiding", function () {
      ui.run("hideDeviceUpdate", "hideDeviceUpdate", { date: n.date }, ui.take);
    });
    hide.disabled = !!n.checking;
    box.appendChild(hide);
    box.appendChild(ui.noteLine("hideDeviceUpdate"));
    return box;
  }

  function page(n, ui) {
    var el = ui.el;
    var sec = el("section", "section");
    var card = el("div", "card device-update");
    var name = "Turtle Beach KB7" + (n.firmware ? ", firmware " + n.firmware : "");
    card.appendChild(el("p", "version", name));
    var key = "checkDeviceUpdate";
    var check = ui.button(key, "bsmall", "Check now", "Checking", function () {
      if (n.checking) {
        return;
      }
      ui.run(key, key, undefined, function (result) {
        ui.take(result);
        if (!result.date) {
          ui.setNote(key, "There are no new updates for the KB7.", false);
        }
      });
    });
    if (n.checking) {
      check.textContent = "Checking";
      check.setAttribute("aria-busy", "true");
      check.setAttribute("aria-disabled", "true");
    }
    card.appendChild(check);
    if ((n.checking || n.date) && ui.notes[key] && !ui.notes[key].error) {
      delete ui.notes[key];
    }
    card.appendChild(ui.noteLine(key));
    if (n.date) {
      card.appendChild(offer(n, ui));
    }
    sec.appendChild(card);
    return sec;
  }

  function offerName(state, listed) {
    var n = state && state.kb7 && state.kb7.update;
    return n && n.date && listed("kb7") ? "KB7" : "";
  }

  function append(out, state, listed, ui) {
    if (listed("kb7") && state.kb7) {
      ui.take = function (result) {
        state.kb7.update = result;
      };
      out.push(page(state.kb7.update || {}, ui));
    }
  }

  function setting(s, toggle) {
    var text = "Once a day, Commander reads the public list of KB7 updates from Turtle Beach. You install an update yourself, with Swarm II.";
    return toggle("checkDeviceUpdates", "Check for device updates automatically", !!s.checkDeviceUpdates, "checkDeviceUpdates", text);
  }

  window.CommanderDeviceUpdates = {
    append: append, offerName: offerName, setting: setting,
    failed: "Could not check for KB7 updates. Try again later."
  };
}());
