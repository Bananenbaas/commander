/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var D = window.CommanderButtonDraft;
  var L = window.CommanderButtonLanding;
  var words = window.CommanderButtonWords.page;
  var place = window.CommanderButtonWords.place;

  function overlaps(a, b) {
    return a.items.some(function (one) {
      return b.items.some(function (other) {
        return D.samePlace(one, other);
      });
    });
  }

  function dropFrom(job, later) {
    var stays = job.items.map(function (one) {
      return !later.items.some(function (other) {
        return D.samePlace(one, other);
      });
    });
    function rest(list) {
      return list.filter(function (one, i) {
        return stays[i];
      });
    }
    if (job.to.positions) {
      job.to.positions = rest(job.to.positions);
    }
    job.items = rest(job.items);
  }

  function countOf(job) {
    return job.clip ? job.clip.buttons.length : job.items.length;
  }

  function create(api, device, s) {
    var counts = {};

    s.lostText = function (job) {
      return place.changed(job.clip ? "paste" : job.mode, countOf(job));
    };

    function itemsOf(from) {
      return from.clip ? [] : (from.group || [from]).map(function (at) {
        return { page: at.page, position: at.position, was: D.copy(D.find(s.draft, at.page, at.position)) };
      });
    }

    function send(mode, from, toDevice, toProfile, to) {
      var items = itemsOf(from);
      var own = s.isShown({ device: toDevice, profile: toProfile });
      if (!s.saved || items.some(function (one) { return !one.was; }) || own && mode !== "copy") {
        return Promise.resolve(false);
      }
      var job = { items: items, mode: mode, clip: from.clip || null, several: !!from.clip || items.length > 1, to: Object.assign({ device: toDevice, profile: toProfile }, to) };
      if (job.several && !job.to.positions) {
        job.to.columns = device.columns;
      }
      if (s.saving || s.placing) {
        return queue(job);
      }
      s.said = s.error = s.left = "";
      return start(job);
    }

    function pastePlan(clip, page, position, replace) {
      var list = L.transferable(clip.buttons, device);
      if (!list.length) {
        return { spots: [], error: place.needsStep(api.names.atStart(device.id), clip.buttons.length) };
      }
      var from = { columns: clip.columns, position: list[0].position, paste: true, replace: replace && clip.buttons.length === 1 };
      var result = L.landing(device, page, s.draft, list, from, position, false);
      return { spots: result.spots, error: result.spots.length ? "" : words.noRoom("paste", list.length, result) };
    }

    function paste(clip, page, position, replace) {
      var plan = pastePlan(clip, page, position, replace);
      if (plan.error) {
        s.say(plan.error);
        return Promise.resolve(false);
      }
      return send("copy", { clip: clip }, device.id, s.profile, { page: page, positions: plan.spots, replace: replace && clip.buttons.length === 1 });
    }

    function start(job) {
      s.placing = job;
      job.done = ask(job, s.isShown(job.to));
      s.changed();
      return job.done;
    }

    function queue(job) {
      if (job.mode === "move") {
        s.queued.filter(function (one) { return one.mode === "move"; }).forEach(function (one) {
          dropFrom(one, job);
        });
        s.queued = s.queued.filter(countOf);
      }
      s.queued = s.queued.concat(job);
      job.done = (s.saving || s.placing.done).then(function wake() {
        if (s.queued.indexOf(job) < 0) {
          return false;
        }
        var first = s.saving || (s.placing || copyBefore(job) || {}).done;
        if (first) {
          return first.then(wake);
        }
        s.queued = s.queued.filter(function (one) {
          return one !== job;
        });
        return job.items.every(isStill) ? start(job) : lose(s.lostText(job));
      });
      s.changed();
      return job.done;
    }

    function copyBefore(job) {
      return job.mode === "move" && s.queued.filter(function (one) {
        return one.mode === "copy" && overlaps(one, job);
      })[0];
    }

    function isStill(item) {
      var now = D.find(s.draft, item.page, item.position);
      return !!now && D.sameButton(item.was, now);
    }

    function lose(text) {
      s.savedAs = null;
      s.error = s.error.indexOf(text) < 0 ? [s.error, text].filter(Boolean).join(" ") : s.error;
      s.changed();
      return false;
    }

    function otherSide(to) {
      return s.others.filter(function (side) {
        return side.device === to.device && side.profile === to.profile;
      })[0] || {};
    }

    function targetIn(own, other, sent) {
      if (own) {
        return { version: s.saved.version, buttons: sent, states: s.saved.states || [] };
      }
      return other.buttons ? { version: other.version, buttons: other.buttons, states: other.states } : null;
    }

    function asCall(job, sent, target) {
      var clip = job.clip;
      var from = clip ? clip.buttons : job.items;
      var call = {
        mode: job.mode, device: clip ? clip.device : device.id, profile: clip ? clip.profile : s.profile, page: from[0].page, position: from[0].position,
        source: clip ? clip.buttons : sent, to: job.to, target: target
      };
      return !job.several ? call : Object.assign(call, {
        replace: !!job.to.replace, group: from.map(function (one) {
          return { page: one.page, position: one.position };
        })
      });
    }

    function ask(job, own) {
      var sent = D.copy(s.draft);
      var other = own ? null : otherSide(job.to);
      var there = other && other.buttons;
      return api.call("placeButton", asCall(job, sent, targetIn(own, other, sent))).then(function (res) {
        if (s.placing !== job) {
          return false;
        }
        var still = job.items.every(isStill);
        if (still && (!D.same(s.draft, sent) || other && otherSide(job.to).buttons !== there)) {
          return ask(job, own);
        }
        s.placing = null;
        if (!still) {
          return lose(s.lostText(job));
        }
        if (res && res.why) {
          s.say(place.refused(job.clip ? "paste" : job.mode, countOf(job), res, s.nameOf(job.to), device.pages.length > 1));
          return false;
        }
        if (!res || !res.ok || !Array.isArray(res.source) || !Array.isArray(res.target)) {
          return lose(res && res.error || api.plainError(s.notRead(job.to), words.noReason));
        }
        put(res, job, other);
        return true;
      }, function (err) {
        if (s.placing !== job) {
          return false;
        }
        s.placing = null;
        return lose(api.plainError(s.notRead(job.to), err));
      });
    }

    function counted(says, more) {
      var one = says(1);
      var before = counts[one];
      var lines = s.left.split("\n");
      var isShown = !!before && lines.indexOf(before.line) >= 0;
      var count = isShown ? before.count + more : more;
      var line = says(count);
      if (isShown) {
        s.left = lines.map(function (text) {
          return text === before.line ? line : text;
        }).join("\n");
      }
      counts[one] = { line: line, count: count };
      return line;
    }

    function note(line) {
      if (line && s.left.split("\n").indexOf(line) < 0) {
        s.left = [s.left, line].filter(Boolean).join("\n");
      }
    }

    function noteLeftOut(res, job, arrivals) {
      var to = job.to;
      var from = job.clip ? job.clip.device : device.id;
      var name = api.names.atStart(to.device);
      var labels = arrivals.filter(function (one) { return one.labelDropped; }).length;
      note(labels && words.labelLeft(name, api.names.possessive(from), labels));
      arrivals.forEach(function (one) {
        note(one.titleCut && counted(function (count) {
          return words.textCut(D.find(res.target, one.page, one.position).title, count);
        }, 1));
        note(one.lightDropped && words.lightLeft(to.device !== from ? name : "", one.lightDropped));
      });
      var values = job.clip && !device.can.value ? L.transferable(job.clip.buttons, device).filter(function (button) { return button.plugin; }) : [];
      note(values.length && (countOf(job) > 1 ? place.values(name, values.length) : place.withoutValue(name, L.hasName(values[0]))));
      note(res.skipped && place.stayed(name, res.skipped, job.clip ? "paste" : job.mode));
      var again = job.mode === "move" ? job.items.filter(function (one) {
        return D.holdingOff(one.was).length && !D.find(res.source, one.page, one.position);
      }).length : 0;
      note(again && counted(words.holdsAgain, again));
    }

    function keepThere(res, to, other, arrivals) {
      if (!other.buttons) {
        Object.assign(other, {
          device: to.device, profile: to.profile, file: res.file, name: s.nameOf(to), version: res.version, states: res.states || [], base: arrivals.reduce(D.without, res.target)
        });
        s.others.push(other);
      }
      other.buttons = res.target;
    }

    function put(res, job, other) {
      var to = job.to;
      var arrivals = res.arrivals || [res];
      var was = { draft: s.draft, there: other && other.buttons, error: s.error, left: s.left };
      var step = null;
      s.draft = other ? res.source : res.target;
      if (other) {
        keepThere(res, to, other, arrivals);
        s.faults = s.faults.filter(function (fault) {
          return D.find(res.source, fault.page, fault.position);
        });
        step = s.edits.sent(was.draft, job.items, other, was.there || other.base, arrivals);
        s.edit();
      } else {
        s.faults = arrivals.reduce(D.without, s.faults);
        s.edits.entry(was.draft, arrivals);
      }
      var turn = !!other && to.device === device.id && !s.queued.length && !s.grabbed && !!api.onPlaced && !!api.onPlaced(to.profile);
      if (step) {
        step.turned = turn;
      }
      s.left = was.left;
      noteLeftOut(res, job, arrivals);
      if (was.error || s.left) {
        s.error = was.error;
        s.changed();
      }
      if (!other || turn) {
        s.land({ page: res.page, position: res.position, positions: arrivals.map(function (one) { return one.position; }) }, turn);
      }
      if (other && job.several) {
        s.say(words.sent(job.mode, arrivals.length, s.whereIs(to), s.pagesOf(to.device) > 1 ? res.page : 0));
      }
    }

    function grab(at, positions) {
      s.grabbed = positions.map(function (position) {
        return { page: at.page, position: position, was: D.copy(D.find(s.draft, at.page, position)) };
      });
      s.grabbed.position = at.position;
      s.grabbed.page = at.page;
      s.grabbed.shows = s.shows;
    }

    function letGo() {
      var at = s.grabbed;
      s.grabbed = null;
      return at;
    }

    function drop(mode) {
      var at = letGo();
      if (at.shows === s.shows && at.every(isStill)) {
        return { page: at.page, position: at.position, group: at };
      }
      lose(place.changed(mode, at.length));
      return null;
    }

    return {
      place: send, paste: paste, grab: grab, letGo: letGo, drop: drop,
      pastes: function (clip, page, position, replace) {
        return !pastePlan(clip, page, position, replace).error;
      }
    };
  }

  window.CommanderButtonSending = { create: create };
})();
