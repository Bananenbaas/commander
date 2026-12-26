/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var INSIDE = 20;
  var GROUPS = 16;
  var ROWS = 12;
  var BESIDE = 8;
  var BETWEEN = [
    { of: ".bpop-body:has(> .bflips:not([hidden])) > *, .bflips:not([hidden]) ~ .bstyle > .bfield", is: ROWS },
    { of: ".bcard, .bpop-body:not(:has(> .bflips:not([hidden]))) > *, .bcolor > .bfield, .bglyphs > .bfield, .bshow > *, .bdoes > :not(.note, .bwarned)", is: GROUPS },
    { of: ".bsteprow, .bvalue > *, .bruns > *, .brecord > *, .bsteprow-set.wide > :not(.note), .bpick > *, .bmap-form > .bfield", is: ROWS },
    { of: ".bplace, .chip, .btile, .btn, .bline, .bstyle .seg, .bfont > *, .bsteprow-set:not(.wide) > :not(.note), .bwords-pair > *, .bpop-foot > *", is: BESIDE }
  ];
  var PADDED = ".bcard, .bpop-foot, .bmap";

  function inFlow(n) {
    return testPage.shows(n) && !/absolute|fixed/.test(getComputedStyle(n).position);
  }

  function next(n) {
    var e = n.nextElementSibling;
    while (e && !inFlow(e)) {
      e = e.nextElementSibling;
    }
    return e;
  }

  function gap(a, b) {
    var one = a.getBoundingClientRect();
    var two = b.getBoundingClientRect();
    if (two.top >= one.bottom - 0.5) {
      return { by: two.top - one.bottom };
    }
    return two.left >= one.right - 0.5 ? { by: two.left - one.right, side: true } : null;
  }

  function named(n) {
    return n.dataset.key || n.className || n.localName;
  }

  function spacing() {
    var root = document.querySelector("dialog[open]") || document.querySelector(".bpage");
    var out = { count: 0, faults: [] };
    function test(what, is, want) {
      out.count += 1;
      if (Math.abs(is - want) > 0.6) {
        out.faults.push(what + ": " + Math.round(is * 10) / 10 + " px, want " + want);
      }
    }
    BETWEEN.forEach(function (rule) {
      Array.from(root.querySelectorAll(rule.of)).filter(inFlow).forEach(function (n) {
        var after = next(n);
        var is = after && after.matches(rule.of) ? gap(n, after) : null;
        if (is) {
          var group = after.matches(".bactions > .danger") || is.side && n.matches(".bmap-form > .bfield");
          test("between " + named(n) + " and " + named(after), is.by, group ? GROUPS : rule.is);
        }
      });
    });
    [root].concat(Array.from(root.querySelectorAll(PADDED))).filter(function (n) {
      return n.matches(PADDED) && testPage.shows(n) && inFlow(n.firstElementChild) && !n.firstElementChild.matches(".savebar");
    }).forEach(function (n) {
      test("from the edge of " + named(n) + " to what is in it", n.firstElementChild.getBoundingClientRect().left - n.getBoundingClientRect().left - n.clientLeft, INSIDE);
    });
    return out;
  }

  window.testLayout.spacing = spacing;
}());
