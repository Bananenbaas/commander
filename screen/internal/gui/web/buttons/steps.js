/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords.steps;
  var D = window.CommanderButtonDraft;
  var K = window.CommanderKeys;
  var F = window.CommanderFields;
  var UP = "\u2191";
  var DOWN = "\u2193";
  var CROSS = "\u00d7";
  var FIRST_WAIT = 100;
  var LONGEST_KEYS = 13;
  var LONGEST_TEXT = 20;
  var made = 0;

  function el(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    (kids || []).forEach(function (k) {
      n.appendChild(k);
    });
    return n;
  }

  function said(cls, text) {
    var n = el("span", cls);
    n.textContent = text;
    return n;
  }

  function isLight(step) {
    return typeof step.state === "string";
  }

  function kindOf(step) {
    return isLight(step) ? "state" : D.stepKind(step);
  }

  function acting(steps) {
    return steps.filter(function (step) {
      return !isLight(step);
    });
  }

  function foundAction(ctx, step) {
    return window.CommanderOffers.find(ctx.plugins(), "actions", step.plugin, step.action);
  }

  function named(names) {
    return names.map(function (name) {
      return { id: name, name: name };
    });
  }

  function games(ctx) {
    var names = ctx.games();
    return names.length ? names : ["Desktop"];
  }

  function short(text, most) {
    return text.length <= most ? text : text.slice(0, most + 1).replace(/\s+\S*$/, "").slice(0, most).replace(/[\s:]+$/, "");
  }

  function nameOfAction(ctx, work, step) {
    var key = step.plugin + "\n" + step.action;
    var name = window.CommanderOffers.titleOf(foundAction(ctx, step));
    work.names = work.names || {};
    if (name || !work.names[key]) {
      work.names[key] = name || step.action;
    }
    return work.names[key];
  }

  function textOf(ctx, work, step) {
    var kind = kindOf(step);
    if (kind === "keys") {
      var names = step.keys.map(K.capLabel);
      var together = names.join("+");
      return together.length <= LONGEST_KEYS ? together : names[names.length - 1];
    }
    if (kind === "run") {
      return step.run.split(/[\\/]/).pop().replace(/\.\w+$/, "") || W.program;
    }
    if (kind === "plugin") {
      return nameOfAction(ctx, work, step);
    }
    return { open: W.onButton.open, game: step.game, state: W.onButton.light }[kind] || "";
  }

  function take(work, fits) {
    work.text = fits.text;
    work.isSmaller = fits.isSmaller;
  }

  function measured(ctx, work, mine, onAnswer) {
    var by = work.by.text;
    if (work.fits && D.alike(work.fits.look, mine.look)) {
      return work.fits;
    }
    work.fits = mine;
    ctx.wait("title", ctx.api.call("fitTitle", mine.look).then(function (res) {
      if (res && res.title) {
        onAnswer(res);
      }
      if (work.fits === mine && work.by.text === by && (work.text !== mine.text || work.isSmaller !== mine.isSmaller)) {
        ctx.edit("title", function (w) {
          take(w, mine);
        });
      }
    }, function () {}));
    return mine;
  }

  function beside(ctx, work) {
    if (work.show === "picture" && work.over) {
      return { device: ctx.device.id, pictureText: true, titleX: work.titleX, titleY: work.titleY, titleOnKey: work.titleOnKey };
    }
    var look = work.frame ? {} : { frame: false, symbol: work.symbol };
    if (!ctx.device.frame) {
      return look;
    }
    var isPlaced = !window.CommanderCrop.fillsKey(work, ctx.device);
    return Object.assign(look, {
      device: ctx.device.id, symbol: work.symbol, symbolSize: !work.symbol ? null : work.isLargest ? 100 : work.symbolSize,
      titleX: isPlaced ? work.titleX : null, titleY: isPlaced ? work.titleY : null
    });
  }

  function cutText(ctx, work, whole, least) {
    var text = short(whole, LONGEST_TEXT);
    var mine = { look: Object.assign({ title: text, titleSize: work.titleSize, font: work.font }, beside(ctx, work)), text: text, isSmaller: false };
    return measured(ctx, work, mine, function (fits) {
      mine.text = fits.title === text ? text : least || short(text, fits.title.length);
    });
  }

  function wholeName(ctx, work, name) {
    var at = work.titleX === null ? null : 0.5;
    var look = { title: name, titleSize: work.titleSize || (work.isSized ? "medium" : ""), font: work.font, titleX: at, titleY: at, name: true };
    Object.assign(look, beside(ctx, work));
    var last = work.fits && work.fits.look.title === name ? work.fits : { text: name, isSmaller: false };
    var mine = { look: look, text: last.text, isSmaller: last.isSmaller };
    return measured(ctx, work, mine, function (fits) {
      mine.text = fits.title;
      mine.isSmaller = !look.titleSize && fits.titleSize === "small";
    });
  }

  function firstNamed(ctx, work) {
    return work.steps.filter(function (step) {
      return !!textOf(ctx, work, step);
    })[0];
  }

  function followStep(ctx, work, step) {
    var kind = step ? kindOf(step) : "";
    var text = step ? textOf(ctx, work, step) : "";
    if (!step) {
      return { text: "", isSmaller: false };
    }
    return kind === "plugin" ? wholeName(ctx, work, text) : cutText(ctx, work, text, kind === "keys" ? K.capLabel(step.keys[step.keys.length - 1]) : "");
  }

  function followText(ctx, work) {
    if (work.by.text === "value") {
      take(work, cutText(ctx, work, work.value.name, ""));
    } else if (work.by.text === "step") {
      take(work, followStep(ctx, work, firstNamed(ctx, work)));
    } else if (work.by.text === "line") {
      take(work, wholeName(ctx, work, work.only.text));
    }
  }

  function followIcon(ctx, work) {
    if (work.by.symbol === "step") {
      bringIcon(ctx, work, work.steps.filter(isAction)[0], "step");
    }
  }

  function isAction(step) {
    return kindOf(step) === "plugin";
  }

  function bringIcon(ctx, work, step, by) {
    var found = step ? foundAction(ctx, step) : null;
    window.CommanderButtonIcons.bring(ctx, work, by, found && found.line ? window.CommanderOffers.iconOf(found.line, found.choice) :
      { of: found ? step.plugin + "/" + step.action : "", id: "" });
  }

  function takesAnIcon(ctx, work, steps) {
    return ctx.isNew && work.show !== "picture" && !work.symbol && steps.some(isAction) && !work.steps.some(isAction);
  }

  function put(ctx, steps) {
    ctx.edit("action", function (work) {
      var isBlank = (!work.show || work.show === "text") && !work.text.trim() && !work.symbol;
      if (!work.steps.length && isBlank) {
        work.show = "text";
        work.by.text = "step";
      }
      if (work.by.symbol !== "user" && (!work.steps.length && isBlank || takesAnIcon(ctx, work, steps))) {
        work.by.symbol = "step";
        work.brought = { of: "", path: "" };
      }
      var light = work.steps.filter(isLight);
      work.steps = acting(work.steps).concat(steps, light);
      work.by.steps = "user";
      followIcon(ctx, work);
    });
  }

  function change(ctx, step, fn) {
    if (ctx.work.steps.indexOf(step) >= 0) {
      ctx.edit(isLight(step) ? "state" : "action", function (work) {
        fn(step, work);
        work.by.steps = "user";
        followIcon(ctx, work);
      });
    }
  }

  function fresh(ctx, kind) {
    return {
      wait: function () { return { waitMs: FIRST_WAIT }; },
      run: function () { return { run: "", args: [] }; },
      open: function () { return { open: "" }; },
      game: function () { return { game: games(ctx)[0] }; },
      state: function () { return { state: ctx.states()[0] }; }
    }[kind]();
  }

  function own(ctx) {
    var hasLight = ctx.states().length > 0 && !ctx.work.steps.some(isLight);
    return ["keys", "run", "open", "game", "state", "wait"].filter(function (kind) {
      return kind !== "state" || hasLight;
    }).map(function (kind) {
      return { id: kind, name: W.kinds[kind].name, help: W.kinds[kind].help };
    }).concat([{ id: "record", name: window.CommanderButtonWords.recording.start, help: "" }]);
  }

  function typed(key, name, onInput) {
    var input = F.text({ key: key, onInput: onInput });
    var row = F.row(name, input);
    return {
      node: row.node, say: row.say, input: input,
      set: function (text) {
        F.setValue(input, text);
        input.title = text;
      }
    };
  }

  function choice(key, name, onPick) {
    var list = F.list({ key: key, onPick: onPick });
    return { row: F.row(name, list.node), list: list };
  }

  function browseButton(ctx, on, step, o) {
    var button = F.small({ key: "", text: o.text, onClick: function () {
      if (on.picking) {
        return;
      }
      var before = step[o.field];
      on.picking = { step: step, call: o.call };
      change(ctx, step, function () {});
      ctx.wait("action", ctx.api.call(o.call).then(function (res) {
        return { path: res && typeof res.path === "string" ? res.path : "", error: "" };
      }, function (err) {
        return { path: "", error: ctx.api.plainError(window.CommanderButtonWords.shows.noDialog, err) };
      }).then(function (got) {
        on.picking = null;
        change(ctx, step, function () {
          if (got.path && step[o.field] === before) {
            step[o.field] = got.path;
          }
        });
        on.draw();
        return ctx.work.steps.indexOf(step) >= 0 ? got.error : "";
      }), function () {
        return ctx.work.steps.indexOf(step);
      });
    } });
    return {
      node: button,
      draw: function (at) {
        var open = !!on.picking && on.picking.step === step && on.picking.call === o.call;
        button.setAttribute("data-key", "pop:" + o.key + ":" + at);
        F.setText(button.firstElementChild, open ? window.CommanderButtonWords.shows.choosing : o.text);
        ["aria-busy", "aria-disabled"].forEach(function (name) {
          if (open) {
            button.setAttribute(name, "true");
          } else {
            button.removeAttribute(name);
          }
        });
      }
    };
  }

  function withBrowse(ctx, on, step, field, buttons) {
    var all = buttons.map(function (o) {
      return browseButton(ctx, on, step, o);
    });
    field.node.classList.add("bpath");
    field.input.after(el("div", "bbrowse", all.map(function (b) {
      return b.node;
    })));
    return all;
  }

  var FIELDS = {
    keys: function (ctx, step, on) {
      var caps = el("span", "bcaps");
      var again = F.small({ key: "", text: window.CommanderButtonWords.page.change, onClick: function () {
        on.record(step);
      } });
      var error = el("p", "note error");
      var shown = "";
      return {
        nodes: [el("div", "binline", [caps, again]), error], first: again, keyed: { keys: again }, error: error,
        draw: function () {
          if (shown !== step.keys.join()) {
            shown = step.keys.join();
            K.caps(step.keys, caps);
          }
        }
      };
    },
    wait: function (ctx, step) {
      var input = F.text({ key: "", onInput: function (text) {
        change(ctx, step, function () {
          step.waitMs = text.trim() === "" || !isFinite(Number(text)) ? 0 : Number(text);
        });
      } });
      var unit = said("bunit", W.unit);
      var row = F.row(W.time, el("div", "binline", [input, unit]));
      input.type = "number";
      input.min = "1";
      input.max = String(K.WAIT_MAX);
      input.step = "1";
      input.classList.add("bshort");
      return {
        nodes: [row.node], first: input, keyed: { time: input }, say: row.say,
        draw: function () {
          F.setValue(input, step.waitMs > 0 ? step.waitMs : "");
        }
      };
    },
    run: function (ctx, step, on) {
      var program = typed("", W.program, function (text) {
        change(ctx, step, function () {
          step.run = text;
        });
      });
      var rest = typed("", W.arguments, function (text) {
        change(ctx, step, function () {
          step.args = D.splitArgs(text);
        });
      });
      var browse = withBrowse(ctx, on, step, program, [{ key: "browse", text: W.browse, field: "run", call: "__pickProgram" }]);
      return {
        nodes: [program.node, rest.node], wide: true, first: program.input, keyed: { program: program.input, arguments: rest.input }, say: program.say, browse: browse,
        draw: function () {
          program.set(step.run);
          if (!D.alike(D.splitArgs(rest.input.value), step.args || [])) {
            rest.set(D.joinArgs(step.args));
          }
          rest.input.title = rest.input.value;
        }
      };
    },
    open: function (ctx, step, on) {
      var target = typed("", W.target, function (text) {
        change(ctx, step, function () {
          step.open = text;
        });
      });
      var browse = withBrowse(ctx, on, step, target, [
        { key: "browse-file", text: W.browseFile, field: "open", call: "__pickFile" },
        { key: "browse-folder", text: W.browseFolder, field: "open", call: "__pickFolder" }
      ]);
      return {
        nodes: [target.node], wide: true, first: target.input, keyed: { target: target.input }, say: target.say, browse: browse,
        name: function () {
          return window.CommanderButtonCards.targetName(step.open);
        },
        draw: function () {
          target.set(step.open);
        }
      };
    },
    plugin: function (ctx, step) {
      var action = window.CommanderButtonValue.field(ctx, {
        what: "actions", key: "", label: W.action,
        find: function (plugins, chosen) {
          return window.CommanderOffers.find(plugins, "actions", chosen.plugin, chosen.action);
        },
        chosen: function () {
          return { plugin: step.plugin, id: "", action: step.action };
        },
        onPick: function (line, one) {
          change(ctx, step, function () {
            step.plugin = line.plugin;
            step.action = (one || line).id;
          });
        }
      });
      var does = choice("", W.choice, function (id) {
        change(ctx, step, function () {
          step.action = id;
        });
      });
      return {
        nodes: [action.node, does.row.node], wide: true, first: action.button, say: action.say, keyed: { action: action.button, choice: does.list.node },
        draw: function () {
          var line = action.draw().line;
          does.row.node.hidden = !line || !line.choices.length;
          does.list.set(line ? line.choices.map(function (one) {
            return { id: one.id, name: one.choice };
          }) : [], step.action);
        }
      };
    },
    game: function (ctx, step) {
      var game = choice("", W.profile, function (name) {
        change(ctx, step, function () {
          step.game = name;
        });
      });
      return {
        nodes: [game.row.node], first: game.list.node, keyed: { profile: game.list.node }, say: game.row.say,
        draw: function () {
          game.list.set(named(games(ctx)), step.game);
        }
      };
    },
    state: function (ctx, step) {
      var light = choice("", W.light, function (name) {
        change(ctx, step, function () {
          step.state = name;
        });
      });
      return {
        nodes: [light.row.node], first: light.list.node, keyed: { light: light.list.node }, say: light.row.say,
        draw: function () {
          light.list.set(named(ctx.states()), step.state);
        }
      };
    },
    "": function () {
      return { nodes: [], first: null, keyed: {}, draw: function () {} };
    }
  };

  function mark(sign, onClick) {
    var b = el("button", "bsmall bicon");
    b.type = "button";
    b.textContent = sign;
    b.addEventListener("click", onClick);
    return b;
  }

  function arrow(sign, move) {
    var button = mark(sign, function () {
      if (button.tabIndex === 0) {
        move();
      }
    });
    return button;
  }

  function usable(button, on) {
    button.setAttribute("aria-disabled", String(!on));
    button.tabIndex = on ? 0 : -1;
  }

  function row(ctx, step, on) {
    var kind = kindOf(step);
    var fields = FIELDS[kind](ctx, step, on);
    var words = kind ? W.kinds[kind] : { name: W.unknown, help: "" };
    var number = said("bsteprow-number", "");
    var name = said("bsteprow-name", words.name);
    var what = el("div", "bsteprow-what", [name]);
    var help = words.help ? F.help({ key: "", name: W.about(words.name), text: words.help }) : null;
    var set = el("div", "bsteprow-set" + (fields.wide ? " wide" : ""), [what].concat(fields.nodes));
    var up = arrow(UP, function () { on.move(step, -1); });
    var down = arrow(DOWN, function () { on.move(step, 1); });
    var remove = mark(CROSS, function () { on.remove(step); });
    var arrows = el("span", "larrows", [up, down]);
    var node = el("li", "bsteprow", [number, set, arrows, remove]);
    if (help) {
      what.appendChild(help.node);
    }
    made += 1;
    number.id = "bsteprow-n" + made;
    name.id = "bsteprow-w" + made;
    set.setAttribute("role", "group");
    remove.classList.add("bremove");
    ["click", "focusin"].forEach(function (type) {
      node.addEventListener(type, function () {
        on.choose(step);
      });
    });

    function keys(at) {
      Object.keys(fields.keyed).forEach(function (key) {
        fields.keyed[key].setAttribute("data-key", "pop:" + key + ":" + at);
      });
      if (help) {
        help.node.firstElementChild.setAttribute("data-key", "pop:help:" + at);
      }
      [[up, "up", W.up], [down, "down", W.down], [remove, "remove", W.remove]].forEach(function (b) {
        b[0].setAttribute("data-key", "pop:" + b[1] + ":" + at);
        b[0].setAttribute("aria-label", b[2](at + 1));
      });
    }

    return {
      step: step, node: node, up: up, down: down, remove: remove,
      draw: function (at, view) {
        var shows = view.chosen === step || !kind;
        keys(at);
        F.setText(number, view.many ? String(at + 1) : "");
        number.hidden = !view.many;
        set.setAttribute("aria-labelledby", (view.many ? number.id + " " : "") + name.id);
        arrows.hidden = view.movable < 2;
        arrows.style.visibility = shows && !isLight(step) ? "" : "hidden";
        remove.style.visibility = shows || !view.many ? "" : "hidden";
        usable(up, at > 0);
        usable(down, at < view.movable - 1);
        node.classList.toggle("on", view.many && view.chosen === step);
        F.setText(name, fields.name ? fields.name() : words.name);
        fields.draw();
        (fields.browse || []).forEach(function (b) {
          b.draw(at);
        });
        var wrong = ctx.errors(isLight(step) ? "state" : "action", isLight(step) ? undefined : at);
        if (fields.say) {
          fields.say(wrong);
        } else if (fields.error) {
          F.setText(fields.error, wrong);
          fields.error.hidden = !wrong;
        }
      },
      focus: function () {
        (fields.first || remove).focus();
      }
    };
  }

  window.CommanderButtonSteps = { row: row, own: own, fresh: fresh, put: put, change: change, followText: followText, followIcon: followIcon, bringIcon: bringIcon, acting: acting, kindOf: kindOf };
})();
