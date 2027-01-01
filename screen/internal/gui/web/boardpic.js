/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var node = window.CommanderMousePic.node;
  var FRONT = 4;
  var LONG = 326;
  var PORT_OUT = 5;
  var SLOT_H = 8.5;
  var SLOT_LONG = { x16: 89, x1: 25 };
  var SLOT_KEY = 13;
  var MEM_LONG = 133;
  var MEM_W = 6.5;
  var MEM_STEP = 10;
  var LED_W = 14;
  var LED_H = 8;
  var GAP = 2.4;
  var RING = 2.2;
  var REACH = GAP + RING + 1.5;

  var uid = 0;

  function f1(v) {
    return (Math.round(v * 10) / 10).toString();
  }

  function frame(board) {
    var k = LONG / board.size[1];
    return {
      k: k,
      w: board.size[0] * k,
      h: board.size[1] * k,
      top: FRONT,
      view: { y: -2, h: LONG + 20 },
      edges: [-PORT_OUT * k, board.size[0] * k]
    };
  }

  function boxOf(fr, x, y, w, h, r) {
    return { x: x * fr.k, y: fr.top + y * fr.k, w: w * fr.k, h: h * fr.k, r: r };
  }

  function mapped(fr, pts) {
    return pts.map(function (p) {
      return [p[0] * fr.k, fr.top + p[1] * fr.k];
    });
  }

  function roundD(pts, r) {
    var n = pts.length;
    function toward(a, b) {
      var len = Math.hypot(b[0] - a[0], b[1] - a[1]);
      var c = Math.min(r, len / 2) / len;
      return f1(a[0] + (b[0] - a[0]) * c) + " " + f1(a[1] + (b[1] - a[1]) * c);
    }
    return pts.map(function (p, i) {
      return (i ? "L" : "M") + toward(p, pts[(i + n - 1) % n]) + "Q" + f1(p[0]) + " " + f1(p[1]) + " " + toward(p, pts[(i + 1) % n]);
    }).join("") + "Z";
  }

  function rectD(b) {
    return roundD([[b.x, b.y], [b.x + b.w, b.y], [b.x + b.w, b.y + b.h], [b.x, b.y + b.h]], b.r || 0.1);
  }

  function coverPts(b) {
    var c = b.w * 0.42;
    var x2 = b.x + b.w;
    var y2 = b.y + b.h;
    return [[b.x, b.y], [x2, b.y], [x2, y2 - c], [x2 - c, y2], [b.x, y2]];
  }

  function lowPts(a) {
    var c = a.w * 0.34;
    var x2 = a.x + a.w;
    var y2 = a.y + a.h;
    return [[a.x, a.y], [x2 - c, a.y], [x2, a.y + c * 1.5], [x2, y2 - c * 1.5], [x2 - c, y2], [a.x, y2]];
  }

  function lowD(board, fr) {
    return roundD(mapped(fr, lowPts(board.low)), 3);
  }

  function lampShapes(board, fr) {
    var out = {};
    var c = board.cover;
    var cb = boxOf(fr, c.x, c.y, c.w, c.h);
    var lamp = { x: cb.x + cb.w * 0.36, y: cb.y + cb.h * 0.1, w: cb.w * 0.28, h: cb.h * 0.72, r: 3 };
    out.cover = { d: roundD(coverPts(cb), 4), box: cb, lamp: rectD(lamp), lampBox: lamp };
    var a = board.bar;
    var bar = boxOf(fr, a.x, a.y, a.w, a.h, 2.5);
    out.bar = { d: lowD(board, fr), box: bar, lamp: rectD(bar), lampBox: bar };
    Object.keys(board.led).forEach(function (id) {
      var l = board.led[id];
      var b = boxOf(fr, l[0] - LED_W / 2, l[1] - LED_H / 2, LED_W, LED_H, 2);
      out[id] = { d: rectD(b), box: b, small: true };
    });
    return out;
  }

  function quiet(board, fr, g) {
    function line(d, cls) {
      node("path", { d: d, "class": "mb-quiet" + (cls ? " " + cls : "") }, g);
    }
    function rect(x, y, w, h, r) {
      line(rectD(boxOf(fr, x, y, w, h, r)));
    }
    function at(x, y) {
      return f1(x * fr.k) + " " + f1(fr.top + y * fr.k);
    }

    line(lowD(board, fr));

    board.cpuPower.forEach(function (p) {
      rect(p.x, p.y, 17, 9, 2);
      line("M" + at(p.x, p.y + 4.5) + "H" + f1((p.x + 17) * fr.k));
    });

    var c = board.cpu;
    var half = c.w / 2;
    rect(c.x - half, c.y - half, c.w, c.w, 4);
    var inner = half - 9;
    rect(c.x - inner, c.y - inner, 2 * inner, 2 * inner, 2);
    line("M" + at(c.x - inner + 3, c.y + inner - 8) + "V" + f1(fr.top + (c.y + inner - 3) * fr.k) + "H" + f1((c.x - inner + 8) * fr.k) + "Z", "mb-solid");
    line("M" + at(c.x + half - 4.5, c.y - half + 8) + "V" + f1(fr.top + (c.y + half - 8) * fr.k));

    var m = board.memory;
    for (var i = 0; i < m.n; i++) {
      var mx = m.x + i * MEM_STEP;
      rect(mx, m.y, MEM_W, MEM_LONG, 1.5);
      [8, MEM_LONG * 0.54, MEM_LONG - 8].forEach(function (dy) {
        line("M" + at(mx, m.y + dy) + "H" + f1((mx + MEM_W) * fr.k));
      });
    }

    var p = board.power;
    rect(p.x - 5.5, p.y, 11, 52, 2);
    line("M" + at(p.x, p.y) + "V" + f1(fr.top + (p.y + 52) * fr.k));
    rect(p.x + 5.5, p.y + 20, 3, 12, 0);

    board.slots.list.forEach(function (q) {
      var y = q[1] - SLOT_H / 2;
      rect(board.slots.x, y, SLOT_LONG[q[0]], SLOT_H, 2.5);
      line("M" + at(board.slots.x + SLOT_KEY, y) + "V" + f1(fr.top + (y + SLOT_H) * fr.k));
    });

    var s = board.chipset;
    rect(s.x - s.w / 2, s.y - s.w / 2, s.w, s.w, 4);
    [0.3, 0.5, 0.7].forEach(function (part) {
      line("M" + at(s.x - s.w / 2 + 7, s.y - s.w / 2 + s.w * part) + "H" + f1((s.x + s.w / 2 - 7) * fr.k));
    });

    board.storage.forEach(function (y) {
      rect(219, y - 9, 19, 18, 2);
      line("M" + at(219, y) + "H" + f1(238 * fr.k));
    });

    if (board.battery) {
      node("circle", { cx: f1(board.battery.x * fr.k), cy: f1(fr.top + board.battery.y * fr.k), r: f1(10 * fr.k), "class": "mb-quiet" }, g);
    }

    board.headers.list.forEach(function (q) {
      rect(q[0], board.headers.y - 3.5, q[1], 7, 1.5);
    });
  }

  function gradient(defs, id, b) {
    var colors = window.CommanderMousePic.CYCLE;
    var wide = b.w >= b.h;
    var gr = node("linearGradient", {
      id: id, gradientUnits: "userSpaceOnUse", spreadMethod: "repeat",
      x1: f1(b.x), y1: f1(b.y), x2: f1(wide ? b.x + b.w : b.x), y2: f1(wide ? b.y : b.y + b.h)
    }, defs);
    colors.concat(colors[0]).forEach(function (c, i) {
      node("stop", { offset: f1(i / colors.length * 100) + "%", "stop-color": c }, gr);
    });
    return { node: gr, dx: wide ? b.w : 0, dy: wide ? 0 : b.h };
  }

  function breath(t, m) {
    var hold = (m.hold || 0) / m.period;
    var ramp = (1 - hold) / 2;
    var up = t < ramp ? t / ramp : t < ramp + hold ? 1 : 1 - (t - ramp - hold) / ramp;
    return 0.12 + 0.88 * (0.5 - 0.5 * Math.cos(Math.PI * up));
  }

  function run(moving) {
    var calm = window.matchMedia("(prefers-reduced-motion: reduce), (forced-colors: active)");
    var frameId = 0;
    function show(now) {
      moving.forEach(function (m) {
        var t = calm.matches ? 0 : now % m.period / m.period;
        if (m.effect === "cycle") {
          m.grad.node.setAttribute("gradientTransform", "translate(" + f1(m.grad.dx * t) + " " + f1(m.grad.dy * t) + ")");
        } else {
          m.node.style.opacity = String(calm.matches ? m.full : Math.round(m.full * breath(t, m) * 1000) / 1000);
        }
      });
      frameId = calm.matches ? 0 : requestAnimationFrame(show);
    }
    function start() {
      cancelAnimationFrame(frameId);
      show(performance.now());
    }
    if (!moving.length) {
      return function () {};
    }
    calm.addEventListener("change", start);
    start();
    return function () {
      calm.removeEventListener("change", start);
      cancelAnimationFrame(frameId);
    };
  }

  function linesOf(z, sh, fr) {
    function start(place) {
      var b = sh[place[0]].box;
      var x = place[2] * fr.k;
      var y = fr.top + place[2] * fr.k;
      switch (place[1]) {
        case "left":
          return [b.x - REACH, y];
        case "right":
          return [b.x + b.w + REACH, y];
        case "top":
          return [x, b.y - REACH];
      }
      return [x, b.y + b.h + REACH];
    }
    return z.lines.map(function (n) {
      var pts = [start(n.from)].concat(mapped(fr, n.via || []));
      if (n.to) {
        pts.push(start(n.to));
      }
      return { pts: pts, open: !n.to, both: !!n.to };
    });
  }

  function draw(g, board, opts, fr, moving) {
    var id = "mb" + (++uid);
    var lit = opts.lit || {};
    var sh = lampShapes(board, fr);
    var defs = node("defs", {}, g);
    var out = Object.create(null);

    board.ports.forEach(function (p) {
      node("path", { d: rectD(boxOf(fr, -PORT_OUT, p[0], PORT_OUT + 4, p[1], 1.5)), "class": "mb-quiet" }, g);
    });
    node("path", { d: rectD({ x: 0, y: fr.top, w: fr.w, h: fr.h, r: 9 }), "class": "mp-body" }, g);
    quiet(board, fr, g);

    board.lights.forEach(function (z) {
      var l = lit[z.zone];
      z.parts.forEach(function (p) {
        var q = sh[p];
        node("path", { d: q.d, "class": "mb-well" }, g);
        if (l) {
          var paint = /^#[0-9a-f]{6}$/i.test(l.color) ? l.color : "transparent";
          var glow = node("g", { "class": "mb-glow " + l.effect }, g);
          if (l.effect === "cycle") {
            var gr = gradient(defs, id + "-" + p, q.lampBox || q.box);
            paint = "url(#" + id + "-" + p + ")";
            moving.push({ effect: "cycle", period: l.period, grad: gr });
          }
          if (q.lamp) {
            node("path", { d: q.d, "class": "mb-wash" }, glow).style.fill = paint;
          }
          node("path", { d: q.lamp || q.d }, glow).style.fill = paint;
          var full = window.CommanderMousePic.levelOpacity(l.level);
          glow.style.opacity = String(full);
          if (l.effect === "breathing") {
            moving.push({ effect: "breathing", period: l.period, hold: l.hold, node: glow, full: full });
          }
        }
        if (q.lamp) {
          node("path", { d: q.lamp, "class": "mb-edge" }, g);
        }
        node("path", { d: q.d, "class": "mb-edge" }, g);
        if (z.zone === opts.selected) {
          var area = { x: -40, y: -40, width: fr.w + 80, height: 430 };
          var mask = node("mask", Object.assign({ id: id + "-sel-" + p, maskUnits: "userSpaceOnUse" }, area), defs);
          node("rect", Object.assign({ fill: "var(--paint-text)" }, area), mask);
          node("path", { d: q.d, fill: "var(--button-back)", stroke: "var(--button-back)", "stroke-linejoin": "round", "stroke-width": f1(2 * GAP) }, mask);
          node("path", { d: q.d, "class": "mp-ring", "stroke-width": f1(2 * (GAP + RING)), mask: "url(#" + id + "-sel-" + p + ")" }, g);
        }
      });
      var lines = linesOf(z, sh, fr);
      var ends = lines.filter(function (n) {
        return n.open;
      }).map(function (n) {
        return n.pts[n.pts.length - 1][1];
      });
      out[z.zone] = {
        dir: z.side === "left" ? -1 : 1,
        y: (Math.min.apply(null, ends) + Math.max.apply(null, ends)) / 2,
        lines: lines
      };
    });

    if (opts.locked) {
      return out;
    }
    var hits = node("g", {}, g);
    board.lights.forEach(function (z) {
      function hit(name, attrs, part) {
        node(name, Object.assign({ "class": "mp-hit", "data-part": part }, attrs), hits).addEventListener("click", function () {
          opts.onPick(z.zone);
        });
      }
      if (z.parts.indexOf("bar") >= 0) {
        hit("path", { d: lowD(board, fr) }, "low");
      }
      z.parts.forEach(function (p) {
        var b = sh[p].box;
        if (sh[p].small) {
          hit("rect", { x: f1(b.x - 3 * fr.k), y: f1(b.y - 3.5 * fr.k), width: f1(b.w + 6 * fr.k), height: f1(b.h + 7 * fr.k) }, p);
        } else {
          hit("path", { d: sh[p].d, "stroke-width": f1(2 * (GAP + RING)) }, p);
        }
      });
    });

    return out;
  }

  function stage(board, opts) {
    var fr = frame(board);
    var stop = function () {};
    var st = window.CommanderMousePic.stage(board, Object.assign({}, opts, {
      view: fr.view,
      edges: fr.edges,
      edge: 4,
      label: 252,
      draw: function (g, model, o) {
        var moving = [];
        var sh = draw(g, model, o, fr, moving);
        stop = run(moving);
        return sh;
      }
    }));
    return {
      node: st.node,
      layout: st.layout,
      dispose: function () {
        stop();
        st.dispose();
      }
    };
  }

  function observe(box, board, opts) {
    var drawing = null;
    var list = box.firstChild;
    var size = document.createElement("div");
    box.appendChild(size);
    function show(wide) {
      if (wide === !!drawing) {
        return;
      }
      var focus = box.contains(document.activeElement) ? document.activeElement : null;
      if (wide) {
        drawing = (opts.stage || stage)(board, opts);
        list.replaceWith(drawing.node);
        if (box.isConnected) {
          drawing.layout();
        }
      } else {
        drawing.dispose();
        opts.items.forEach(function (item) {
          list.appendChild(item.node);
        });
        drawing.node.replaceWith(list);
        drawing = null;
      }
      if (focus) {
        focus.focus({ preventScroll: true });
      }
    }
    var watch = new ResizeObserver(function (entries) {
      show(entries[0].contentRect.width >= (opts.least || 520));
    });
    show(!!opts.wide);
    watch.observe(size);
    return {
      isWide: function () {
        return !!drawing;
      },
      layout: function () {
        if (drawing) {
          drawing.layout();
        }
      },
      stop: function () {
        watch.disconnect();
        if (drawing) {
          drawing.dispose();
        }
      }
    };
  }

  window.CommanderBoardPic = { observe: observe };
})();
