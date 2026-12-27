/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function shows(n) {
    return !!n && n.getClientRects().length > 0 && n.checkVisibility({ visibilityProperty: true }) && !n.closest(".sr-only");
  }

  function ownText(n) {
    return Array.from(n.childNodes).some(function (c) {
      return c.nodeType === Node.TEXT_NODE && c.data.trim() !== "";
    });
  }

  function say(n) {
    if (!n) {
      return "";
    }
    var out = [];
    (function walk(e) {
      if (!shows(e) || e.matches("select, option, svg")) {
        return;
      }
      if (ownText(e)) {
        out.push(Array.from(e.childNodes).map(function (c) { return c.nodeName === "BR" ? "\n" : c.textContent; }).join("").trim().replace(/\s*\n\s*/g, " / "));
        return;
      }
      Array.from(e.children).forEach(walk);
    }(n));
    return out.join(" / ");
  }

  function called(n) {
    if (!n || n === document.body) {
      return "";
    }
    return n.getAttribute("data-key") || n.id || (n.matches("button") ? "button " + n.textContent.trim() : n.tagName.toLowerCase() + "." + n.className);
  }

  function sayAll(within, selector) {
    return Array.from(within.querySelectorAll(selector)).filter(shows).map(say).filter(Boolean);
  }

  function marks() {
    var out = {};
    document.querySelectorAll("#nav .nav-item").forEach(function (row) {
      var slot = row.querySelector(".nav-mark");
      var kind = ["ok", "off", "alert"].filter(function (k) { return slot.classList.contains(k); })[0];
      if (!kind) {
        return;
      }
      var word = row.querySelector(".sub");
      out[row.dataset.key.slice(4)] = kind + (kind !== "ok" && row.tipLines ? ": " + row.tipLines.join(" / ") : "") + (word ? " (" + word.textContent + ")" : "");
    });
    return out;
  }

  function seen() {
    var main = document.getElementById("main");
    var bar = main.querySelector(".savebar");
    var busy = Array.from(main.querySelectorAll('[aria-busy="true"]')).filter(shows).map(called);
    var tip = document.getElementById("nav-tip");
    var current = document.querySelector('#nav [aria-current="page"]');
    var tab = main.querySelector('[role="tab"][aria-selected="true"]');
    return {
      page: current ? current.dataset.key.slice(4) : "",
      tab: tab ? tab.dataset.key.slice(4) : "",
      focus: called(document.activeElement),
      status: document.getElementById("status").textContent,
      foot: say(document.getElementById("status")),
      dot: document.getElementById("dot").className,
      marks: marks(),
      dialogs: Array.from(document.querySelectorAll("dialog[open]")).map(say),
      notices: sayAll(main, ".banner, .mpservice"),
      errors: sayAll(main, ".error:not(.banner):not(.pline)"),
      problems: Array.from(main.querySelectorAll('[role="tab"] .tab-mark')).map(function (m) { return m.closest("[data-key]").dataset.key.slice(4) + ": " + m.title; }),
      bar: shows(bar) ? say(bar) : "",
      saved: say(main.querySelector(".restsaved")),
      tip: shows(tip) ? say(tip) : "",
      busy: busy,
      nav: Array.from(document.querySelectorAll("#nav [data-key]")).map(function (n) { return n.dataset.key.slice(4); }),
      side: Math.round(document.querySelector(".side").getBoundingClientRect().width)
    };
  }

  window.testPage = { seen: seen, say: say, shows: shows, called: called };
}());
