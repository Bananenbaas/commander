/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var still = new CSSStyleSheet();
  still.replaceSync("*, *::before, *::after, *::backdrop { animation: none !important; transition: none !important; caret-color: transparent !important; caret-animation: manual !important; }");
  document.adoptedStyleSheets = [still];
  document.addEventListener("DOMContentLoaded", function () {
    document.documentElement.spellcheck = false;
  });

  function frame() {
    return new Promise(function (resolve) {
      requestAnimationFrame(resolve);
    });
  }

  var changed = false;
  new MutationObserver(function () {
    changed = true;
  }).observe(document, { subtree: true, childList: true, characterData: true, attributes: true });

  async function drawn() {
    if (changed) {
      changed = false;
      await frame();
      await frame();
    }
  }

  async function settled() {
    await document.fonts.ready;
    await Promise.all(Array.from(document.images).map(function (n) {
      return n.decode().catch(function () {});
    }));
    await frame();
    await frame();
  }

  function attributes(n) {
    var out = {};
    Array.from(n.attributes).forEach(function (a) {
      out[a.name] = a.value;
    });
    if (n.matches("input, select, textarea")) {
      out["(value)"] = n.value;
    }
    if (n.matches("input")) {
      out["(checked)"] = String(n.checked) + (n.indeterminate ? ", indeterminate" : "");
    }
    if (n.matches("dialog:modal")) {
      out["(modal)"] = "true";
    }
    if (n.scrollTop || n.scrollLeft) {
      out["(scrolled)"] = Math.round(n.scrollLeft) + ", " + Math.round(n.scrollTop);
    }
    return out;
  }

  async function look() {
    await settled();
    var boxes = [];
    var focus = "";

    function part(n) {
      if (n.nodeType === Node.TEXT_NODE) {
        return n.data.trim() ? { text: n.data } : null;
      }
      if (n.nodeType !== Node.ELEMENT_NODE || n.localName === "script") {
        return null;
      }
      var r = n.getBoundingClientRect();
      boxes.push([Math.floor(r.left), Math.floor(r.top), Math.ceil(r.right), Math.ceil(r.bottom)]);
      if (n === document.activeElement) {
        focus = String(boxes.length - 1);
      }
      return { tag: n.localName, attrs: attributes(n), parts: Array.from(n.childNodes).map(part).filter(Boolean) };
    }

    var body = part(document.body);
    var page = attributes(document.documentElement);
    page["(title)"] = document.title;
    return { page: page, body: body, boxes: boxes, focus: focus };
  }

  window.testDrawn = drawn;
  window.testLook = look;
}());
