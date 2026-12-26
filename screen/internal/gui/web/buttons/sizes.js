/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var LARGEST = 106;
  var ENOUGH = 61;
  var SMALLEST = 44;
  var LEAST = 24;
  var GAP = 8;
  var GROUP = 16;
  var EDGE = 1;
  var ACTIONS = 86;
  var ACTIONS_MOST = 132;
  var PAGES = 48;
  var TWO_CARDS = 250;
  var WHOLE_LINES = 304;
  var SECOND_CARD = 236;
  var ONE_CARD = 340;
  var CARD_HEIGHT = 228;
  var UNDER_TALL = 112;
  var UNDER_WIDE = 352;

  function measure(of) {
    var under = of.pages > 1 ? PAGES : 0;
    var over = of.height - of.top - under;

    function high(k) {
      return Math.round(k * of.ratio);
    }

    function gridW(k) {
      return of.columns * (k + GAP) - GAP;
    }

    function gridH(k) {
      return of.rows * (high(k) + GAP) - GAP;
    }

    function previewH(k) {
      return 2 * high(k) + GAP;
    }

    function previewW(k) {
      return Math.round(previewH(k) / of.ratio);
    }

    function rest(k) {
      return Math.max(0, gridH(k) - previewH(k) - GAP + under);
    }

    function cardW(k) {
      return Math.floor((of.room - gridW(k) - 2 * GROUP) / 2);
    }

    function firstCard(k) {
      return Math.max(cardW(k), Math.min(WHOLE_LINES, 2 * cardW(k) - SECOND_CARD));
    }

    function largest(width, most) {
      var k = LARGEST;
      while (k > SMALLEST && (width(k) > of.room || (gridH(k) > most && high(k) > ENOUGH))) {
        k -= 1;
      }
      return k;
    }

    function thatFits() {
      var k = largest(gridW, over - UNDER_WIDE);
      while (k > LEAST && gridW(k) > of.room) {
        k -= 1;
      }
      return k;
    }

    function sizes(k, how) {
      return {
        k: k, kh: high(k), beside: !!how.beside, stacked: !!how.beside && !how.card, below: !!how.below, card: how.card || 0,
        previewW: previewW(k), previewH: previewH(k), gridW: gridW(k), rest: rest(k),
        actions: how.card ? Math.max(0, Math.min(ACTIONS_MOST, how.card - previewW(k) - GROUP)) : ACTIONS
      };
    }

    function rowOfAll(k) {
      return gridW(k) + previewW(k) + EDGE + 2 * GROUP + ACTIONS;
    }

    function rowOfSix(k) {
      return 8 * k + 6 * GAP + EDGE + 2 * GROUP + ACTIONS;
    }

    function tallGrid() {
      var k = largest(rowOfSix, over - UNDER_TALL);
      while (k < LARGEST && rest(k) < CARD_HEIGHT && cardW(k) >= TWO_CARDS) {
        k += 1;
      }
      if (cardW(k) >= TWO_CARDS) {
        return sizes(k, { beside: true, card: firstCard(k) });
      }
      return of.room - gridW(k) - GROUP >= ONE_CARD ? sizes(k, { beside: true }) : null;
    }

    function wideGrid() {
      var k = largest(rowOfAll, over - UNDER_WIDE);
      return rowOfAll(k) <= of.room ? sizes(k, {}) : sizes(thatFits(), { below: true });
    }

    return (of.rows > of.columns && tallGrid()) || wideGrid();
  }

  function apply(node, sizes) {
    [["--k", sizes.k], ["--kh", sizes.kh], ["--p", sizes.previewW], ["--ph", sizes.previewH], ["--gw", sizes.gridW], ["--rest", sizes.rest], ["--aw", sizes.actions], ["--card", sizes.card]].forEach(function (v) {
      node.style.setProperty(v[0], v[1] + "px");
    });
    node.classList.toggle("beside", sizes.beside);
    node.classList.toggle("stack", sizes.stacked);
    node.classList.toggle("below", sizes.below);
  }

  window.CommanderButtonSizes = { measure: measure, apply: apply };
})();
