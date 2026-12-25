/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function newest() {
    var last = 0;
    return function () {
      last += 1;
      var mine = last;
      return function () {
        return mine === last;
      };
    };
  }

  window.CommanderCommon = { newest: newest };
})();
