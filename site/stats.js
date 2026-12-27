/* SPDX-License-Identifier: GPL-2.0-or-later */
// Asks whether the visit may be counted, and loads the counter only after a
// yes. .github/scripts/umami_tag.py adds this script when the site is
// published, with the counter's address and website ID as data attributes.
// Without a stored yes nothing is loaded: no choice, a no, no storage, or a
// browser that asks sites not to track all mean the visit is not counted.
(function () {
  var self = document.currentScript;
  var config = self ? self.dataset : {};
  if (!config.src || !config.websiteId) {
    return;
  }
  var CHOICE = 'commander-statistics'; // 'granted' or 'denied'
  var OFF = 'umami.disabled'; // the counter looks at this before it sends
  var notice = null;
  var opener = null;

  function read() {
    try {
      return localStorage.getItem(CHOICE);
    } catch (e) {
      return null;
    }
  }
  // Says whether the choice was really stored: without storage a later no
  // could not be kept, so then nothing is counted.
  function store(value) {
    try {
      localStorage.setItem(CHOICE, value);
      if (value === 'granted') {
        localStorage.removeItem(OFF);
      } else {
        localStorage.setItem(OFF, '1');
      }
      return localStorage.getItem(CHOICE) === value;
    } catch (e) {
      return false;
    }
  }
  function refusesTracking() {
    return navigator.doNotTrack === '1' || window.doNotTrack === '1' || navigator.globalPrivacyControl === true;
  }

  function load() {
    if (document.getElementById('umami-script')) {
      return;
    }
    var s = document.createElement('script');
    s.id = 'umami-script';
    s.defer = true;
    s.src = config.src;
    s.dataset.websiteId = config.websiteId;
    s.dataset.domains = config.domains || '';
    s.dataset.excludeSearch = 'true';
    s.dataset.excludeHash = 'true';
    s.dataset.doNotTrack = 'true';
    if (config.hostUrl) {
      s.dataset.hostUrl = config.hostUrl;
    }
    document.head.appendChild(s);
  }

  function close() {
    if (notice) {
      notice.remove();
      notice = null;
    }
    if (opener) {
      opener.focus();
      opener = null;
    }
  }
  function button(text, value) {
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'btn small';
    b.textContent = text;
    b.addEventListener('click', function () {
      if (store(value) && value === 'granted') {
        load();
      }
      close();
    });
    return b;
  }
  function ask() {
    if (notice) {
      return;
    }
    notice = document.createElement('section');
    notice.className = 'notice';
    notice.setAttribute('aria-label', 'Visit statistics');
    var text = document.createElement('p');
    text.textContent = 'May we count your visit? We use Umami on our own server. No cookies, no ads. ';
    if (refusesTracking()) {
      text.textContent = 'Your browser asks sites not to track you, so your visits are not counted. ';
    }
    var more = document.createElement('a');
    more.href = '/privacy/#statistics';
    more.textContent = 'What we store';
    text.appendChild(more);
    var row = document.createElement('div');
    row.className = 'notice-actions';
    if (refusesTracking()) {
      row.appendChild(button('Close', 'denied'));
    } else {
      row.appendChild(button('No, thanks', 'denied'));
      row.appendChild(button('Yes, count it', 'granted'));
    }
    notice.appendChild(text);
    notice.appendChild(row);
    document.body.appendChild(notice);
  }

  document.addEventListener('DOMContentLoaded', function () {
    document.querySelectorAll('[data-statistics]').forEach(function (b) {
      b.hidden = false;
      b.addEventListener('click', function () {
        ask();
        opener = b;
        notice.querySelector('button').focus();
      });
    });
    var choice = read();
    if (refusesTracking()) {
      return;
    }
    if (choice === 'granted') {
      load();
    } else if (choice !== 'denied') {
      ask();
    }
  });
})();
