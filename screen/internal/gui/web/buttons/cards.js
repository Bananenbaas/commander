/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var Lines = window.CommanderButtonLines;
  var made = 0;

  function create(api) {
    var el = api.el;
    var node = el("div", "bcards");
    var changes = function () {};
    var icons = window.CommanderButtonIcons.create(api);
    var lines = Lines.create(api, icons, plugins);
    var last = [[]];
    var shows = card("shows", 1);
    var does = card("does", 3);
    node.appendChild(shows.node);
    node.appendChild(does.node);
    icons.onNews(function () {
      draw.apply(null, last);
    });

    function card(key, step) {
      made += 1;
      var box = el("section", "bcard");
      var heading = el("h2");
      var body = el("div", "bcard-set");
      var instead = el("p", "note binstead");
      heading.id = "bcard-" + made;
      box.setAttribute("aria-labelledby", heading.id);
      var change = window.CommanderFields.small({ key: "change:" + key, text: W.page.change, onClick: function () {
        changes(step, "change:" + key);
      } });
      change.classList.add("bchange");
      change.setAttribute("aria-describedby", heading.id);
      change.setAttribute("aria-haspopup", "dialog");
      box.appendChild(heading);
      box.appendChild(body);
      box.appendChild(change);
      box.appendChild(instead);
      return { node: box, heading: heading, body: body, change: change, instead: instead };
    }

    function name(card, title, instead) {
      window.CommanderFields.setText(card.heading, title);
      window.CommanderFields.setText(card.instead, instead);
      card.instead.hidden = !instead;
      card.change.hidden = !!instead;
    }

    function plugins() {
      return typeof api.plugins === "function" ? api.plugins() : [];
    }

    function warned(is) {
      var note = window.CommanderDanger.note();
      note.draw(is);
      return is.isOff ? [note.node] : [];
    }

    function fill(to, lines, notes, errors) {
      var list = lines.length ? el("dl", "blines") : el("p", "bnothing", W.shows.nothing);
      lines.forEach(function (n) {
        list.appendChild(n);
      });
      to.body.replaceChildren.apply(to.body, [list].concat(notes, errors.map(function (text) {
        return el("p", "note error", text);
      })));
    }

    function draw(buttons, errors) {
      errors = errors || {};
      last = [buttons, errors];
      var many = buttons.length > 1;
      var words = W.several;
      var all = buttons.map(function (button) {
        return { steps: button.steps, state: button.state, is: window.CommanderDanger.ofButton(plugins(), button) };
      });
      var notes = errors.shows || [];
      var reason = buttons.length === 1 && !buttons[0].picture && icons.errorOf(buttons[0].symbol);
      name(shows, many ? words.shows : W.shows.heading, many && !buttons.some(D.hasLook) ? words.onlyPictures : "");
      name(does, many ? words.does : W.steps.heading, many ? words.selectOne : "");
      fill(shows, lines.shows(buttons), [], reason && !notes.length ? [reason] : notes);
      fill(does, lines.does(all), all.length && D.areAlike(all) ? warned(all[0].is) : [], errors.does || []);
    }
    return {
      node: node, draw: draw, again: icons.again,
      onChange: function (fn) {
        changes = fn;
      }
    };
  }

  window.CommanderButtonCards = { create: create, plainName: Lines.plainName, targetName: Lines.targetName };
})();