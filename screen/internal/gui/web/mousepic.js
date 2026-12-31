/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The picture of a mouse, and the stage it stands on, for the page of a
// mouse.
//
// Every model shares one outline: a rounded shape, the same on the left and
// on the right, a little wider at the rear, the front at the top. Its seams
// are strokes: one along the middle from the front to where the two main
// buttons end, and an arc where they end. A part (a button, a lamp) is
// outlined; only a lit lamp is filled in, and the selected part gets a ring
// in the accent color. It is a line drawing of no product in particular.
// Everything is made with createElementNS and the classes in app.css, with
// no markup and no style attribute, so the page's content security policy
// holds; a lit lamp's color is set through the element's style object.
//
// A model is one table in MODELS. It lists the model's buttons and lamps in
// the order the page names them (the page passes the names, this file has
// none), and where each sits on the shared outline, in the outline's own
// units: about 200 wide and 330 long, the front edge at y = 4, the middle
// line at x = 100. A button is one of:
//   area: "left" | "right", at: [x, y]   one of the two main buttons: the
//                                        top in front of the arc on that
//                                        side; at is where its line starts
//   wheel: [y0, y1], w                   a wheel on the middle line
//   top: [y0, y1], w                     a small button across the middle
//                                        line
//   side: "left" | "right", y: [y0, y1]  a button along that edge
// and a lamp is one of:
//   dot: [x, y], r                       a lamp of its own, a round dot
//   on: n                                the lamp lights button n
//   rim: y                               a strip along the rear edge, from
//                                        y to the rear and back
// label: "left" | "right" puts the summary of a part on the middle line on
// that side of the drawing; a part on one side has its summary there. split
// is where the arc meets the middle line. Another mouse is one more table
// here, and a page that names its parts.

(function () {
  var NS = "http://www.w3.org/2000/svg";

  var SHAPE = {
    split: 140,
    buttons: [
      { area: "left", at: [60, 40] }, // the page's first button: Left click
      { area: "right", at: [140, 40] }, // Right click
      { wheel: [36, 86], w: 18, label: "right" }, // Wheel click
      { side: "left", y: [188, 222] }, // Back
      { side: "left", y: [146, 180] }, // Forward
      { top: [99, 110], w: 20, label: "right" } // DPI button
    ]
  };

  var MODELS = {
    g703: {
      split: SHAPE.split,
      buttons: SHAPE.buttons,
      lamps: [
        { dot: [100, 254], r: 12, label: "left" }, // the page's first lamp: Logo
        { on: 2, label: "right" } // Scroll wheel: it lights the wheel
      ]
    }
  };

  // The shared outline: a super-ellipse (exponent n; 2 is an ellipse,
  // higher is squarer) that widens toward the rear by k, w wide and h long.
  var OUTLINE = { w: 194, h: 326, n: 2.7, k: 0.03 };
  var MID = 100;
  var FRONT = 4;
  var POINTS = 180;
  // The box drawn: the outline with room for a ring around a part on it.
  var VIEW = { x: -6, y: -4, w: 212, h: 340 };

  var SIDE_W = 9; // the width of a side button
  var SIDE_IN = 12; // its middle line, in from the edge
  var RIM_W = 8;
  var RIM_IN = 13;
  var EDGE = 2.2; // the stroke of a part's outline
  var GAP = 3; // between a part and its ring
  var RING = 2.6; // the ring
  var DIP = 26; // how far the arc dips toward the rear, and rises at the edge

  // The colors a color cycle runs through, for a lamp and its summary.
  var CYCLE = ["#ff3d3d", "#ffd23d", "#3ddc84", "#00aaff", "#7a3dff", "#ff3d9a"];

  var uid = 0;

  function node(name, attrs, parent) {
    var n = document.createElementNS(NS, name);
    Object.keys(attrs || {}).forEach(function (k) {
      n.setAttribute(k, attrs[k]);
    });
    if (parent) {
      parent.appendChild(n);
    }
    return n;
  }

  // ICONS are the small signs in front of a line of a lamp's summary: a
  // gauge for the speed and a bulb for the brightness, drawn as strokes
  // like the mouse.
  var ICONS = {
    speed: ["M2.5 12a5.5 5.5 0 0 1 11 0", "M8 12l2.9-4.4"],
    brightness: ["M5.6 9.7a4.2 4.2 0 1 1 4.8 0v1.7H5.6z", "M6.6 13.8h2.8"]
  };

  function icon(kind) {
    var svg = node("svg", { "class": "mpicon", viewBox: "0 0 16 16", "aria-hidden": "true" });
    (ICONS[kind] || []).forEach(function (d) {
      node("path", { d: d }, svg);
    });
    return svg;
  }

  function f1(v) {
    return (Math.round(v * 10) / 10).toString();
  }

  var outlineCache = null;

  // outline is the shared outline as points, clockwise on the screen,
  // starting at the middle of the right edge; point 135 is the front.
  function outline() {
    if (outlineCache) {
      return outlineCache;
    }
    var o = OUTLINE;
    var raw = [];
    for (var i = 0; i < POINTS; i++) {
      var t = 2 * Math.PI * i / POINTS;
      var u = Math.cos(t);
      var v = Math.sin(t);
      var y = Math.sign(v) * Math.pow(Math.abs(v), 2 / o.n);
      var x = Math.sign(u) * Math.pow(Math.abs(u), 2 / o.n) * (1 + o.k * y);
      raw.push([x, y]);
    }
    var xmax = 0;
    raw.forEach(function (p) {
      xmax = Math.max(xmax, Math.abs(p[0]));
    });
    outlineCache = raw.map(function (p) {
      return [MID + p[0] / xmax * o.w / 2, FRONT + (p[1] + 1) / 2 * o.h];
    });
    return outlineCache;
  }

  function polyD(pts, close) {
    return "M" + pts.map(function (p) {
      return f1(p[0]) + " " + f1(p[1]);
    }).join("L") + (close ? "Z" : "");
  }

  // edgeX is the outline's x at height y on one side.
  function edgeX(y, side) {
    var pts = outline();
    var best = null;
    for (var i = 0; i < pts.length; i++) {
      var p = pts[i];
      var q = pts[(i + 1) % pts.length];
      if ((p[1] - y) * (q[1] - y) <= 0 && p[1] !== q[1]) {
        var x = p[0] + (y - p[1]) / (q[1] - p[1]) * (q[0] - p[0]);
        if (best === null || (side === "left" ? x < best : x > best)) {
          best = x;
        }
      }
    }
    return best === null ? MID : best;
  }

  // The arc where the main buttons end: a curve from just outside the
  // left edge to just outside the right one, lowest on the middle line.
  function arcOf(model) {
    var s = model.split;
    var x2 = edgeX(s, "right") + 2;
    return { x0: 2 * MID - x2, x2: x2, y0: s - DIP, yc: s + DIP };
  }

  // arcY is the arc's y at x. Its x runs evenly along the curve.
  function arcY(arc, x) {
    var t = ((x - MID) / (arc.x2 - MID) + 1) / 2;
    return (1 - t) * (1 - t) * arc.y0 + 2 * t * (1 - t) * arc.yc + t * t * arc.y0;
  }

  // areaPoints is the outline of a main button: from the front along the
  // edge on its side to the arc, along the arc to the middle line, and up
  // the middle line.
  function areaPoints(model, side) {
    var pts = outline();
    var arc = arcOf(model);
    var step = side === "left" ? -1 : 1;
    var i = POINTS * 3 / 4;
    var out = [[MID, FRONT]];
    var prev = pts[i];
    for (var n = 1; n < POINTS; n++) {
      var p = pts[((i + step * n) % POINTS + POINTS) % POINTS];
      var fp = p[1] - arcY(arc, p[0]);
      if (fp > 0) {
        var fq = prev[1] - arcY(arc, prev[0]);
        var r = fq / (fq - fp);
        var cx = prev[0] + (p[0] - prev[0]) * r;
        out.push([cx, prev[1] + (p[1] - prev[1]) * r]);
        for (var k = 1; k <= 16; k++) {
          var x = cx + (MID - cx) * k / 16;
          out.push([x, arcY(arc, x)]);
        }
        break;
      }
      out.push(p);
      prev = p;
    }
    return out;
  }

  function rimShape(from) {
    var middle = FRONT + OUTLINE.h * 0.62;
    function along(p) {
      return Math.atan2(p[0] - MID, p[1] - from);
    }
    var line = outline().filter(function (p) {
      return p[1] >= from;
    }).sort(function (a, b) {
      return along(a) - along(b);
    }).map(function (p) {
      var far = Math.hypot(p[0] - MID, p[1] - middle);
      var part = (far - RIM_IN) / far;
      return [MID + (p[0] - MID) * part, middle + (p[1] - middle) * part];
    });
    var y = from + 22;
    return { d: polyD(line), w: RIM_W, dir: 1, start: [edgeX(y, "right") + 3, y], y: y, hit: "stroke" };
  }

  // shapes turns a model's table into what is drawn: per part its line
  // (a stroke with round ends, as wide as w), or its area, and where the
  // line to its summary starts and to which side it runs. Keys: "b" and
  // the button's number, "l" and the lamp's.
  function shapes(model) {
    var out = {};
    var reach = GAP + RING + 1.5;
    model.buttons.forEach(function (b, i) {
      var key = "b" + i;
      if (b.area) {
        var dir = b.area === "left" ? -1 : 1;
        out[key] = { area: areaPoints(model, b.area), dir: dir, start: [b.at[0], b.at[1]], y: b.at[1] };
      } else if (b.wheel) {
        var dw = b.label === "left" ? -1 : 1;
        var ym = (b.wheel[0] + b.wheel[1]) / 2;
        out[key] = {
          d: polyD([[MID, b.wheel[0] + b.w / 2], [MID, b.wheel[1] - b.w / 2]]), w: b.w, well: true,
          dir: dw, start: [MID + dw * (b.w / 2 + reach), ym], y: ym, box: [MID - b.w / 2, b.wheel[0], MID + b.w / 2, b.wheel[1]]
        };
      } else if (b.top) {
        var dt = b.label === "left" ? -1 : 1;
        var th = b.top[1] - b.top[0];
        var yt = (b.top[0] + b.top[1]) / 2;
        out[key] = {
          d: polyD([[MID - b.w / 2 + th / 2, yt], [MID + b.w / 2 - th / 2, yt]]), w: th, well: true,
          dir: dt, start: [MID + dt * (b.w / 2 + reach), yt], y: yt, box: [MID - b.w / 2, b.top[0], MID + b.w / 2, b.top[1]]
        };
      } else if (b.side) {
        var ds = b.side === "left" ? -1 : 1;
        var line = [];
        var y0 = b.y[0] + SIDE_W / 2;
        var y1 = b.y[1] - SIDE_W / 2;
        for (var j = 0; j <= 8; j++) {
          var y = y0 + (y1 - y0) * j / 8;
          line.push([edgeX(y, b.side) - ds * SIDE_IN, y]);
        }
        var ys = (b.y[0] + b.y[1]) / 2;
        var xs = edgeX(ys, b.side) - ds * SIDE_IN;
        out[key] = {
          d: polyD(line), w: SIDE_W, dir: ds, start: [xs + ds * (SIDE_W / 2 + reach), ys], y: ys,
          box: [xs - SIDE_W / 2, b.y[0], xs + SIDE_W / 2, b.y[1]]
        };
      }
    });
    model.lamps.forEach(function (l, i) {
      var key = "l" + i;
      if (l.dot) {
        var dd = l.label === "right" ? 1 : -1;
        out[key] = {
          d: "M" + l.dot[0] + " " + l.dot[1] + "h0.01", w: 2 * l.r, dir: dd, start: [l.dot[0] + dd * (l.r + reach), l.dot[1]], y: l.dot[1],
          box: [l.dot[0] - l.r, l.dot[1] - l.r, l.dot[0] + l.r, l.dot[1] + l.r]
        };
      } else if (l.rim) {
        out[key] = rimShape(l.rim);
      } else if (typeof l.on === "number" && out["b" + l.on]) {
        var b = out["b" + l.on];
        var dl = l.label === "left" ? -1 : l.label === "right" ? 1 : b.dir;
        var half = b.box ? (b.box[2] - b.box[0]) / 2 : 0;
        out[key] = { same: "b" + l.on, dir: dl, start: [MID + dl * (half + reach), b.y], y: b.y };
      }
    });
    return out;
  }

  // draw puts the model into the group g. opts.lit: per lamp key
  // {color, cycle, level (1 to 100)} for a lamp that is lit; opts.selected:
  // the key of the selected part; opts.onPick(key) for a click on a part
  // that is in opts.pickable. Returns the shapes, for the lines.
  function draw(g, model, opts) {
    var id = "mp" + (++uid);
    var sh = shapes(model);
    var lit = opts.lit || {};
    var pickable = opts.pickable || [];
    var pts = outline();

    // What a part shows: a lamp on a button lights that button.
    var fillOf = {};
    Object.keys(sh).forEach(function (k) {
      if (lit[k]) {
        fillOf[sh[k].same || k] = lit[k];
      }
    });

    var defs = node("defs", {}, g);
    var bodyD = polyD(pts, true);
    var clip = node("clipPath", { id: id + "-clip" }, defs);
    node("path", { d: bodyD }, clip);

    node("path", { d: bodyD, "class": "mp-body" }, g);
    var arc = arcOf(model);
    var seams = node("g", { "clip-path": "url(#" + id + "-clip)" }, g);
    node("path", { d: "M" + f1(arc.x0) + " " + f1(arc.y0) + "Q" + MID + " " + f1(arc.yc) + " " + f1(arc.x2) + " " + f1(arc.y0), "class": "mp-seam" }, seams);
    node("path", { d: "M" + MID + " 0V" + model.split, "class": "mp-seam" }, seams);

    Object.keys(sh).forEach(function (k) {
      var p = sh[k];
      if (!p.d) {
        return;
      }
      if (p.well) {
        // The slot the part sits in: the seam stops short of it.
        node("path", { d: p.d, "class": "mp-well", "stroke-width": f1(p.w + 5) }, g);
      }
      var part = node("g", { "class": "mp-part" }, g);
      var outer = node("path", { d: p.d, "class": "mp-edge", "stroke-width": f1(p.w) }, part);
      var inner = node("path", { d: p.d, "class": "mp-in", "stroke-width": f1(p.w - 2 * EDGE) }, part);
      var l = fillOf[k];
      if (l) {
        var paint = l.color;
        if (l.cycle) {
          paint = "url(#" + gradient(defs, id + "-" + k, p.box) + ")";
        }
        part.classList.add("mp-lit");
        outer.style.stroke = paint;
        inner.style.stroke = paint;
        part.style.opacity = String(levelOpacity(l.level));
      }
    });

    // The selection, over the parts.
    var sel = opts.selected && sh[opts.selected] ? sh[opts.selected] : null;
    if (sel && sel.same) {
      sel = sh[sel.same];
    }
    if (sel && sel.d) {
      var mask = node("mask", { id: id + "-sel", maskUnits: "userSpaceOnUse", x: VIEW.x - 20, y: VIEW.y - 20, width: VIEW.w + 40, height: VIEW.h + 40 }, defs);
      node("rect", { x: VIEW.x - 20, y: VIEW.y - 20, width: VIEW.w + 40, height: VIEW.h + 40, fill: "white" }, mask);
      node("path", { d: sel.d, fill: "none", stroke: "black", "stroke-linecap": "round", "stroke-width": f1(sel.w + 2 * GAP) }, mask);
      node("path", { d: sel.d, "class": "mp-ring", "stroke-width": f1(sel.w + 2 * (GAP + RING)), mask: "url(#" + id + "-sel)" }, g);
    } else if (sel && sel.area) {
      // A main button: the ring inside its area, clear of its edges.
      var areaD = polyD(sel.area, true);
      var aclip = node("clipPath", { id: id + "-area" }, defs);
      node("path", { d: areaD }, aclip);
      var amask = node("mask", { id: id + "-asel", maskUnits: "userSpaceOnUse", x: VIEW.x - 20, y: VIEW.y - 20, width: VIEW.w + 40, height: VIEW.h + 40 }, defs);
      node("rect", { x: VIEW.x - 20, y: VIEW.y - 20, width: VIEW.w + 40, height: VIEW.h + 40, fill: "white" }, amask);
      node("path", { d: areaD, fill: "none", stroke: "black", "stroke-linejoin": "round", "stroke-width": f1(2 * (EDGE + GAP)) }, amask);
      node("path", { d: areaD, "class": "mp-ring", "stroke-width": f1(2 * (EDGE + GAP + RING)), mask: "url(#" + id + "-asel)", "clip-path": "url(#" + id + "-area)" }, g);
    }

    // What takes a click: the main buttons' areas first, the parts on top.
    var hits = node("g", {}, g);
    ["area", "d"].forEach(function (kind) {
      pickable.forEach(function (k) {
        var q = sh[k] ? sh[sh[k].same || k] : null;
        if (!q || !q[kind]) {
          return;
        }
        var h = kind === "area" ? node("path", { d: polyD(q.area, true), "class": "mp-hit" }, hits) :
          node("path", { d: q.d, "class": "mp-hit", "stroke-width": f1(q.w + 2 * (GAP + RING)) }, hits);
        if (q.hit) {
          h.setAttribute("pointer-events", q.hit);
        }
        h.addEventListener("click", function () {
          if (opts.onPick) {
            opts.onPick(k);
          }
        });
      });
    });
    return sh;
  }

  // levelOpacity: a lit lamp at its brightness, never so faint that it no
  // longer shows as lit.
  function levelOpacity(level) {
    var b = Math.min(100, Math.max(1, Number(level) || 100));
    return Math.round((0.3 + 0.7 * b / 100) * 100) / 100;
  }

  // gradient adds the colors of a color cycle over the box of a part,
  // along its longer side, and returns its id.
  function gradient(defs, gid, box) {
    var b = box || [0, 0, 200, 330];
    var wide = b[2] - b[0] >= b[3] - b[1];
    var gr = node("linearGradient", {
      id: gid, gradientUnits: "userSpaceOnUse",
      x1: f1(b[0]), y1: f1(b[1]), x2: f1(wide ? b[2] : b[0]), y2: f1(wide ? b[1] : b[3])
    }, defs);
    CYCLE.forEach(function (c, i) {
      node("stop", { offset: f1(i / (CYCLE.length - 1) * 100) + "%", "stop-color": c }, gr);
    });
    return gid;
  }

  // cycleLook is the colors of a color cycle as a CSS background.
  function cycleLook() {
    return "linear-gradient(90deg, " + CYCLE.join(", ") + ")";
  }

  // place sets the top of each summary on one side (list: from the top,
  // each with h, its height, and ay, the height of its part): as near to
  // its part as it can be, the summaries sp apart and between lo and hi.
  // Summaries that would touch move as a block, centered on their parts, so
  // their lines fan out and never cross.
  function place(list, lo, hi, sp) {
    var blocks = [];
    list.forEach(function (o) {
      blocks.push({ items: [o], top: o.ay - o.h / 2, size: o.h });
      while (blocks.length > 1) {
        var a = blocks[blocks.length - 2];
        var b = blocks[blocks.length - 1];
        if (a.top + a.size + sp <= b.top) {
          break;
        }
        var items = a.items.concat(b.items);
        var off = 0;
        var sum = 0;
        items.forEach(function (it) {
          sum += it.ay - it.h / 2 - off;
          off += it.h + sp;
        });
        blocks.splice(-2, 2, { items: items, top: sum / items.length, size: off - sp });
      }
    });
    var prev = lo;
    blocks.forEach(function (b) {
      b.top = Math.max(b.top, prev);
      prev = b.top + b.size + sp;
    });
    var next = hi;
    for (var i = blocks.length - 1; i >= 0; i--) {
      blocks[i].top = Math.min(blocks[i].top, next - blocks[i].size);
      next = blocks[i].top - sp;
    }
    blocks.forEach(function (b) {
      var t = b.top;
      b.items.forEach(function (it) {
        it.top = t;
        t += it.h + sp;
      });
    });
  }

  function traceD(pts) {
    var way = pts.filter(function (p, i) {
      return !i || Math.hypot(p[0] - pts[i - 1][0], p[1] - pts[i - 1][1]) > 0.5;
    });
    return way.map(function (p, i) {
      var a = way[i - 1];
      var b = way[i + 1];
      if (!a || !b) {
        return (a ? "L" : "M") + f1(p[0]) + " " + f1(p[1]);
      }
      return [a, b].map(function (q) {
        var len = Math.hypot(q[0] - p[0], q[1] - p[1]);
        var c = Math.min(6, len / 2) / len;
        return "L" + f1(p[0] + (q[0] - p[0]) * c) + " " + f1(p[1] + (q[1] - p[1]) * c);
      }).join("");
    }).join("");
  }

  // stage makes the stage of a mouse's page: the drawing in the middle,
  // each part's summary on its side at the part's height, and a line from
  // the part to its summary. opts: items [{key, node}] (a summary per part;
  // the stage puts them in the order of reading: the left side from the
  // top, then the right side), lit, selected, pickable and onPick as for
  // draw. The stage lays itself out whenever its size changes; dispose
  // ends that.
  function stage(model, opts) {
    var box = document.createElement("div");
    box.className = "mpstage";
    var svg = node("svg", { "class": "mpic", "aria-hidden": "true", focusable: "false" });
    box.appendChild(svg);
    var pic = node("g", {}, svg);
    var view = opts.view || VIEW;
    var edges = opts.edges || [MID - OUTLINE.w / 2, MID + OUTLINE.w / 2];
    var sh = (opts.draw || draw)(pic, model, opts);
    var lines = node("g", { "pointer-events": "none" }, svg);

    var items = (opts.items || []).filter(function (it) {
      return !!sh[it.key];
    }).map(function (it) {
      var holder = document.createElement("div");
      holder.className = "mplabel";
      holder.appendChild(it.node);
      return { key: it.key, node: holder, part: sh[it.key] };
    });
    items.sort(function (a, b) {
      return a.part.dir - b.part.dir || a.part.y - b.part.y;
    });
    items.forEach(function (it) {
      box.appendChild(it.node);
    });

    var shown = "";
    function layout() {
      var W = box.clientWidth;
      var H = box.clientHeight;
      if (!W || !H) {
        return;
      }
      var pad = 6;
      var run = 14;
      var gap = 18;
      var edge = opts.edge || 14;
      var s = (H - 2 * pad) / view.h;
      if (opts.label) {
        s = Math.min(s, Math.max(0.7, (W - 2 * (run + gap + edge + opts.label)) / (edges[1] - edges[0])));
      }
      var tx = W / 2 - (edges[0] + edges[1]) / 2 * s;
      var ty = (H - view.h * s) / 2 - view.y * s;
      pic.setAttribute("transform", "translate(" + f1(tx) + " " + f1(ty) + ") scale(" + (Math.round(s * 10000) / 10000) + ")");
      var busL = tx + edges[0] * s - run;
      var busR = tx + edges[1] * s + run;
      var width = Math.max(96, Math.min(300, busL - gap - edge));
      items.forEach(function (it) {
        var w = width + "px";
        if (it.node.style.width !== w) {
          it.node.style.width = w;
        }
      });
      var paths = [];
      [-1, 1].forEach(function (dir) {
        var list = items.filter(function (it) {
          return it.part.dir === dir;
        }).map(function (it) {
          return {
            it: it, h: it.node.offsetHeight,
            ax: it.part.start && tx + it.part.start[0] * s,
            ay: ty + (it.part.start ? it.part.start[1] : it.part.y) * s
          };
        });
        place(list, pad, H - pad, 8);
        list.forEach(function (o) {
          var left = dir < 0 ? busL - gap - width : busR + gap;
          var t = Math.round(o.top) + "px";
          var l = Math.round(left) + "px";
          if (o.it.node.style.top !== t) {
            o.it.node.style.top = t;
          }
          if (o.it.node.style.left !== l) {
            o.it.node.style.left = l;
          }
          var ly = o.top + o.h / 2;
          var bus = dir < 0 ? busL : busR;
          var lx = dir < 0 ? busL - gap : busR + gap;
          if (o.it.part.lines) {
            o.it.part.lines.forEach(function (n) {
              var pts = n.pts.map(function (p) {
                return [tx + p[0] * s, ty + p[1] * s];
              });
              var dots = n.both ? [pts[0], pts[pts.length - 1]] : [pts[0]];
              if (n.open) {
                pts.push([bus, pts[pts.length - 1][1]], [bus, ly], [lx, ly]);
              }
              paths.push({ key: o.it.key, dots: dots, d: traceD(pts) });
            });
            return;
          }
          paths.push({
            key: o.it.key, dots: [[o.ax, o.ay]],
            d: "M" + f1(o.ax) + " " + f1(o.ay) + "H" + f1(bus) + "L" + f1(lx) + " " + f1(ly)
          });
        });
      });
      var sig = paths.map(function (p) {
        return p.d;
      }).join("|");
      if (sig === shown) {
        return;
      }
      shown = sig;
      lines.replaceChildren();
      paths.forEach(function (p) {
        var on = p.key === opts.selected;
        node("path", { d: p.d, "class": "mp-line" + (on ? " on" : "") }, lines);
        p.dots.forEach(function (c) {
          node("circle", { cx: f1(c[0]), cy: f1(c[1]), r: "2.5", "class": "mp-dot" + (on ? " on" : "") }, lines);
        });
      });
    }

    var ro = typeof ResizeObserver === "function" ? new ResizeObserver(function () {
      layout();
    }) : null;
    if (ro) {
      ro.observe(box);
    }
    if (document.fonts && document.fonts.ready) {
      document.fonts.ready.then(function () {
        if (ro) {
          layout();
        }
      });
    }

    return {
      node: box,
      layout: layout,
      dispose: function () {
        if (ro) {
          ro.disconnect();
          ro = null;
        }
      }
    };
  }

  window.CommanderMousePic = {
    node: node,
    MODELS: MODELS,
    SHAPE: SHAPE,
    CYCLE: CYCLE,
    cycleLook: cycleLook,
    levelOpacity: levelOpacity,
    shapes: shapes,
    icon: icon,
    draw: draw,
    stage: stage
  };
})();
