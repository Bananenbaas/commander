/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var D = window.CommanderButtonDraft;
  var Work = window.CommanderButtonWork;
  var MIXED = window.CommanderMixed.ID;
  var LARGE_MOST = 4;
  var USES = {
    asText: function (w) { return w.show === "plugin" ? !!w.value.id : !!w.text.trim(); },
    frame: function () { return true; },
    symbolSize: function (w) { return !!w.symbol; },
    color: function (w) { return !!w.symbol || w.frame; },
    titleColor: Work.hasWords, titleSize: Work.hasWords, font: Work.hasWords
  };

  function different(values) {
    return values.filter(function (value, i) {
      return values.indexOf(value) === i;
    });
  }

  function stageOf(ctx) {
    var node = ctx.api.el("div", "bpop-stage");
    var together = window.CommanderButtonTogether.create(ctx.api.el);
    node.appendChild(together.node);
    return {
      node: node,
      refresh: function () {
        together.draw(ctx.previews());
      }
    };
  }

  function create(places, api, store, pictures) {
    var work = {};
    var was = places.map(function (at) {
      return D.copy(store.at(at.page, at.position));
    }).filter(Boolean);
    var latest = was.map(function () {
      return pictures.latest(was.length > LARGE_MOST);
    });

    function sizeOf(w) {
      return window.CommanderIconSize.sizeOf(w, api.device);
    }

    function read(w, field) {
      return field === "symbolSize" ? sizeOf(w).size : window.CommanderButtonOne.read(w, field);
    }

    function uses(w, field) {
      return w.show === "picture" ? ["titleColor", "titleSize", "font"].indexOf(field) >= 0 : USES[field](w);
    }

    function set(w, field, value) {
      if (w.show === "picture" && !uses(w, field)) {
        return false;
      }
      var is = value !== undefined && (field !== "asText" || USES.asText(w)) && (field === "symbolSize" ? w.symbolSize : read(w, field)) !== value;
      if (is) {
        w[field] = field === "titleSize" && value === "medium" ? "" : value;
      }
      return is;
    }

    function shaped(button) {
      var w = Work.begin(button, button, api.device);
      var keeps = work.asText === false && !w.symbol;
      var texts = set(w, "asText", keeps ? undefined : work.asText);
      return { work: w, isOther: set(w, "frame", work.frame) || texts };
    }

    function finish(button) {
      if (!D.hasLook(button)) {
        return D.copy(button);
      }
      var one = shaped(button);
      ["symbolSize", "color", "titleColor", "titleSize", "font"].forEach(function (field) {
        one.isOther = set(one.work, field, work[field]) || one.isOther;
      });
      return one.isOther ? Work.finish(one.work) : D.copy(button);
    }

    function now() {
      return was.map(finish);
    }

    function users(field) {
      var isShape = field === "asText" || field === "frame";
      return was.filter(D.hasLook).map(function (button) {
        return isShape ? Work.begin(button, button, api.device) : shaped(button).work;
      }).filter(function (w) {
        return uses(w, field);
      });
    }

    function own(field) {
      return different(users(field).map(function (w) {
        return read(w, field);
      }));
    }

    function byThemselves() {
      return different(users("symbolSize").map(function (w) {
        return sizeOf(Object.assign({}, w, { symbolSize: null })).size;
      }));
    }

    function mixed(field) {
      var values = own(field);
      if (values.length < 2 && field === "symbolSize" && work.symbolSize === null) {
        values = byThemselves();
      }
      return values.length > 1 ? values : null;
    }

    function readAll(field) {
      if (field === "symbolSize" && work.symbolSize === null) {
        return byThemselves().length > 1 ? MIXED : null;
      }
      return work[field] !== undefined ? work[field] : mixed(field) ? MIXED : own(field)[0];
    }

    function nameOf(button) {
      var text = button.plugin ? window.CommanderOffers.nameOf(plugins(), "values", button.plugin, button.pluginValue) : button.title;
      return text.replace(/\s+/g, " ").trim() || W.page.place(Math.floor(button.position / api.device.columns) + 1, button.position % api.device.columns + 1);
    }

    function plugins() {
      return typeof api.plugins === "function" ? api.plugins() : [];
    }

    function previews() {
      return now().map(function (button, i) {
        return latest[i](button);
      });
    }

    return {
      isNew: false, work: work, steps: { 2: { name: W.several.look(was.length), parts: ["flipsOfAll", "lookOfAll", "ends"] } }, stage: stageOf,
      finish: now,
      context: {
        previews: previews, read: readAll, mixed: mixed,
        at: function (position) {
          var i = was.map(function (button) {
            return button.position;
          }).indexOf(position);
          return i < 0 ? null : { button: now()[i], drawn: latest[i](now()[i]) };
        },
        uses: function (field) {
          return users(field).length > 0;
        },
        fonts: function () {
          return users("font").map(function (w) {
            return w.font;
          });
        },
        iconSize: function () {
          var all = users("symbolSize").map(function (w) {
            return sizeOf(Object.assign({}, w, work.symbolSize === undefined ? {} : { symbolSize: work.symbolSize }));
          });
          var most = Math.min.apply(Math, all.map(function (one) {
            return one.most;
          }));
          return {
            most: most, size: Math.min(all[0].size, most),
            isOwn: readAll("symbolSize") === MIXED || all.every(function (one) {
              return one.isOwn;
            })
          };
        },
        isTextCut: function () {
          return false;
        },
        keepText: function () {
          return work.asText !== false ? [] : was.filter(function (button) {
            return !button.picture && !button.symbol;
          }).map(nameOf);
        },
        hasPictures: !was.every(D.hasLook)
      },
      edit: function (fields, fn) {
        fn(work);
      },
      problems: function (errors) {
        return { errors: [], text: different(errors.map(function (e) {
          return W.several.problem(nameOf(D.find(was, e.page, e.position)), e.message);
        })).join(" ") };
      },
      nothing: function () {
        return "";
      },
      isEmpty: function () {
        return false;
      },
      values: function () {
        return now().filter(function (button) {
          return !!button.plugin;
        });
      }
    };
  }

  window.CommanderButtonSeveral = { create: create };
})();