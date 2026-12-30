/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var str = o.str;
    var main = o.main;
    var head = o.head;
    var rename = o.rename;
    var kb7Tabs = o.tabs;
    var kb7Editors = kb7Tabs.profileEditors;
    var kb7Notices = o.kb7Notices;
    var stateNow = o.state;
    var profiles = o.profiles;
    var keyboard = o.keyboard;
    var deviceName = o.deviceName;
    var render = o.render;
    var whenSaved = o.whenSaved;
    var dirtyEditors = o.dirtyEditors;

    var kb7Profile = -1; // the KB7 profile the Buttons tab shows
    var kb7Want = -1; // a profile just made, shown before the state lists it
    var kb7Free = -1;
    var kb7Added = "";

    var kb7Buttons = window.CommanderKB7Buttons;
    var places = window.CommanderPlaces.create({
      device: kb7Buttons.places(o.call), el: el, call: o.call, save: o.save, plainError: o.plainError, names: o.names,
      onDirtyChange: o.onDirtyChange, whenSaved: whenSaved, render: render, readState: o.readState, games: o.games, added: profileMade,
      state: stateNow, takePlaces: o.takePlaces,
      isSaving: function () { return !!o.savingAll(); },
      active: function () { return keyboard().connected ? keyboard().profile : -1; },
      shown: function () { return { place: kb7Free < 0 ? kb7Profile : kb7Free, isFree: kb7Free >= 0 }; },
      show: function (n, isFree) {
        if (isFree) {
          kb7Free = n;
        } else {
          showProfile(n);
        }
        render();
      },
      takeDrops: function (chip, n) { kb7Tabs.takeDrops(chip, n); },
      moved: function (was, now) {
        var to = function (n) {
          var at = was[n] ? now.indexOf(was[n]) : -1;
          return at < 0 ? n : at;
        };
        kb7Want = -1;
        kb7Profile = to(kb7Profile);
        kb7Free = to(kb7Free);
        kb7Editors().forEach(function (e) {
          e.ed.renumber(to);
        });
      }
    });

    // shownProfile is the KB7 profile for the Buttons tab: one just made or
    // gone to (until the state lists it), else the one picked, else the one on
    // the keyboard, else the lowest.
    function shownProfile() {
      var list = profiles();
      var has = function (n) {
        return list.some(function (p) {
          return p.number === n;
        });
      };
      if (kb7Want >= 0) {
        if (!has(kb7Want)) {
          return kb7Want;
        }
        kb7Want = -1;
      }
      if (has(kb7Profile)) {
        return kb7Profile;
      }
      var kb = keyboard();
      if (kb.connected && has(kb.profile)) {
        return kb.profile;
      }
      var low = -1;
      list.forEach(function (p) {
        if (typeof p.number === "number" && (low < 0 || p.number < low)) {
          low = p.number;
        }
      });
      return low;
    }

    // kb7Page is the KB7's page: its heading with the keyboard's name and the
    // product's line, Rename as on every device's page, then the page.
    function kb7Page() {
      var st = stateNow() || {};
      var out = head(deviceName("kb7"), "Turtle Beach Command Series \u00b7 touchscreen, per-key lighting, volume mixer");
      if (o.moduleOf("kb7")) {
        out.push(rename.row("kb7"));
      }
      out = rename.beside(out);
      if (kb7Notices.drawNotice()) {
        out.push(kb7Notices.notice);
      } else if (kb7Notices.drawOwed()) {
        out.push(kb7Notices.owed);
      }
      if (str(st.loadError)) {
        out.push(o.notices.folderBanner(st.loadError));
      }
      if (!str(st.loadError)) {
        // While the folder does not load the list is empty; keep the profile
        // (and a draft in it) until it loads again.
        var shown = shownProfile();
        if (!((dirtyEditors().length > 0 || o.popupChanged()) && kb7Profile >= 0)) {
          kb7Profile = shown;
        }
        kb7Editors().forEach(function (e) {
          e.ed.show(kb7Profile);
        });
      }
      var kb = keyboard();
      if (profiles().length > 0 && !str(st.loadError)) {
        var landed = kb7Free < 0 ? -1 : places.lands(kb7Free);
        if (landed >= 0) {
          showProfile(landed);
        }
        out = out.concat(places.draw());
        kb7Buttons.sayCounts(out[0].querySelector(".lead") || out[1], o.inUseLine(st.kb7.inUse, st.kb7.places), kb7Tabs.buttons(), el);
      } else if (!str(st.loadError)) {
        out.push(el("p", "lead", "There are no profiles in the configuration folder yet."));
      }
      var problem = o.notices.stateNotice("kb7", kb7Notices.kb7Problem(), kb.waiting === "keyboard" && !kb.rest);
      if (kb7Free >= 0 && !str(st.loadError)) {
        return out.concat(problem || [], places.card());
      }
      return out.concat(kb7Tabs.draw(kb7Profile, problem, str(st.loadError)));
    }

    // openProfile opens the KB7 page on the Buttons tab of profile n, for
    // the Edit link of a game profile.
    function openProfile(n) {
      whenSaved(function () {
        o.setPage("kb7");
        kb7Tabs.openTab("buttons");
        kb7Want = kb7Free = -1;
        kb7Profile = n;
        main.scrollTop = 0;
        render();
      });
    }

    function showProfile(n) {
      kb7Want = kb7Free = -1;
      kb7Profile = n;
      kb7Editors().forEach(function (e) {
        e.ed.show(n);
      });
    }

    // profileMade shows the KB7 profile just made, on the tab that is open.
    function profileMade(n, stayed) {
      kb7Added = "profile:" + n;
      if (stayed && dirtyEditors().length === 0) {
        showProfile(n);
        kb7Want = n;
      }
      render();
    }

    function editors() {
      return kb7Tabs.editors().concat({ ed: places, tab: "", panel: null, page: places.page, label: places.label(), resting: o.atRest, isSent: true });
    }

    function takes(page) {
      return page === "kb7" && o.listed("kb7");
    }

    function refresh() {
      editors().forEach(function (e) {
        e.ed.refresh();
      });
    }

    return {
      start: kb7Tabs.start, takes: takes, draw: kb7Page, editors: editors, refresh: refresh,
      visited: kb7Tabs.refreshDefaults, focused: kb7Tabs.refreshDefaults, stateCame: kb7Tabs.refreshDefaults,
      stopRecording: kb7Tabs.stopRecording, drawn: kb7Tabs.leave, seen: kb7Tabs.seen,
      showProfile: showProfile, openProfile: openProfile,
      arrived: places.arrived, offer: places.offer, hold: places.hold,
      added: function () { return kb7Added; },
      setAdded: function (key) { kb7Added = key; }
    };
  }

  window.CommanderKB7Page = { create: create };
})();
