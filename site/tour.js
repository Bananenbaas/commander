// The pictures of the window at the top of the page: tabs and arrows move
// the row of pictures, a click on a picture opens it large in a dialog.
// Without this script the row still scrolls by itself, the tabs jump to a
// picture and a click opens the picture file.
(function () {
  document.addEventListener('DOMContentLoaded', function () {
    var tour = document.getElementById('tour');
    var dialog = document.getElementById('lightbox');
    if (!tour) {
      return;
    }
    var track = tour.querySelector('.tour-track');
    var slides = Array.prototype.slice.call(tour.querySelectorAll('.tour-slide'));
    var tabs = Array.prototype.slice.call(tour.querySelectorAll('.tour-tab'));
    var prev = tour.querySelector('[data-tour="prev"]');
    var next = tour.querySelector('[data-tour="next"]');
    var still = window.matchMedia('(prefers-reduced-motion: reduce)');
    var current = 0;
    var frame = 0;

    function theme() {
      return document.documentElement.getAttribute('data-theme') === 'light' ? 'light' : 'dark';
    }

    // The picture of the slide that the theme shows.
    function picture(i) {
      return slides[i].querySelector(theme() === 'light' ? '.shot-light' : '.shot-dark');
    }

    // Load the other pictures once someone starts to look, so that a tab
    // never opens on an empty frame.
    var warmed = false;
    function warm() {
      if (warmed) {
        return;
      }
      warmed = true;
      slides.forEach(function (slide, i) {
        picture(i).loading = 'eager';
      });
    }

    function mark(i) {
      current = i;
      tabs.forEach(function (tab, t) {
        tab.setAttribute('aria-selected', t === i ? 'true' : 'false');
        tab.tabIndex = t === i ? 0 : -1;
      });
      slides.forEach(function (slide, s) {
        slide.setAttribute('aria-hidden', s === i ? 'false' : 'true');
        slide.querySelector('.tour-zoom').tabIndex = s === i ? 0 : -1;
      });
      prev.disabled = i === 0;
      next.disabled = i === slides.length - 1;
      // On a narrow screen the tabs are a row that scrolls; keep this one in view.
      var row = tabs[i].parentNode;
      if (row.scrollWidth > row.clientWidth) {
        row.scrollTo({ left: tabs[i].offsetLeft - row.offsetLeft - 24, behavior: still.matches ? 'auto' : 'smooth' });
      }
    }

    function go(i) {
      i = Math.max(0, Math.min(slides.length - 1, i));
      warm();
      track.scrollTo({ left: slides[i].offsetLeft - track.offsetLeft, behavior: still.matches ? 'auto' : 'smooth' });
      mark(i);
    }

    // Tabs in the sense of the ARIA tab pattern once the script runs.
    tour.querySelector('.tour-tabs').setAttribute('role', 'tablist');
    tabs.forEach(function (tab, i) {
      tab.setAttribute('role', 'tab');
      tab.setAttribute('aria-controls', slides[i].id);
      slides[i].setAttribute('role', 'tabpanel');
      tab.addEventListener('click', function (e) {
        e.preventDefault();
        go(i);
      });
      tab.addEventListener('keydown', function (e) {
        var to = e.key === 'ArrowRight' ? i + 1 : e.key === 'ArrowLeft' ? i - 1 :
          e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1 : null;
        if (to === null) {
          return;
        }
        e.preventDefault();
        to = (to + tabs.length) % tabs.length;
        go(to);
        tabs[to].focus();
      });
    });

    prev.addEventListener('click', function () { go(current - 1); });
    next.addEventListener('click', function () { go(current + 1); });
    tour.querySelector('.tour-arrows').hidden = false;
    tour.classList.add('is-ready');
    tour.addEventListener('pointerenter', warm);
    tour.addEventListener('focusin', warm);

    // A swipe or a trackpad moves the row too; the tabs follow it.
    track.addEventListener('scroll', function () {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(function () {
        var i = Math.round(track.scrollLeft / track.clientWidth);
        if (i !== current && i >= 0 && i < slides.length) {
          warm();
          mark(i);
        }
      });
    });
    window.addEventListener('resize', function () {
      track.scrollTo({ left: slides[current].offsetLeft - track.offsetLeft });
    });

    mark(0);

    if (!dialog || typeof dialog.showModal !== 'function') {
      return;
    }
    var big = dialog.querySelector('.lightbox-img');
    var title = dialog.querySelector('.lightbox-title');
    var text = dialog.querySelector('.lightbox-text');
    var bigPrev = dialog.querySelector('[data-lightbox="prev"]');
    var bigNext = dialog.querySelector('[data-lightbox="next"]');
    var shown = 0;

    function show(i) {
      shown = (i + slides.length) % slides.length;
      var pic = picture(shown);
      big.src = pic.currentSrc || pic.src;
      big.alt = pic.alt;
      title.textContent = tabs[shown].textContent.replace(/^\s*\d+\s*/, '').replace(/\s+/g, ' ') +
        ' · ' + (shown + 1) + ' of ' + slides.length;
      text.textContent = slides[shown].querySelector('figcaption p').textContent;
    }

    slides.forEach(function (slide, i) {
      slide.querySelector('.tour-zoom').addEventListener('click', function (e) {
        e.preventDefault();
        show(i);
        dialog.showModal();
      });
    });
    bigPrev.addEventListener('click', function () { show(shown - 1); });
    bigNext.addEventListener('click', function () { show(shown + 1); });
    dialog.querySelector('[data-lightbox="close"]').addEventListener('click', function () {
      dialog.close();
    });
    // A click on the dark space around the picture closes it, like Escape.
    dialog.addEventListener('click', function (e) {
      if (e.target === dialog || e.target.classList.contains('lightbox-stage')) {
        dialog.close();
      }
    });
    dialog.addEventListener('keydown', function (e) {
      if (e.key === 'ArrowLeft') {
        show(shown - 1);
      } else if (e.key === 'ArrowRight') {
        show(shown + 1);
      }
    });
    // The row below shows the picture that was open last.
    dialog.addEventListener('close', function () {
      if (shown !== current) {
        go(shown);
        slides[shown].querySelector('.tour-zoom').focus({ preventScroll: true });
      }
      big.removeAttribute('src');
    });
  });
})();
