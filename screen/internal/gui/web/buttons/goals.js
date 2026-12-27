/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords.place;
  var D = window.CommanderButtonDraft;
  var L = window.CommanderButtonLanding;

  function spotsOf(at) {
    return window.CommanderButtonGrid.places(at.shape).map(function (one) {
      return one.position;
    });
  }

  function lacksALight(button, at) {
    return !!button.state && !!at.list && at.states.indexOf(button.state) < 0;
  }

  function oneButton(o, api, store) {
    var from = o.places[0];
    var was = D.copy(store.at(from.page, from.position));
    var opened = store.opened([from]);

    function now() {
      return store.at(from.page, from.position);
    }

    function isHere(at) {
      return at.isHome && at.page === from.page;
    }

    function losesValue(at) {
      return !!now().plugin && !at.shape.can.value;
    }

    function needsStep(at) {
      var button = now();
      if (button.steps.length || button.plugin && !losesValue(at)) {
        return "";
      }
      if (lacksALight(button, at)) {
        return W.noStep[o.mode];
      }
      return losesValue(at) && !button.state ? W.needsStep(at.name, 1) : "";
    }

    return {
      heading: W[o.mode],
      isStill: function () {
        var button = now();
        return !!button && (D.alike(button, was) || store.isStill(opened));
      },
      takes: function (at, position) {
        if (needsStep(at) || isHere(at) && position === from.position) {
          return false;
        }
        return !D.find(at.list, at.page, position) || o.mode === "move" && isHere(at);
      },
      goal: function (at, position) {
        return { position: position };
      },
      shows: function (at) {
        return { list: at.list || [], here: isHere(at) ? [from.position] : [], lands: [], swaps: false };
      },
      says: function (at, isFull) {
        var problem = needsStep(at) || (isFull ? W.full[o.mode] : "");
        return {
          problem: problem, line: o.mode === "move" && isHere(at) ? W.choose : W.chooseEmpty,
          lost: losesValue(at) ? W.withoutValue(at.name, L.hasName(was)) : ""
        };
      }
    };
  }

  function severalButtons(o, api, store) {
    var was = o.places.map(function (at) {
      return D.copy(store.at(at.page, at.position));
    });
    var opened = store.opened(o.places);

    function swaps(at) {
      return o.mode === "move" && at.isHome && at.page === o.places[0].page;
    }

    function going(at) {
      return L.transferable(was, at.shape);
    }

    function landing(at, position) {
      var list = going(at);
      return at.list && list.length ? L.landing(at.shape, at.page, at.list, list, { columns: api.device.columns, position: list[0].position }, position, swaps(at)).spots : [];
    }

    function withoutSteps(at) {
      return !at.isHome && going(at).filter(function (button) {
        return !button.steps.length && !(button.plugin && at.shape.can.value) && (!button.state || lacksALight(button, at));
      })[0];
    }

    function takes(at, position) {
      var spots = withoutSteps(at) ? [] : landing(at, position);
      return spots.length > 0 && !(swaps(at) && spots.every(function (spot, i) { return spot === was[i].position; }));
    }

    function shown(at) {
      var usable = spotsOf(at).filter(function (position) {
        return takes(at, position);
      });
      return [at.over, was[0].position].concat(usable.filter(function (position) {
        return landing(at, position).every(function (spot) { return !D.find(at.list, at.page, spot); });
      }), usable).filter(function (position) {
        return usable.indexOf(position) >= 0;
      })[0];
    }

    function moved(at, spots) {
      var pairs = L.moves(was, spots);
      return at.list.filter(function (button) { return button.page === at.page; }).map(function (button) {
        var pair = pairs.filter(function (one) { return one.from === button.position; })[0];
        return pair ? Object.assign(D.copy(button), { position: pair.to }) : button;
      });
    }

    function shows(at) {
      var position = shown(at);
      var spots = position === undefined ? [] : landing(at, position);
      if (!spots.length) {
        return { list: at.list || [], here: [], lands: [], swaps: swaps(at) };
      }
      return {
        here: [], lands: spots, swaps: swaps(at),
        list: swaps(at) ? moved(at, spots) : at.list.concat(going(at).map(function (button, i) {
          return Object.assign(L.arrives(button, at.shape), { page: at.page, position: spots[i] });
        }))
      };
    }

    function problem(at) {
      var bare = withoutSteps(at);
      if (!going(at).length) {
        return W.needsStep(at.name, was.length);
      }
      return bare ? W.refused(o.mode, was.length, { why: "step", name: bare.title }, "", false) : "";
    }

    function line(at) {
      var hasPages = at.shape.pages.length > 1;
      var room = at.list && !swaps(at) ? L.empty(at.shape, at.page, at.list).length : was.length;
      if (room < going(at).length) {
        return W.tight(room, at.profile, hasPages);
      }
      return !at.list || shown(at) !== undefined ? W.preview(swaps(at)) : W.stuck(hasPages);
    }

    return {
      heading: W.severalTo(o.mode, was.length),
      previews: true,
      isStill: function () {
        return was.every(function (button) {
          var now = store.at(button.page, button.position);
          return !!now && D.alike(now, button);
        }) || store.isStill(opened) && was.every(function (button) { return !!store.at(button.page, button.position); });
      },
      takes: takes,
      goal: function (at, position) {
        return { position: position, spots: landing(at, position) };
      },
      shows: shows,
      says: function (at) {
        var values = at.shape.can.value ? 0 : going(at).filter(function (button) { return button.plugin; }).length;
        var stays = was.length - going(at).length;
        return { problem: problem(at), line: line(at), lost: [values ? W.values(at.name, values) : "", stays ? W.stays(o.mode, stays) : ""].filter(Boolean).join(" ") };
      }
    };
  }

  window.CommanderButtonGoals = {
    create: function (o, api, store) {
      return (o.places.length > 1 ? severalButtons : oneButton)(o, api, store);
    }
  };
})();
