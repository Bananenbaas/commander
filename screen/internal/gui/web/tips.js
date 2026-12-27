/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var GAP = 8;
  var made = 0;
  var tip = null;
  var tipOf = null;
  var dismissed = null;
  var isPointed = false;
  var linger = window.CommanderCommon.linger(close);
  var gone = new MutationObserver(function () {
    if (!tipOf || tipOf.isConnected) {
      return;
    }
    var again = isPointedAt() && keyOf(tipOf) ? document.querySelector(".bhelp [data-key=\"" + CSS.escape(keyOf(tipOf)) + "\"]") : null;
    if (again) {
      tipOf = again;
      put();
    } else {
      close();
    }
  });

  function isPointedAt() {
    return !!tip && isPointed;
  }

  function close() {
    linger.stay();
    if (!tip) {
      return false;
    }
    window.removeEventListener("scroll", follow, true);
    window.removeEventListener("resize", follow);
    document.removeEventListener("keydown", escape, true);
    gone.disconnect();
    tip.remove();
    tip = tipOf = null;
    return true;
  }

  function closeOf(at) {
    if (tipOf === at) {
      close();
    }
  }

  function put() {
    tip.style.left = tip.style.top = "0";
    var from = tipOf.getBoundingClientRect();
    var is = tip.getBoundingClientRect();
    var above = from.top - is.height - GAP;
    tip.style.left = Math.max(GAP, Math.min(from.left - GAP, window.innerWidth - is.width - GAP)) + "px";
    tip.style.top = (above >= GAP ? above : from.bottom + GAP) + "px";
  }

  function follow() {
    var at = tipOf.getBoundingClientRect();
    if (tipOf.contains(document.elementFromPoint(at.left + at.width / 2, at.top + at.height / 2))) {
      put();
    } else {
      close();
    }
  }

  function keyOf(b) {
    return b.getAttribute("data-key");
  }

  function focused(b, words, stays) {
    if (!dismissed || keyOf(b) !== dismissed) {
      open(b, words, stays);
    }
  }

  function escape(e) {
    var at = tipOf;
    if (e.key === "Escape" && close()) {
      dismissed = document.activeElement === at ? keyOf(at) : null;
      e.preventDefault();
      e.stopPropagation();
    }
  }

  function open(at, words, stays) {
    if (tipOf === at && tip.textContent === words) {
      linger.stay();
      return;
    }
    var dialog = at.closest("dialog");
    var text = document.createElement("span");
    close();
    isPointed = false;
    tip = document.createElement("div");
    tip.className = "btip";
    if (stays) {
      tip.classList.add("bstays");
      tip.addEventListener("mouseenter", linger.stay);
      tip.addEventListener("mousemove", function () {
        isPointed = true;
      });
      tip.addEventListener("mouseleave", function () {
        isPointed = false;
        linger.leave();
      });
    }
    text.textContent = words;
    tip.appendChild(text);
    tipOf = at;
    (dialog || document.body).appendChild(tip);
    put();
    window.addEventListener("scroll", follow, true);
    window.addEventListener("resize", follow);
    gone.observe(document.body, { childList: true, subtree: true });
    if (!dialog) {
      document.addEventListener("keydown", escape, true);
    }
  }

  function named(b, name) {
    b.setAttribute("aria-label", name);
    b.addEventListener("mouseenter", function () {
      open(b, name);
    });
    b.addEventListener("focus", function () {
      if (b.matches(":focus-visible")) {
        focused(b, name);
      }
    });
    ["mouseleave", "blur"].forEach(function (type) {
      b.addEventListener(type, function () {
        closeOf(b);
      });
    });
  }

  function whole(n, key) {
    var rest = n.getAttribute("tabindex");

    function isCut() {
      return n.scrollWidth > n.clientWidth;
    }

    function stop() {
      if (isCut()) {
        n.tabIndex = 0;
      } else if (n.isConnected) {
        closeOf(n);
        if (rest === null) {
          n.removeAttribute("tabindex");
        } else {
          n.setAttribute("tabindex", rest);
        }
      }
    }

    if (key) {
      n.setAttribute("data-key", key);
    }
    n.tabIndex = -1;
    n.title = n.textContent;
    n.addEventListener("focus", function () {
      if (isCut() && n.matches(":focus-visible")) {
        focused(n, n.textContent);
      }
    });
    n.addEventListener("blur", function () {
      closeOf(n);
    });
    new ResizeObserver(stop).observe(n);
    return n;
  }

  function help(o) {
    var node = document.createElement("span");
    var b = document.createElement("button");
    var words = document.createElement("span");
    made += 1;
    node.className = "bhelp";
    b.className = o.cls || "bstep-q";
    b.type = "button";
    b.textContent = "?";
    b.setAttribute("data-key", o.key);
    words.id = "tip-" + made;
    words.hidden = true;
    b.setAttribute("aria-describedby", words.id);

    function say(name, text) {
      b.setAttribute("aria-label", name || "?");
      if (words.textContent !== text) {
        words.textContent = text;
        if (tipOf === b) {
          open(b, text, true);
        }
      }
    }

    ["mouseenter"].concat(o.onClick ? [] : "click").forEach(function (type) {
      b.addEventListener(type, function () {
        open(b, words.textContent, true);
      });
    });
    b.addEventListener("focus", function () {
      focused(b, words.textContent, true);
    });
    if (o.onClick) {
      b.addEventListener("click", o.onClick);
    }
    b.addEventListener("mouseleave", linger.leave);
    b.addEventListener("blur", function () {
      if (!isPointedAt()) {
        close();
      }
    });
    b.addEventListener("keydown", escape);
    say(o.name, o.text || "");
    node.appendChild(b);
    node.appendChild(words);
    return { node: node, id: words.id, say: say };
  }

  document.addEventListener("focusin", function (e) {
    if (dismissed && keyOf(e.target) !== dismissed) {
      dismissed = null;
    }
  });

  window.CommanderTips = { help: help, named: named, whole: whole, close: close };
})();
