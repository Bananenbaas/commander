/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// Renaming the device of a module: "Rename" under the page's heading
// and, while it is open, the field "Name" with Save, Cancel and "Use the
// product name". The field is made once per device and kept across
// redraws, so what is typed and its focus stay.
(function () {
  var MAX_NAME = 32;

  function create(api) {
    var el = api.el;
    var str = api.str;
    var renameEls = {};
    var renaming = "";

    function renameBox(id) {
      var r = renameEls[id];
      if (r) {
        return r;
      }
      var key = "rename:" + id;
      r = { node: el("div", "field rename"), input: el("input", "binput") };
      r.input.type = "text";
      r.input.maxLength = MAX_NAME;
      r.input.setAttribute("data-key", key + ":name");
      r.input.setAttribute("aria-label", "Name");
      r.input.addEventListener("keydown", function (e) {
        if (e.key === "Enter") {
          e.preventDefault();
          renameSave(id, r.input.value);
        } else if (e.key === "Escape") {
          e.preventDefault();
          renameClose(id);
        }
      });
      r.input.addEventListener("input", api.onTyped);
      r.save = el("button", "btn primary", "Save");
      r.cancel = el("button", "btn", "Cancel");
      r.product = el("button", "bsmall", "Use the product name");
      [r.save, r.cancel, r.product].forEach(function (b) {
        b.type = "button";
      });
      r.save.addEventListener("click", function () {
        renameSave(id, r.input.value);
      });
      r.cancel.addEventListener("click", function () {
        renameClose(id);
      });
      r.product.addEventListener("click", function () {
        renameSave(id, "");
      });
      var row = el("div", "row");
      row.appendChild(r.save);
      row.appendChild(r.cancel);
      row.appendChild(r.product);
      r.node.appendChild(el("p", "label-caps", "Name"));
      r.node.appendChild(r.input);
      r.node.appendChild(row);
      r.node.appendChild(api.noteLine(key));
      renameEls[id] = r;
      return r;
    }

    function givenName(m) {
      return m && m.renamed ? str(m.name) : "";
    }

    function nameTyped() {
      var r = renaming ? renameEls[renaming] : null;
      return !!r && r.input.value.trim() !== givenName(api.moduleOf(renaming));
    }

    function nameEditor() {
      var id = renaming;
      return {
        tab: "", panel: null, page: id, label: api.deviceName(id),
        ed: {
          save: function () {
            return renameSave(id, renameEls[id].input.value);
          },
          discard: function () {
            renaming = "";
            api.render();
          }
        }
      };
    }

    function renameOpen(id) {
      var m = api.moduleOf(id);
      var r = renameBox(id);
      r.input.value = givenName(m);
      r.input.placeholder = m ? str(m.product) : "";
      api.clearNote("rename:" + id);
      renaming = id;
      api.render();
      r.input.focus();
    }

    function renameClose(id) {
      renaming = "";
      api.render();
      var b = document.querySelector('[data-key="rename:' + id.replace(/["\\]/g, "") + '"]');
      if (b) {
        b.focus();
      }
    }

    function renameSave(id, name) {
      var key = "rename:" + id;
      api.setLead(key, "Could not save");
      return api.run(key, "renameDevice", { id: id, name: name }, function (res) {
        if (res && Array.isArray(res.modules)) {
          api.onModules(res.modules);
        }
        renaming = "";
      });
    }

    // renameRow is what a device module's page shows under its heading:
    // the Rename button, or the open field.
    function renameRow(id) {
      var key = "rename:" + id;
      if (renaming !== id) {
        var row = el("div", "rename-row");
        row.appendChild(api.button(key, "bsmall", "Rename", "Rename", function () {
          renameOpen(id);
        }));
        row.appendChild(api.noteLine(key));
        return row;
      }
      var m = api.moduleOf(id);
      var r = renameBox(id);
      r.product.hidden = !(m && m.renamed);
      [r.save, r.cancel, r.product].forEach(function (b) {
        if (api.busy(key)) {
          b.setAttribute("aria-disabled", "true");
        } else {
          b.removeAttribute("aria-disabled");
        }
      });
      return r.node;
    }

    // besideHead puts Rename on the right of the head, where the skeleton
    // of a device page has the device's own action. The open field stays
    // under the head.
    function besideHead(out) {
      var last = out[out.length - 1];
      if (!last || !last.classList || !last.classList.contains("rename-row")) {
        return out;
      }
      var box = el("div", "phead");
      var text = el("div", "phead-text");
      out.slice(0, -1).forEach(function (n) {
        text.appendChild(n);
      });
      box.appendChild(text);
      box.appendChild(last);
      return [box];
    }

    return {
      row: renameRow, beside: besideHead, typed: nameTyped, editor: nameEditor
    };
  }

  window.CommanderRename = { create: create };
})();
