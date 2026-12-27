/* SPDX-License-Identifier: GPL-2.0-or-later */
// The keyboard on the front page: a simulation of the KB7's lighting. The
// places of the keys and the maths of the layers follow the program
// (screen/internal/light: leds.go, fx_wave.go, fx_ripple.go); only the top
// row and the wrist rest are drawn closer to the keys. Without this script
// the page shows a still drawing instead.
(function () {
  var box = document.getElementById('lights');
  var canvas = document.getElementById('lights-keys');
  var glow = document.getElementById('lights-glow');
  if (!box || !canvas || !canvas.getContext || !glow) {
    return;
  }
  var ctx = canvas.getContext('2d');
  var gtx = glow.getContext('2d');

  var WAVE = [[0, 170, 255], [122, 61, 255], [255, 61, 154]];
  var ORANGE = [255, 154, 61];
  var GREEN = [61, 220, 132];
  var UNLIT = [27, 36, 58];
  var LENGTH = 14; // keys per run through the colors
  var SPEED = 0.2; // runs per second
  var RING_SPEED = 12; // keys per second
  var RING_WIDTH = 1.5;
  var RING_LIFE = 1.2; // seconds
  var W = 19; // the drawing in key units
  var H = 8.4;
  var TOP = 1.2; // room above the function row

  var keys = [];
  var byCode = {};

  function key(x, y, w, label, code, h) {
    var k = { x: x, y: y, w: w, h: h || 1, label: label, code: code };
    keys.push(k);
    if (code) {
      byCode[code] = k;
    }
  }
  function row(y, list) {
    var left = -0.5;
    list.forEach(function (k) {
      var w = k[2] || 1;
      key(left + w / 2, y, w, k[0], k[1]);
      left += w;
    });
  }
  function letters(s) {
    return s.split('').map(function (c) { return [c, 'Key' + c]; });
  }

  [2.1, 3.1, 6, 7.3, 8.6, 9.9].forEach(function (x) { key(x, -1.2, 1, '', '', 0.6); });
  key(0, 0, 1, 'Esc', 'Escape');
  [2, 3, 4, 5, 6.5, 7.5, 8.5, 9.5, 11, 12, 13, 14].forEach(function (x, i) {
    key(x, 0, 1, 'F' + (i + 1), 'F' + (i + 1));
  });
  row(1.5, [['`', 'Backquote']].concat('1234567890'.split('').map(function (c) {
    return [c, 'Digit' + c];
  }), [['-', 'Minus'], ['=', 'Equal'], ['Back', 'Backspace', 2]]));
  row(2.5, [['Tab', 'Tab', 1.5]].concat(letters('QWERTYUIOP'),
    [['[', 'BracketLeft'], [']', 'BracketRight'], ['\\', 'Backslash', 1.5]]));
  row(3.5, [['Caps', 'CapsLock', 1.75]].concat(letters('ASDFGHJKL'),
    [[';', 'Semicolon'], ['\'', 'Quote'], ['Enter', 'Enter', 2.25]]));
  row(4.5, [['Shift', 'ShiftLeft', 2.25]].concat(letters('ZXCVBNM'),
    [[',', 'Comma'], ['.', 'Period'], ['/', 'Slash'], ['Shift', 'ShiftRight', 2.75]]));
  row(5.5, [['Ctrl', 'ControlLeft', 1.25], ['Win', 'MetaLeft', 1.25], ['Alt', 'AltLeft', 1.25],
    ['', 'Space', 6.25], ['Alt', 'AltRight', 1.25], ['Fn', '', 1.25], ['Menu', 'ContextMenu', 1.25],
    ['Ctrl', 'ControlRight', 1.25]]);
  key(17, 4.5, 1, '↑', 'ArrowUp');
  key(16, 5.5, 1, '←', 'ArrowLeft');
  key(17, 5.5, 1, '↓', 'ArrowDown');
  key(18, 5.5, 1, '→', 'ArrowRight');
  for (var n = 0; n < 10; n++) {
    key(1 + n * 1.4, 6.78, 1.4, '', '', 0.4);
  }

  var wasd = { KeyW: 1, KeyA: 1, KeyS: 1, KeyD: 1 };
  var on = { state: true, keys: true, ripple: true, wave: true };
  var mining = true;
  var presses = [];
  var calm = window.matchMedia('(prefers-reduced-motion: reduce)');
  var visible = false;
  var touched = false; // the visitor pressed a key: stop pressing keys for them
  var nextDemo = 0.6;
  var frame = 0;
  var last = 0;
  var clock = 0;
  var unit = 1;

  function mix(a, b, f) {
    return [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f, a[2] + (b[2] - a[2]) * f];
  }
  function css(c) {
    return 'rgb(' + Math.round(c[0]) + ',' + Math.round(c[1]) + ',' + Math.round(c[2]) + ')';
  }

  // From the bottom layer up, like the program.
  function colorOf(k, t) {
    var c = UNLIT;
    if (on.wave) {
      var ph = k.x / LENGTH - SPEED * t;
      ph = (ph - Math.floor(ph)) * WAVE.length;
      var i = Math.floor(ph) % WAVE.length;
      c = mix(WAVE[i], WAVE[(i + 1) % WAVE.length], ph - Math.floor(ph));
    }
    if (on.ripple) {
      var a = 0;
      presses.forEach(function (p) {
        var age = t - p.at;
        var d = Math.hypot(k.x - p.x, k.y - p.y);
        a = Math.max(a, Math.max(0, 1 - Math.abs(d - RING_SPEED * age) / RING_WIDTH) * (1 - age / RING_LIFE));
      });
      c = mix(c, [255, 255, 255], a);
    }
    if (on.keys && wasd[k.code]) {
      c = ORANGE;
    }
    if (on.state && mining && k.code === 'KeyM') {
      c = GREEN;
    }
    return c;
  }

  function size() {
    var width = canvas.clientWidth;
    var ratio = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(width * ratio);
    canvas.height = Math.round(width * ratio * H / W);
    unit = canvas.width / W;
    glow.width = W * 2;
    glow.height = H * 2;
  }

  function roundRect(x, y, w, h, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }

  // The touchscreen with a page of example buttons. It has no light layers.
  function screen() {
    var x = 15.6 * unit;
    var y = 0.06 * unit;
    var w = 3.3 * unit;
    var h = 4.3 * unit;
    ctx.fillStyle = '#080c18';
    ctx.strokeStyle = '#46557c';
    ctx.lineWidth = Math.max(1, unit * 0.04);
    roundRect(x, y, w, h, unit * 0.16);
    ctx.fill();
    ctx.stroke();
    var step = unit * 1.02;
    var b = unit * 0.78;
    var cut = unit * 0.2;
    ['#00aaff', '#ff9a3d', '#a97bff', '#3ddc84', '#00aaff', '#ff4d6a',
      '#eaeffa', '#a97bff', '#3ddc84', '#ff9a3d', '#eaeffa', '#ff4d6a'].forEach(function (c, i) {
      var bx = x + (w - 2 * step - b) / 2 + (i % 3) * step;
      var by = y + (h - 3 * step - b) / 2 + Math.floor(i / 3) * step;
      ctx.strokeStyle = c;
      ctx.beginPath();
      ctx.moveTo(bx, by);
      ctx.lineTo(bx + b, by);
      ctx.lineTo(bx + b, by + b - cut);
      ctx.lineTo(bx + b - cut, by + b);
      ctx.lineTo(bx, by + b);
      ctx.closePath();
      ctx.moveTo(bx + b, by + b - cut * 0.45);
      ctx.lineTo(bx + b - cut * 0.45, by + b);
      ctx.stroke();
    });
  }

  function draw() {
    presses = presses.filter(function (p) { return clock - p.at < RING_LIFE; });
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    gtx.clearRect(0, 0, glow.width, glow.height);
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    screen();
    keys.forEach(function (k) {
      var c = colorOf(k, clock);
      var lit = c !== UNLIT;
      var x = (k.x - k.w / 2 + 0.5) * unit;
      var y = (k.y + TOP) * unit;
      var gap = unit * 0.06;
      ctx.fillStyle = css(c);
      roundRect(x + gap, y + gap, k.w * unit - 2 * gap, k.h * unit - 2 * gap, unit * 0.13);
      ctx.fill();
      if (k.label && unit > 26) {
        ctx.fillStyle = lit ? 'rgba(4,8,18,0.82)' : 'rgba(155,168,194,0.8)';
        ctx.font = '600 ' + Math.round(unit * (k.label.length > 1 ? 0.3 : 0.4)) + 'px "Barlow Condensed", sans-serif';
        ctx.fillText(k.label, x + k.w * unit / 2, y + k.h * unit / 2 + unit * 0.02);
      }
      if (lit) {
        gtx.fillStyle = css(c);
        gtx.fillRect((k.x - k.w / 2 + 0.5) * 2, (k.y + TOP) * 2, k.w * 2, k.h * 2);
      }
    });
  }

  function press(k) {
    presses.push({ x: k.x, y: k.y, at: clock });
    if (presses.length > 12) {
      presses.shift();
    }
    if (k.code === 'KeyM') {
      mining = !mining;
    }
    if (calm.matches) {
      draw();
    }
  }

  function tick(now) {
    frame = 0;
    if (!visible || document.hidden || calm.matches) {
      return;
    }
    if (now - last >= 30) {
      clock += Math.min(now - last, 100) / 1000;
      last = now;
      if (!touched && clock > nextDemo) {
        press(byCode['Key' + 'RTYFGHJKLVBUI'.charAt(Math.floor(Math.random() * 13))]);
        nextDemo = clock + 1.6;
      }
      draw();
    }
    frame = requestAnimationFrame(tick);
  }
  function run() {
    if (!frame) {
      last = performance.now();
      frame = requestAnimationFrame(tick);
    }
  }

  // The page only looks at which key it is; typing keeps working as usual.
  document.addEventListener('keydown', function (e) {
    var k = byCode[e.code];
    if (visible && k && !e.repeat) {
      touched = true;
      press(k);
    }
  });
  canvas.addEventListener('pointerdown', function (e) {
    var r = canvas.getBoundingClientRect();
    var x = (e.clientX - r.left) / r.width * W;
    var y = (e.clientY - r.top) / r.width * W;
    keys.some(function (k) {
      var hit = x >= k.x - k.w / 2 + 0.5 && x <= k.x + k.w / 2 + 0.5 && y >= k.y + TOP && y <= k.y + TOP + k.h;
      if (hit) {
        touched = true;
        press(k);
      }
      return hit;
    });
  });
  box.querySelectorAll('[data-layer]').forEach(function (b) {
    b.addEventListener('click', function () {
      var name = b.getAttribute('data-layer');
      on[name] = !on[name];
      b.setAttribute('aria-checked', String(on[name]));
      draw();
    });
  });

  box.classList.add('is-ready');
  size();
  draw();
  window.addEventListener('resize', function () {
    size();
    draw();
  });
  document.addEventListener('visibilitychange', run);
  calm.addEventListener('change', run);
  if (document.fonts && document.fonts.load) {
    document.fonts.load('600 16px "Barlow Condensed"').then(draw, function () {});
  }
  new IntersectionObserver(function (entries) {
    visible = entries[entries.length - 1].isIntersecting;
    run();
  }, { threshold: 0.15 }).observe(canvas);
})();
