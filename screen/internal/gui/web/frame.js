/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function create(o) {
    var el = o.el;
    var main = o.main;
    var nav = o.nav;
    var view = o.view;
    var tellWindow = o.tell;

    var dark = window.matchMedia("(prefers-color-scheme: dark)");
    var postedTheme = "";

    function applyTheme() {
      var choice = o.settings() ? o.settings().theme : "system";
      var effective = choice === "light" || choice === "dark" ? choice : (dark.matches ? "dark" : "light");
      document.documentElement.setAttribute("data-theme", effective);
      if (effective !== postedTheme) {
        postedTheme = effective;
        tellWindow("__theme", effective);
      }
    }

    function titleCutList(list) {
      var chosen = list.options[list.selectedIndex];
      var text = chosen ? chosen.text : "";
      var whole = list.cloneNode(false);
      whole.removeAttribute("id");
      whole.setAttribute("aria-hidden", "true");
      whole.style.cssText = "position: fixed; visibility: hidden; width: max-content; max-width: none;";
      whole.appendChild(el("option", "", text));
      list.parentNode.appendChild(whole);
      var cut = whole.offsetWidth > list.offsetWidth;
      whole.remove();
      if (cut) {
        list.title = text;
      } else {
        list.removeAttribute("title");
      }
    }

    var fitTimer = 0;

    function postHeight() {
      fitTimer = 0;
      if (document.visibilityState !== "visible") {
        return;
      }
      var over = Math.max(main.scrollHeight - main.clientHeight, nav.scrollHeight - nav.clientHeight);
      if (over <= 0) {
        return;
      }
      tellWindow("__height", Math.ceil(window.innerHeight + over));
    }

    function fitSoon() {
      if (fitTimer) {
        clearTimeout(fitTimer);
      }
      fitTimer = setTimeout(postHeight, 100);
    }

    var fitWatch = view && typeof ResizeObserver === "function" ? new ResizeObserver(fitSoon) : null;

    function watchHeight() {
      if (!fitWatch) {
        return;
      }
      fitWatch.disconnect();
      fitWatch.observe(main);
      fitWatch.observe(nav);
      Array.prototype.forEach.call(main.children, function (c) {
        fitWatch.observe(c);
      });
      fitSoon();
    }

    function carriesFiles(e) {
      var types = e.dataTransfer ? e.dataTransfer.types : null;
      return !!types && Array.prototype.indexOf.call(types, "Files") >= 0;
    }

    function followWindows() {
      dark.addEventListener("change", function () {
        applyTheme();
      });
    }

    function watchLists() {
      document.addEventListener("mouseover", function (e) {
        var list = e.target && e.target.closest ? e.target.closest("select.binput") : null;
        if (list) {
          titleCutList(list);
        }
      });
    }

    function refuseFiles() {
      window.addEventListener("dragover", function (e) {
        if (carriesFiles(e)) {
          e.preventDefault();
          e.dataTransfer.dropEffect = "none";
        }
      });
      window.addEventListener("drop", function (e) {
        if (carriesFiles(e)) {
          e.preventDefault();
        }
      });
    }

    return {
      applyTheme: applyTheme,
      followWindows: followWindows,
      watchHeight: watchHeight,
      watchLists: watchLists,
      refuseFiles: refuseFiles
    };
  }

  window.CommanderFrame = { create: create };
})();
