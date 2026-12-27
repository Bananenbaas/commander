/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var paints = null;
  var whiteText = "";

  function hasPlace(device, page, position) {
    return position >= 0 && position < device.columns * device.rows && device.pages.indexOf(page) >= 0 &&
      !device.missing.some(function (m) {
        return m.page === page && m.position === position;
      });
  }

  function copy(v) {
    return JSON.parse(JSON.stringify(v));
  }

  function find(list, page, position) {
    return list.filter(function (b) {
      return b.page === page && b.position === position;
    })[0] || null;
  }

  function samePlace(a, b) {
    return a.page === b.page && a.position === b.position;
  }

  function without(list, at) {
    return list.filter(function (b) {
      return !samePlace(b, at);
    });
  }

  function valueOf(id) {
    return getComputedStyle(document.documentElement).getPropertyValue("--paint-" + id).trim().toUpperCase();
  }

  function allPaints() {
    if (!paints) {
      paints = Object.keys(W.looks.paints).map(function (id) {
        return { id: id, name: W.looks.paints[id], value: valueOf(id) };
      });
    }
    return paints;
  }

  function white() {
    whiteText = whiteText || valueOf("text");
    return whiteText;
  }

  function newButton(device, page, position) {
    var at = device.newTitle;
    return {
      page: page, position: position, title: "",
      titleX: at ? at.x : null, titleY: at ? at.y : null, titleSize: "", font: "",
      label: "", color: allPaints()[0].value,
      symbol: "", picture: "", pictureZoom: null, pictureX: null, pictureY: null,
      steps: [], hold: false, confirmMs: 0, state: "",
      plugin: "", pluginValue: "", pluginText: "",
      frame: true, hideTitle: false, symbolSize: null, titleColor: white(), titleOnKey: false
    };
  }

  function sorted(list) {
    return list.slice().sort(function (a, b) {
      return a.page - b.page || a.position - b.position;
    });
  }

  function canonical(v) {
    if (Array.isArray(v)) {
      return "[" + v.map(canonical).join(",") + "]";
    }
    if (v && typeof v === "object") {
      return "{" + Object.keys(v).sort().map(function (k) {
        return JSON.stringify(k) + ":" + canonical(v[k]);
      }).join(",") + "}";
    }
    return JSON.stringify(v === undefined ? null : v);
  }

  function same(a, b) {
    return canonical(sorted(a)) === canonical(sorted(b));
  }

  function atPlaces(lists, fn) {
    var seen = {};
    [].concat.apply([], lists).forEach(function (b) {
      var key = b.page + ":" + b.position;
      if (!seen[key]) {
        seen[key] = true;
        fn.apply(null, lists.map(function (list) {
          return find(list, b.page, b.position);
        }));
      }
    });
  }

  function alike(a, b) {
    return canonical(a) === canonical(b);
  }

  function areAlike(list) {
    return list.every(function (one) {
      return alike(one, list[0]);
    });
  }

  function sameButton(a, b) {
    var anywhere = { page: 0, position: 0, confirmOff: null };
    return alike(Object.assign({}, a, anywhere), Object.assign({}, b, anywhere));
  }

  function isAt(list, button, at) {
    var there = find(list, at.page, at.position);
    return !!there && sameButton(there, button);
  }

  function movesOf(was, now) {
    var gone = was.filter(function (b) {
      return !isAt(now, b, b);
    });
    return now.filter(function (b) {
      return !isAt(was, b, b);
    }).map(function (b) {
      var from = gone.filter(function (old) {
        return sameButton(old, b);
      })[0];
      gone = gone.filter(function (old) {
        return old !== from;
      });
      return from ? [from, b] : null;
    }).filter(Boolean);
  }

  function staysMine(was, draft, now) {
    var moves = movesOf(was, now);
    var pulled = [];
    function isMine(at) {
      return !alike(find(was, at.page, at.position), find(draft, at.page, at.position)) || pulled.some(function (one) {
        return samePlace(one, at);
      });
    }
    for (var more = true; more;) {
      var next = moves.filter(function (move) {
        return isMine(move[0]) !== isMine(move[1]);
      })[0];
      more = !!next;
      if (next) {
        pulled.push(isMine(next[0]) ? next[1] : next[0]);
      }
    }
    return { at: isMine, pulls: pulled.length > 0 };
  }

  function rebase(was, draft, now) {
    var out = [];
    var stays = staysMine(was, draft, now);
    atPlaces([was, draft, now], function (old, mine, fresh) {
      var button = stays.at(old || mine || fresh) ? mine : fresh;
      if (button) {
        out.push(copy(button));
      }
    });
    return out;
  }

  function clash(was, draft, now) {
    var found = staysMine(was, draft, now).pulls;
    atPlaces([was, draft, now], function (old, mine, fresh) {
      found = found || !alike(old, mine) && !alike(old, fresh) && !alike(mine, fresh);
    });
    return found;
  }

  function swap(list, from, to) {
    var out = copy(list);
    var button = find(out, from.page, from.position);
    var other = find(out, to.page, to.position);
    if (button) {
      if (other) {
        other.page = from.page;
        other.position = from.position;
        delete other.confirmOff;
      }
      button.page = to.page;
      button.position = to.position;
      delete button.confirmOff;
    }
    return out;
  }

  function holdingOff(button) {
    var off = button.confirmOff;
    return off && samePlace(off, button) && !button.confirmMs && Array.isArray(off.actions) ? off.actions : [];
  }

  function hasLook(button) {
    return !button.picture;
  }

  function look(button) {
    var out = {};
    ["title", "titleX", "titleY", "titleSize", "font", "label", "color", "symbol", "picture", "pictureZoom", "pictureX",
      "pictureY", "plugin", "pluginValue", "pluginText", "frame", "hideTitle", "symbolSize", "titleColor", "titleOnKey"].forEach(function (key) {
      out[key] = button[key];
    });
    return out;
  }

  function lookKey(button) {
    return canonical(look(button));
  }

  function stepKind(step) {
    if (Array.isArray(step.keys)) {
      return "keys";
    }
    if (step.waitMs !== undefined && step.waitMs !== null) {
      return "wait";
    }
    return ["run", "open", "plugin", "game"].filter(function (kind) {
      return typeof step[kind] === "string";
    })[0] || "";
  }

  function stepProblem(step) {
    var kind = stepKind(step);
    if (kind === "keys" && !step.keys.length) {
      return W.checks.noKeys;
    }
    if (kind === "wait" && !(step.waitMs >= 1 && step.waitMs <= window.CommanderKeys.WAIT_MAX && step.waitMs % 1 === 0)) {
      return W.checks.wait;
    }
    if (kind === "run" && !step.run.trim()) {
      return W.checks.noProgram;
    }
    return kind === "open" && !step.open.trim() ? W.checks.noTarget : "";
  }

  function pageChecks(list, noLights) {
    var out = [];
    sorted(list).forEach(function (b) {
      function bad(step, message) {
        out.push({ page: b.page, position: b.position, field: "action", step: step, message: message });
      }
      if (!b.steps.length && !b.state && !b.plugin) {
        bad(-1, noLights ? W.checks.noStepHere : W.checks.noStep);
      }
      b.steps.forEach(function (step, i) {
        var message = stepProblem(step);
        if (message) {
          bad(i, message);
        }
      });
    });
    return out;
  }

  function splitArgs(text) {
    var out = [];
    var word = "";
    var quoted = false;
    var has = false;
    var skip = false;
    text.split("").forEach(function (ch, i, all) {
      if (skip) {
        skip = false;
      } else if (ch === "\"") {
        skip = quoted && all[i + 1] === "\"";
        quoted = skip || !quoted;
        word += skip ? ch : "";
        has = true;
      } else if (quoted || !/\s/.test(ch)) {
        word += ch;
        has = true;
      } else if (has) {
        out.push(word);
        word = "";
        has = false;
      }
    });
    return has ? out.concat([word]) : out;
  }

  function joinArgs(args) {
    return (Array.isArray(args) ? args : []).map(function (a) {
      a = String(a);
      return a === "" || /[\s"]/.test(a) ? "\"" + a.replace(/"/g, "\"\"") + "\"" : a;
    }).join(" ");
  }

  function isOther(was, now) {
    return !!was && !!now && was !== now;
  }

  function replaced(was, now) {
    var isSameName = !!now.name && now.name === was.name;
    return isOther(was.file, now.file) && !isSameName && { was: was.name || "", now: now.name || "" };
  }

  window.CommanderButtonDraft = {
    white: white, isOther: isOther, replaced: replaced,
    hasPlace: hasPlace, copy: copy, find: find, samePlace: samePlace, without: without, newButton: newButton, sorted: sorted, same: same, hasLook: hasLook, look: look, lookKey: lookKey,
    alike: alike, areAlike: areAlike, sameButton: sameButton, rebase: rebase, clash: clash, swap: swap, holdingOff: holdingOff, pageChecks: pageChecks, stepKind: stepKind, splitArgs: splitArgs, joinArgs: joinArgs, paints: allPaints
  };
})();