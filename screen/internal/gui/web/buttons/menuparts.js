/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var W = window.CommanderButtonWords;
  var F = window.CommanderFields;
  var Find = window.CommanderOfferSearch;
  var HAIR = 0.02;
  var made = 0;

  function build(tag, cls, kids) {
    var n = document.createElement(tag);
    n.className = cls;
    n.append.apply(n, kids || []);
    return n;
  }

  function newId() {
    made += 1;
    return "bfind-" + made;
  }

  function sign(name, cls) {
    var svg = window.CommanderSigns.sign(name);
    svg.setAttribute("class", "bsign " + cls);
    return svg;
  }

  function write(node, text, words) {
    node.replaceChildren.apply(node, Find.parts(text, words || []).map(function (part) {
      return part.hit ? build("mark", "", [part.text]) : part.text;
    }));
    return node;
  }

  function option(key, cls, kids, chosen) {
    var n = build("div", "bfind-option " + cls, kids);
    n.id = newId();
    n.setAttribute("role", "option");
    n.setAttribute("data-key", "pop:" + key);
    n.setAttribute("aria-selected", chosen ? "true" : "false");
    return n;
  }

  function fold(key, title, isOpen) {
    var n = build("button", "bfind-fold", [sign(isOpen ? "open" : "more", ""), build("span", "bfind-title bfind-cut", [title])]);
    n.type = "button";
    n.tabIndex = -1;
    n.id = newId();
    n.setAttribute("data-key", "pop:fold:" + key);
    n.setAttribute("aria-expanded", isOpen ? "true" : "false");
    return { node: n, fold: key, isOpen: isOpen };
  }

  function section(head, kids) {
    var title = head.fold ? head.fold.node : write(build("span", "bfind-title bfind-cut"), head.title, head.words);
    var by = head.by ? [write(build("span", "bfind-by bfind-cut"), head.by, head.words)] : [];
    var says = [head.says || ""].concat(head.presses === undefined ? [] : head.presses).map(function (text) {
      return build("span", "bfind-says bfind-cut", [text]);
    });
    title.id = title.id || newId();
    var n = build("div", "bfind-section", [
      build("div", "bfind-head" + (head.quiet ? " quiet" : "") + (says.length > 1 ? " three" : ""), [build("span", "bfind-who", [title].concat(by))].concat(says))
    ].concat(kids));
    n.setAttribute("role", "group");
    n.setAttribute("aria-labelledby", title.id);
    return n;
  }

  function columns(nodes) {
    var n = build("div", "bfind-columns", nodes);
    n.style.setProperty("--rows", String(Math.ceil(nodes.length / 2)));
    return n;
  }

  function group(key, name, count, chosen, danger) {
    var kids = [build("span", "bfind-cut", [name])];
    if (danger) {
      kids.unshift(sign("warning", "bfind-warning"));
    }
    if (chosen) {
      kids.push(sign("check", "bfind-check"));
    }
    if (count !== null) {
      kids.push(build("span", "bfind-count", [String(count)]), sign("more", "bfind-next"));
    }
    return option(key, "bfind-group", kids, chosen);
  }

  function frame(label, onInput) {
    var ui = {
      input: F.text({ key: "pop:search", onInput: onInput }), label: build("label", "label-caps", [W.menu.search]),
      box: build("div", "bfind-options"), list: build("div", "bfind-list"),
      all: build("button", "bfind-all", [sign("back", ""), W.menu.all])
    };
    ui.input.id = newId();
    ui.label.htmlFor = ui.input.id;
    ui.box.id = newId();
    ui.box.setAttribute("role", "listbox");
    ui.box.setAttribute("aria-label", label);
    [["role", "combobox"], ["aria-expanded", "true"], ["aria-autocomplete", "list"], ["aria-controls", ui.box.id]].forEach(function (a) {
      ui.input.setAttribute(a[0], a[1]);
    });
    ui.all.type = "button";
    ui.all.setAttribute("data-key", "pop:groups");
    ui.list.tabIndex = -1;
    ui.node = build("div", "bfind", [build("div", "bfind-top", [ui.label, build("div", "bfind-field", [sign("search", "bfind-lens"), ui.input])]), ui.list]);
    return ui;
  }

  function notFound(text, onClear) {
    var line = build("p", "bfind-nothing", [W.menu.notFound(text)]);
    line.setAttribute("role", "status");
    return [line, F.small({ key: "pop:clear", text: W.menu.clear, onClick: onClear })];
  }

  function showWhole(list) {
    var all = Array.from(list.querySelectorAll(".bfind-cut")).filter(function (n) {
      return !n.closest(".keys");
    });
    var text = document.createRange();
    var cut = all.map(function (n) {
      text.selectNodeContents(n);
      return text.getBoundingClientRect().width > n.getBoundingClientRect().width + HAIR;
    });
    all.forEach(function (n, i) {
      if (cut[i]) {
        n.title = n.textContent;
      } else if (n.title) {
        n.removeAttribute("title");
      }
    });
  }

  function nodesOf(items) {
    return items.map(function (item) {
      return item.node;
    });
  }

  window.CommanderMenuParts = {
    build: build, sign: sign, write: write, option: option, fold: fold, section: section, columns: columns, group: group, frame: frame, notFound: notFound, showWhole: showWhole, nodesOf: nodesOf
  };
})();
