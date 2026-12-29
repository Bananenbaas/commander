/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

// The notice about a device's Windows service: the one notice every device
// page shows for the background service of its vendor, or for the program
// that takes its place on a motherboard, while it runs, and the
// card on the page's Advanced tab that shows it running and switched off,
// the same in form and wording on every device. One card, one line of text,
// then the "?" and the switch. Its texts come from DEVICES, one entry per device; a
// device added to Commander adds its entry and gets the same notice. The
// state comes from the service call; only the switch button makes the
// switchService call, and only the "?" the serviceHelp call. A page names
// its device, never a service: Commander's table decides which service a
// device has. Built with createElement and textContent only.

(function () {
  // The texts every device shares, as approved in docs/design/displaypad.md
  // and docs/design/g703-lighting.md. {phrase} is how the device's entry
  // names the service, {service} the service's name as Windows shows it,
  // which the service call's answer carries from Commander's table, so
  // users find it in services.msc. Without a name the parentheses are left
  // out.
  var RUNNING = "{phrase} ({service}) is running.";
  var IS_OFF = "{phrase} ({service}) is turned off.";
  var SWITCH_OFF = "Turn the service off";
  var SWITCH_ON = "Turn the service back on";
  var ABOUT = "About this service";
  var HELP_FAILED = "Could not open the help page";
  // A switch that failed, per kind of failure in the answer, in place of
  // the line. The user did not allow it at Windows' prompt:
  var REFUSED_OFF = "You didn't allow the change at the Windows prompt, so the service is still running.";
  var REFUSED_ON = "You didn't allow the change at the Windows prompt, so the service is still off.";
  // Any other failure, and a service that does not respond on a device
  // whose entry has no sentence for that:
  var OTHER_OFF = "{phrase} wasn't turned off and is still running.";
  var STILL_RUNNING = "{phrase} is still running. It won't start with Windows anymore. Restart the PC to stop it.";
  var UNREADABLE = "Commander couldn't check whether {phrase} is running.";
  var AUTOMATIC = "{phrase} has stopped, but it still starts with Windows.";
  var STILL_STARTS = "It still starts with Windows.";
  var OTHER_ON = "{phrase} wasn't turned on and is still off.";

  // DEVICES, by the device's id in the calls:
  //   product   the device's name in the texts, or none; the name the user
  //             gave the device takes its place
  //   phrase    how the texts name the service
  //   taken     the second sentence while the service has taken the
  //             device, only for a device where Commander measures that
  //             its vendor's software has it (the page's taken())
  //   help      what the "?" says on hover, per case
  //   stuck     the line when the service does not respond, or none
  //   running, switchOff, about, refusedOff
  //             in place of the shared text, where that says "service" and
  //             the device's vendor has a program instead
  //   starts    the line when that program ended but still starts with
  //             Windows after a switch off, or none
  var BASE_CAMP = "Mountain's Base Camp service";
  var BASE_CAMP_TAKEN = "Turning this service off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.";
  var BASE_CAMP_OFF = "You only need this service for Base Camp. When you turn it back on, it starts with Windows again if it did before. Windows asks for permission. Select the ? to read more.";
  var DEVICES = {
    displaypad: {
      product: "DisplayPad",
      phrase: BASE_CAMP,
      taken: "Commander can't use the DisplayPad.",
      help: {
        running: "This service also talks to the DisplayPad, so the DisplayPad's buttons and pictures may not work. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.",
        taken: BASE_CAMP_TAKEN,
        off: BASE_CAMP_OFF
      },
      stuck: ""
    },
    g703: {
      product: "G703",
      phrase: "Logitech's LampArray service",
      taken: "",
      help: {
        running: "This service comes with G HUB and can keep the G703's lighting off. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it to control Logitech devices from Windows Dynamic Lighting. Select the ? to read more.",
        off: "You only need this service to control Logitech devices from Windows Dynamic Lighting. When you turn it back on, it starts with Windows again if it did before. Windows asks for permission. Select the ? to read more."
      },
      stuck: ""
    },
    motherboard: {
      product: "",
      phrase: "Gigabyte's RGB Fusion",
      taken: "",
      running: "{phrase} ({service}) is running in the background.",
      switchOff: "Turn RGB Fusion off",
      about: "About RGB Fusion",
      refusedOff: "You didn't allow the change at the Windows prompt, so RGB Fusion is still running.",
      starts: "Gigabyte's RGB Fusion has stopped, but it still starts with Windows.",
      help: {
        running: "RGB Fusion only controls lighting and keeps running after you close it. Turning it off stops it and keeps it from starting with Windows. Opening it again undoes that. Windows asks for permission. You only need it for lighting Commander doesn't control, such as memory. Select the ? to read more."
      },
      stuck: "Gigabyte's RGB Fusion isn't responding. Restart the PC to stop it."
    }
  };

  // CASES is the form of the notice per case, the same for every device:
  // the service runs, it has taken the device, it ended but still starts with
  // Windows, or it is switched off. on is the switch its button makes; a
  // failure of that switch is what the case can show.
  var CASES = {
    running: { cls: "card mpservice", line: RUNNING, help: "running", button: SWITCH_OFF, key: "off", on: false },
    taken: { cls: "card mpservice mpservicewarn", line: RUNNING, taken: true, help: "taken", button: SWITCH_OFF, key: "off", on: false },
    starts: { cls: "card mpservice", starts: true, help: "running", button: SWITCH_OFF, key: "off", on: false },
    unreadable: { cls: "card mpservice", line: UNREADABLE, help: "running" },
    automatic: { cls: "card mpservice", line: AUTOMATIC, help: "running", button: SWITCH_OFF, key: "off", on: false },
    off: { cls: "card mpservice", line: IS_OFF, help: "off", button: SWITCH_ON, key: "on", on: true }
  };

  // LOOK_AGAIN_MS is when the notice reads the service again while
  // Commander says it is busy without saying for how long (a switch runs
  // in another window, or the service is starting or stopping), so the
  // button takes clicks again once it may.
  var LOOK_AGAIN_MS = 2000;

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // stateOf takes the state of the service from an answer; anything the
  // notice does not know shows nothing.
  function stateOf(v) {
    return v === "unreadable" || v === "automatic" || v === "running" || v === "starts" || v === "off" ? v : "none";
  }

  // sentences puts text into the line as its sentences, each a span that
  // stays whole, with a space between them: the line breaks only between
  // two sentences. cls is added to the class of every span.
  function sentences(el, line, text, cls) {
    text.split(/(?<=\.) /).forEach(function (s, i) {
      if (i > 0 || line.firstChild) {
        line.appendChild(document.createTextNode(" "));
      }
      line.appendChild(el("span", "mpservicesent" + (cls ? " " + cls : ""), s));
    });
  }

  // create makes the notice for one device. api: call, el, state() for the
  // state Commander sent last (for the name the user gave the device).
  // opts: device, the device's id; redraw(), the page's draw; shown() (may
  // be left out) whether the page shows the notice now at all, which the
  // card does not ask; taken() (may be left out) whether the device's vendor
  // software has it.
  function create(api, opts) {
    var el = api.el;
    var device = opts.device;
    var dev = DEVICES[device];
    var sv = {
      manual: false,
      state: "none", // the service as Commander read it: "running", "starts", "off" or "none"
      name: "", // its name as Windows shows it
      busy: false, // Commander does not switch it now
      gen: 0, // counts reads, so an overtaken answer is ignored
      switching: false, // a switch made here runs
      held: "", // the case the notice shows while a switch runs
      helpError: "",
      failed: null, // the switch that failed last: { on, kind }
      timer: 0 // the next read while busy
    };

    function redraw() {
      if (typeof opts.redraw === "function") {
        opts.redraw();
      }
    }

    // named is a text with the device's product name, as the texts above
    // write it ("the G703's", "the DisplayPad"), in the form the window's
    // api.names gives for the device: the same words for the product's
    // name, the name the user gave it without "the" ("My board's").
    function named(text) {
      var names = api.names;
      if (!names || !dev.product) {
        return text;
      }
      var p = dev.product.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      var form = new RegExp("\\b(?:(The|the) )?" + p + "('s)?(?![\\w])", "g");
      return text.replace(form, function (all, the, poss) {
        if (!the) {
          return names.bare(device) + (poss || "");
        }
        // "The" with its capital starts a sentence.
        if (the !== the.toLowerCase()) {
          return poss ? names.possessiveAtStart(device) : names.atStart(device);
        }
        return poss ? names.possessive(device) : names.inSentence(device);
      });
    }

    // phrased is a text with {phrase} and {service} filled in.
    function phrased(text) {
      text = text.split("{phrase}").join(dev.phrase);
      return sv.name ? text.split("{service}").join(sv.name) : text.split(" ({service})").join("");
    }

    function own(c, name, shared) {
      return !c.on && dev[name] || shared;
    }

    // failedLine is the line of a switch that failed, by its kind.
    function failedLine(f) {
      if (f.kind === "refused") {
        return own(f, "refusedOff", f.on ? REFUSED_ON : REFUSED_OFF);
      }
      if (!f.on && dev.help.off) {
        if (f.kind === "notResponding" && sv.manual) {
          return phrased(STILL_RUNNING);
        }
        if (!sv.manual && (f.kind === "notResponding" || f.kind === "manualFailed")) {
          return phrased(OTHER_OFF) + " " + STILL_STARTS;
        }
      }
      if (f.kind === "notResponding" && dev.stuck) {
        return named(dev.stuck);
      }
      return phrased(f.on ? OTHER_ON : OTHER_OFF);
    }

    // which is the one case the notice shows, a key of CASES, or "" for no
    // notice. While a switch runs it is the case from before the click, so
    // the notice does not change until the switch ended.
    function which() {
      if (sv.switching) {
        return sv.held;
      }
      if (sv.state === "running") {
        return dev.taken && typeof opts.taken === "function" && opts.taken() ? "taken" : "running";
      }
      if (dev.help.off && (sv.state === "unreadable" || sv.state === "automatic")) {
        return sv.state;
      }
      if (sv.state === "starts") {
        return dev.starts ? "starts" : "";
      }
      return sv.state === "off" && dev.help.off ? "off" : "";
    }

    // helpButton is the small square "?" after the text and before the
    // switch. On hover and with the keyboard's focus it says what the case
    // means and what the switch
    // does; a click opens the section about the service on the help page in
    // the browser. Commander picks the address from its table.
    function helpButton(note) {
      return window.CommanderTips.help({
        key: device + ":service:help",
        cls: "bsmall bicon",
        name: dev.about || ABOUT,
        text: note,
        onClick: function () {
          if (sv.helpError) {
            sv.helpError = "";
            redraw();
          }
          api.call("serviceHelp", { device: device }).then(null, function (err) {
            sv.helpError = api.plainError(HELP_FAILED, err);
            redraw();
          });
        }
      }).node;
    }

    // powerIcon is the standard power symbol (IEC 5009): an open circle
    // with a stroke through the gap at the top. It takes the color of the
    // button's text.
    function powerIcon() {
      var ns = "http://www.w3.org/2000/svg";
      var svg = document.createElementNS(ns, "svg");
      svg.setAttribute("viewBox", "0 0 24 24");
      svg.setAttribute("width", "16");
      svg.setAttribute("height", "16");
      svg.setAttribute("fill", "none");
      svg.setAttribute("stroke", "currentColor");
      svg.setAttribute("stroke-width", "1.8");
      svg.setAttribute("stroke-linecap", "round");
      svg.setAttribute("stroke-linejoin", "round");
      svg.setAttribute("aria-hidden", "true");
      var arc = document.createElementNS(ns, "path");
      arc.setAttribute("d", "m7.05 6.05a8 8 0 1 0 9.9 0");
      var bar = document.createElementNS(ns, "path");
      bar.setAttribute("d", "m12 3v8");
      svg.appendChild(arc);
      svg.appendChild(bar);
      return svg;
    }

    // switchButton is the switch of the case: a small square button with
    // the power symbol, lit while the service runs. Its text is its title
    // and its name.
    //
    // It takes no click while a switch runs, while the service settles
    // after one, and while it is starting or stopping: Commander says so
    // with busy.
    function switchButton(c) {
      var b = el("button", "bsmall bicon bpower");
      if (!c.on && c !== CASES.automatic) {
        b.classList.add("lit");
      }
      b.type = "button";
      b.title = own(c, "switchOff", c.button);
      b.setAttribute("aria-label", b.title);
      b.appendChild(powerIcon());
      b.setAttribute("data-key", device + ":service:" + c.key);
      b.addEventListener("click", function () {
        if (b.getAttribute("aria-disabled") !== "true") {
          switchService(c.on);
        }
      });
      if (sv.switching || sv.busy) {
        b.setAttribute("aria-disabled", "true");
        b.setAttribute("aria-busy", "true");
      }
      return b;
    }

    // node is the page's notice as it is now, or null for none, as while
    // the service is switched off.
    function node() {
      if (typeof opts.shown === "function" && !opts.shown()) {
        return null;
      }
      var c = CASES[which()];
      return c && c.on === false ? boxOf(c) : null;
    }

    function card() {
      var c = CASES[which()];
      if (!c) {
        return null;
      }
      var sec = el("section", "section");
      sec.appendChild(el("h2", "", dev.phrase));
      sec.appendChild(boxOf(c));
      return sec;
    }

    // boxOf is the case c as the notice and the card show it: one line, the
    // "?" and the switch. A switch that worked shows as the next case; one
    // that failed shows as its line in red, in place of the sentence, for as
    // long as the case stays.
    function boxOf(c) {
      var failed = sv.helpError || (c.starts ? dev.starts : sv.failed ? failedLine(sv.failed) : "");
      var box = el("div", c.cls);
      var line = el("p", failed ? "pline error" : "pline");
      sentences(el, line, failed || named(phrased(own(c, "running", c.line))), "");
      if (!failed && c.taken) {
        sentences(el, line, named(dev.taken), "mpservicemore");
      }
      line.setAttribute("role", "status");
      var row = el("div", "row");
      row.appendChild(helpButton(named(dev.help[c.help])));
      if (c.button) {
        row.appendChild(switchButton(c));
      }
      box.appendChild(line);
      box.appendChild(row);
      return box;
    }

    // takeBusy takes busy from an answer. While busy the notice reads the
    // service again when the settle time is over, or after LOOK_AGAIN_MS
    // when Commander gives no time.
    function takeBusy(res) {
      sv.busy = !!res.busy;
      if (sv.timer) {
        clearTimeout(sv.timer);
        sv.timer = 0;
      }
      if (sv.busy) {
        var ms = typeof res.busyMs === "number" && res.busyMs > 0 ? res.busyMs + 100 : LOOK_AGAIN_MS;
        sv.timer = setTimeout(function () {
          sv.timer = 0;
          load();
        }, ms);
      }
    }

    function take(state, manual, failure) {
      if (failure !== undefined) {
        sv.failed = failure;
      } else if (sv.manual !== !!manual) {
        sv.failed = null;
      }
      sv.manual = !!manual;
      if (stateOf(state) !== sv.state) {
        sv.helpError = "";
      }
      sv.state = stateOf(state);
      if (sv.failed && sv.state !== (sv.failed.on ? "off" : "running")) {
        sv.failed = null;
      }
    }

    // load reads the state of the service. It asks nothing of the device
    // and changes nothing; a read that fails shows nothing.
    function load() {
      if (sv.switching) {
        return;
      }
      sv.gen += 1;
      var gen = sv.gen;
      api.call("service", { device: device }).then(function (res) {
        if (gen !== sv.gen) {
          return;
        }
        res = res && typeof res === "object" && res.ok ? res : {};
        var before = sv.state + "|" + sv.manual + "|" + sv.name + "|" + sv.busy;
        take(res.state, res.manual);
        sv.name = str(res.service);
        takeBusy(res);
        if (sv.state + "|" + sv.manual + "|" + sv.name + "|" + sv.busy !== before) {
          redraw();
        }
      }, function () {
        if (gen === sv.gen && (sv.state !== "none" || sv.busy)) {
          take("none");
          takeBusy({});
          redraw();
        }
      });
    }

    // switchService is what the switch button does, and nothing else calls
    // it: Commander asks Windows for permission and switches the service
    // off (on false) or back on. The answer carries the state read anew,
    // whether Commander leaves the service alone for a while, and the kind
    // of a failure. A switch Commander did not make because the service
    // was not ready for it leaves no line: the button shows it busy.
    function switchService(on) {
      if (sv.switching || sv.busy) {
        return;
      }
      sv.held = which();
      sv.switching = true;
      sv.gen += 1;
      sv.failed = null;
      sv.helpError = "";
      redraw();
      var end = function (res) {
        sv.switching = false;
        sv.held = "";
        takeBusy(res);
        var failure = res.ok || (res.busy && !res.failure) ? null : { on: on, kind: str(res.failure) };
        take(typeof res.state === "string" ? res.state : sv.state, res.manual, failure);
        redraw();
        if (typeof res.state !== "string") {
          load();
        }
      };
      api.call("switchService", { device: device, on: on }).then(function (res) {
        end(res && typeof res === "object" ? res : {});
      }, function () {
        end({});
      });
    }

    return {
      node: node,
      card: card,
      load: load,
      forget: function () {
        sv.failed = null;
        if (sv.state === "starts") {
          sv.state = "none";
        }
      },
      installed: function () {
        return which() !== "";
      },
      running: function () {
        var c = CASES[which()];
        return !!c && c.on === false && c !== CASES.automatic;
      },
      busy: function () {
        return sv.switching || sv.busy;
      }
    };
  }

  function baseCampLighting(device) {
    DEVICES[device] = {
      product: "Everest Max",
      phrase: BASE_CAMP,
      taken: "Commander can't use the Everest Max.",
      help: {
        running: "This service also talks to the Everest Max, so its lighting may not work the way you set it here. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.",
        taken: BASE_CAMP_TAKEN,
        off: BASE_CAMP_OFF
      },
      stuck: ""
    };
  }

  window.CommanderService = { create: create, baseCampLighting: baseCampLighting };
})();
