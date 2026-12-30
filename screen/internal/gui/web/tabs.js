/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var triangleMark = o.triangleMark;

    var ADVANCED = { id: "advanced", label: "Advanced" };

    function advancedTab(name, notice, cards) {
      return {
        id: ADVANCED.id,
        tabs: function (list) {
          return cards || (notice && notice.installed()) ? list.concat([ADVANCED]) : list;
        },
        node: function () {
          var box = el("div", "sedit");
          var list = cards ? cards() : [];
          var service = notice ? notice.card() : null;
          (service ? list.concat([service]) : list).forEach(function (c) {
            box.appendChild(c);
          });
          return box;
        },
        refocus: function (node, key) {
          var service = name + ":service:";
          var to = null;
          if (key.indexOf(service) === 0) {
            to = node.querySelector('[data-key="' + service + 'off"], [data-key="' + service + 'on"]');
          } else if (key.indexOf("tab:" + name + ":") !== 0) {
            return;
          }
          to = to || node.querySelector('[role="tab"][aria-selected="true"]');
          if (to) {
            to.focus({ preventScroll: true });
          }
        }
      };
    }

    function tabBar(name, list, selected, onSelect) {
      var bar = el("div", "tabs");
      bar.setAttribute("role", "tablist");
      bar.setAttribute("aria-label", name);
      var buttons = [];
      function choose(i, focus) {
        buttons.forEach(function (b, j) {
          b.setAttribute("aria-selected", i === j ? "true" : "false");
          b.tabIndex = i === j ? 0 : -1;
        });
        if (focus) {
          buttons[i].focus();
        }
        onSelect(list[i].id);
      }
      list.forEach(function (t, i) {
        var b = el("button", "tab", t.label);
        var on = t.id === selected;
        b.type = "button";
        b.id = "tab-" + name + "-" + t.id;
        b.setAttribute("role", "tab");
        b.setAttribute("data-key", "tab:" + name + ":" + t.id);
        b.setAttribute("aria-controls", "tabpanel-" + name);
        b.setAttribute("aria-selected", on ? "true" : "false");
        b.tabIndex = on ? 0 : -1;
        if (t.problem) {
          var mark = el("span", "nav-mark alert tab-mark");
          mark.setAttribute("aria-hidden", "true");
          mark.appendChild(triangleMark("tab-" + name + "-" + t.id));
          mark.title = t.problem;
          b.appendChild(mark);
          b.appendChild(el("span", "sr-only", " " + t.problem));
        }
        b.addEventListener("click", function () {
          choose(i, false);
        });
        b.addEventListener("keydown", function (e) {
          var to = -1;
          if (e.key === "ArrowRight") {
            to = (i + 1) % list.length;
          } else if (e.key === "ArrowLeft") {
            to = (i + list.length - 1) % list.length;
          } else if (e.key === "Home") {
            to = 0;
          } else if (e.key === "End") {
            to = list.length - 1;
          }
          if (to >= 0) {
            e.preventDefault();
            choose(to, true);
          }
        });
        buttons.push(b);
        bar.appendChild(b);
      });
      return bar;
    }

    return {
      ADVANCED: ADVANCED,
      advancedTab: advancedTab,
      tabBar: tabBar
    };
  }

  window.CommanderTabs = { create: create };
})();
