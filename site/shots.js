/* SPDX-License-Identifier: GPL-2.0-or-later */
// The carousel with pictures of the window, and the large view of a picture.
// Both read what is in the page, so a new picture in shots.json needs no
// change here. Without this script the row of pictures still scrolls, and a
// click opens the picture file.
(function () {
  function picture(link) {
    return Array.prototype.filter.call(link.querySelectorAll('img'), function (img) {
      return getComputedStyle(img).display !== 'none';
    })[0] || link.querySelector('img');
  }

  function carousel(box) {
    var track = box.querySelector('.shots-track');
    var tabs = Array.prototype.slice.call(box.querySelectorAll('.shots-list a'));
    var slides = Array.prototype.slice.call(box.querySelectorAll('.shot'));
    var arrows = box.querySelector('.shots-arrows');
    var current = 0;
    var frame = 0;
    var target = -1;
    var timer = 0;
    var calm = window.matchMedia('(prefers-reduced-motion: reduce)');

    function mark(i) {
      current = i;
      tabs.forEach(function (tab, n) {
        if (n === i) {
          tab.setAttribute('aria-current', 'true');
        } else {
          tab.removeAttribute('aria-current');
        }
      });
      // On a small screen the list is a row that scrolls.
      var list = tabs[i].parentNode;
      list.scrollLeft = tabs[i].offsetLeft - list.offsetLeft - 16;
    }
    function leftOf(i) {
      return slides[i].offsetLeft - track.offsetLeft;
    }
    function shown() {
      return Math.max(0, Math.min(slides.length - 1, Math.round(track.scrollLeft / track.clientWidth)));
    }
    function arrive() {
      if (target < 0) {
        return;
      }
      if (Math.abs(track.scrollLeft - leftOf(target)) >= 2) {
        track.scrollTo({ left: leftOf(target), behavior: 'instant' });
      }
      target = -1;
      if (shown() !== current) {
        mark(shown());
      }
    }
    function wait() {
      clearTimeout(timer);
      timer = setTimeout(arrive, 200);
    }
    function go(i) {
      i = (i + slides.length) % slides.length;
      target = i;
      track.scrollTo({ left: leftOf(i), behavior: calm.matches ? 'auto' : 'smooth' });
      mark(i);
      wait();
    }
    ['pointerdown', 'touchstart', 'wheel'].forEach(function (type) {
      track.addEventListener(type, function () {
        target = -1;
      }, { passive: true });
    });

    tabs.forEach(function (tab, i) {
      tab.addEventListener('click', function (e) {
        e.preventDefault();
        go(i);
      });
    });
    track.addEventListener('scroll', function () {
      if (target >= 0) {
        wait();
        return;
      }
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(function () {
        var i = Math.round(track.scrollLeft / track.clientWidth);
        if (i !== current && Math.abs(track.scrollLeft - i * track.clientWidth) < 2 && slides[i]) {
          mark(i);
        }
      });
    });
    window.addEventListener('resize', function () {
      track.scrollTo({ left: leftOf(current) });
    });
    if (arrows && slides.length > 1) {
      arrows.hidden = false;
      arrows.querySelector('[data-go="prev"]').addEventListener('click', function () { go(current - 1); });
      arrows.querySelector('[data-go="next"]').addEventListener('click', function () { go(current + 1); });
    }
    mark(0);
  }

  function largeView() {
    var dialog = document.createElement('dialog');
    if (typeof dialog.showModal !== 'function') {
      return;
    }
    dialog.className = 'large';
    dialog.setAttribute('aria-label', 'Large picture');
    var close = document.createElement('button');
    close.type = 'button';
    close.className = 'btn small';
    close.textContent = 'Close';
    var big = document.createElement('img');
    dialog.appendChild(close);
    dialog.appendChild(big);
    document.body.appendChild(dialog);

    document.querySelectorAll('.shot-zoom').forEach(function (link) {
      link.addEventListener('click', function (e) {
        if (e.ctrlKey || e.metaKey || e.shiftKey) {
          return;
        }
        e.preventDefault();
        var img = picture(link);
        big.src = img.src;
        big.alt = img.alt;
        dialog.showModal();
      });
    });
    close.addEventListener('click', function () { dialog.close(); });
    dialog.addEventListener('click', function (e) {
      if (e.target === dialog || e.target === big) {
        dialog.close();
      }
    });
  }

  document.addEventListener('DOMContentLoaded', function () {
    document.querySelectorAll('.shots').forEach(carousel);
    largeView();
  });
})();
