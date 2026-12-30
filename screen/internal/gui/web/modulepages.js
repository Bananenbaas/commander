/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var str = o.str;
    var head = o.head;
    var rename = o.rename;
    var moduleOf = o.moduleOf;

    // The pages of the device modules, by id, each made the first time it
    // is shown: a module that is off never gets its page. Each page is one
    // editor. The page scripts register themselves (pages).
    var modulePgs = {};

    function comesAsData(id) {
      return Object.prototype.hasOwnProperty.call((o.state() || {}).units || {}, id);
    }

    // modulePg is the page of the device module with this id, made the
    // first time it is asked for; null when no page script registered it.
    function modulePg(id) {
      var pages = o.pages();
      if (!modulePgs[id] && pages.hasOwnProperty(id)) {
        modulePgs[id] = pages[id].create(o.api());
      } else if (!modulePgs[id] && comesAsData(id)) {
        modulePgs[id] = o.shared().create(o.api(), id);
      }
      return modulePgs[id] || null;
    }

    // modulePage is a device module's page: its heading with the device's
    // name and the page's line, then the page.
    function modulePage(id) {
      var m = moduleOf(id);
      var name = m ? str(m.name) : id;
      var pg = modulePg(id);
      if (!pg) {
        return head(name);
      }
      var out = head(name, pg.lead());
      out.push(rename.row(id));
      out = rename.beside(out);
      pg.draw();
      out.push(pg.node);
      return out;
    }

    function editors() {
      return Object.keys(modulePgs).map(function (id) {
        var m = moduleOf(id);
        return { ed: modulePgs[id], tab: "", panel: null, page: id, label: m ? str(m.name) : id };
      });
    }

    function stopRecording(out) {
      Object.keys(modulePgs).forEach(function (id) {
        var pg = modulePgs[id];
        if (out.indexOf(pg.node) < 0) {
          pg.stopRecording();
        }
      });
    }

    function takes(page) {
      return !!moduleOf(page) && o.listed(page);
    }

    function refresh() {
      editors().forEach(function (e) {
        e.ed.refresh();
      });
    }

    return {
      takes: takes, draw: modulePage, editors: editors, refresh: refresh, stopRecording: stopRecording
    };
  }

  window.CommanderModulePages = { create: create };
})();
