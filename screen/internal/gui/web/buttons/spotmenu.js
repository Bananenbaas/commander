/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(grid) {
    var menu = null;
    var origin = null;

    function close() {
      if (menu) {
        menu.remove();
        menu = null;
        origin.setAttribute("aria-expanded", "false");
        origin = null;
        document.removeEventListener("pointerdown", outside, true);
        document.removeEventListener("focusin", outside, true);
        document.removeEventListener("scroll", outside, true);
        window.removeEventListener("blur", close);
        window.removeEventListener("resize", close);
      }
    }

    function outside(e) {
      if (menu && !menu.contains(e.target)) {
        close();
      }
    }

    function back() {
      close();
      grid.focus();
    }

    function item(action) {
      var button = document.createElement("button");
      button.type = "button";
      button.setAttribute("role", "menuitem");
      button.textContent = action.text;
      button.disabled = !action.enabled;
      button.tabIndex = -1;
      if (action.keys) {
        var hint = document.createElement("kbd");
        hint.textContent = action.keys;
        hint.setAttribute("aria-hidden", "true");
        button.appendChild(hint);
        button.setAttribute("aria-keyshortcuts", action.keys.replace("Ctrl", "Control").replace(/^Del$/, "Delete").replace("\u2191", "ArrowUp").replace("\u2193", "ArrowDown").replace("\u2190", "ArrowLeft").replace("\u2192", "ArrowRight"));
      }
      button.addEventListener("click", function () {
        back();
        action.run();
      });
      menu.appendChild(button);
      return button;
    }

    function show(tile, event, actions, name) {
      close();
      origin = tile;
      origin.setAttribute("aria-expanded", "true");
      menu = document.createElement("div");
      menu.className = "bspot-menu";
      menu.setAttribute("role", "menu");
      menu.setAttribute("aria-label", name || tile.getAttribute("aria-label"));
      menu.tabIndex = -1;
      var enabled = actions.map(item).filter(function (b) { return !b.disabled; });
      document.body.appendChild(menu);
      var bounds = tile.getBoundingClientRect();
      var x = event && event.clientX || bounds.left;
      var y = event && event.clientY || bounds.bottom;
      menu.style.left = Math.max(8, Math.min(x, window.innerWidth - menu.offsetWidth - 8)) + "px";
      menu.style.top = Math.max(8, Math.min(y, window.innerHeight - menu.offsetHeight - 8)) + "px";
      menu.addEventListener("keydown", function (e) {
        var i = enabled.indexOf(e.target);
        var by = { ArrowDown: 1, ArrowUp: -1, ArrowLeft: -1, ArrowRight: 1 }[e.key];
        e.stopPropagation();
        if (by && enabled.length) {
          e.preventDefault();
          enabled[(i + by + enabled.length) % enabled.length].focus();
        } else if (e.key === "Escape" || e.key === "Tab") {
          e.preventDefault();
          back();
        }
      });
      (enabled[0] || menu).focus({ preventScroll: true });
      document.addEventListener("pointerdown", outside, true);
      document.addEventListener("focusin", outside, true);
      document.addEventListener("scroll", outside, true);
      window.addEventListener("blur", close);
      window.addEventListener("resize", close);
    }

    function follow(tile) {
      if (menu && !tile) {
        back();
      } else if (menu && tile !== origin) {
        origin = tile;
        origin.setAttribute("aria-expanded", "true");
      }
    }

    return { show: show, close: close, follow: follow };
  }

  window.CommanderButtonSpotMenu = { create: create };
})();
