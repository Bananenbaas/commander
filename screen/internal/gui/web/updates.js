/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {

  function check(ui) {
    var key = "checkUpdate";
    return ui.button(key, "bsmall", "Check now", "Checking", function () {
      ui.run(key, key, undefined, function (result) {
        ui.setUpdate(result);
        if (!result || (!result.available && result.current !== "dev")) {
          ui.setNote(key, "Commander is up to date.", false);
        }
      });
    });
  }

  function page(app, ui) {
    var el = ui.el;
    var str = ui.str;
    var button = ui.button;
    var noteLine = ui.noteLine;

    function heading(card, title, control) {
      var row = el("div", "row update-head");
      var label = el("h2", "", title);
      label.id = "updates-" + title;
      card.setAttribute("role", "group");
      card.setAttribute("aria-labelledby", label.id);
      row.appendChild(label);
      if (control) {
        row.appendChild(control);
      }
      card.appendChild(row);
    }

    function section(card) {
      var sec = el("section", "section update-card");
      sec.appendChild(card);
      return sec;
    }

    var st = ui.state() || {};
    var u = app.update;
    var version = (u && str(u.current)) || str(st.version);
    var out = ui.head("Updates");
    var card = el("div", "card");
    var dev = u && u.current === "dev";
    heading(card, "Commander", dev ? null : check(ui));
    card.appendChild(el("p", "version", "Version " + version.replace(/^v/, "")));
    if (u && str(u.updated)) {
      card.appendChild(el("p", "", str(u.updated)));
    }

    if (dev) {
      card.appendChild(el("p", "", "This is a development build, so it doesn't check for updates."));
    } else {
      card.appendChild(noteLine("checkUpdate"));
    }
    if (app.updateError) {
      card.appendChild(el("p", "note error", ui.notChecked));
    }

    if (u && str(u.available)) {
      var offer = el("div", "offer");
      offer.appendChild(el("p", "", "Commander " + u.available + " is available"));
      offer.appendChild(button("installUpdate", "btn primary", "Update", "Updating", function () {
        ui.run("installUpdate", "installUpdate", undefined, ui.setUpdate);
      }));
      offer.appendChild(noteLine("installUpdate"));
      card.appendChild(offer);
    }
    out.push(section(card));
    ui.heading = heading;
    ui.section = section;
    window.CommanderDeviceUpdates.append(out, st, ui.listed, ui);
    window.CommanderPluginUpdates.append(out, st, ui);
    return out;
  }

  window.CommanderUpdates = { page: page };
}());
