/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function quoted(name) {
    return "\"" + name + "\"";
  }

  function andList(names) {
    return names.length < 3 ? names.join(" and ") : names.slice(0, -1).join(", ") + ", and " + names[names.length - 1];
  }

  var TURNED_OFF = {
    changed: " is off because its files changed. If you trust the new files, turn it on again in Settings, under Plugins.",
    asks: " is off because Commander needs your permission to run it. If you trust it, turn it on again in Settings, under Plugins."
  };

  function notRunning(plugin, why, more) {
    return plugin + (TURNED_OFF[why] || " isn't running" + more + ". " + (why === "stopped" ? "See why" : "Turn it on") + " in Settings, under Plugins.");
  }

  function count(n) {
    return String(Math.round(n * 100) / 100);
  }

  var thatProfile = "That game profile";

  function howMany(n) {
    return n === 1 ? "the button" : n + " buttons";
  }

  function failed(how, n) {
    return "Could not " + how + " " + howMany(n) + ". ";
  }

  function emptySpots(where, n) {
    return where + " has " + (n ? "only " + n : "no") + " empty " + (n === 1 ? "spot." : "spots.");
  }

  function another(hasPages) {
    return " Choose another " + (hasPages ? "page or " : "") + "game profile.";
  }

  var page = {
    buttons: "Buttons",
    buttonsOn: function (n) { return "Buttons on page " + n; },
    place: function (row, column) { return "Row " + row + ", column " + column; },
    empty: "empty",
    noTitle: "button without text",
    page: "Page",
    pages: "Pages",
    pageNumber: function (n) { return "Page " + n; },
    picturesInUse: function (used, all) { return used + " of " + all + " pictures in use"; },
    change: "Change",
    copyTo: "Copy to...",
    moveTo: "Move to...",
    remove: "Delete",
    undo: "Undo",
    copy: "Copy",
    paste: "Paste",
    selectAll: "Select all",
    copyKeys: "Ctrl+C",
    pasteKeys: "Ctrl+V",
    delKey: "Del",
    allKeys: "Ctrl+A",
    notRead: function (profile, device) {
      return "Could not read " + (profile ? "the game profile " + profile : device ? "a game profile" : "this profile") + (device ? " on " + device : "");
    },
    notDrawn: "Could not draw this button",
    notSaved: "Could not save",
    noReason: "The reason is unknown",
    needsAFix: "Could not save. Fix the problem on one of your buttons first.",
    dragging: "Drag a button to another spot, or onto a game profile to move it there. Hold Ctrl to copy.",
    changedOutside: "This profile was changed outside Commander since you opened it.",
    changedElsewhere: function (profile, device) { return profile + " on " + device + " was changed outside Commander in the meantime."; },
    goneElsewhere: function (device) { return "A game profile on " + device + " was removed or changed outside Commander in the meantime."; },
    tookPlace: function (now, was, device) {
      return (now || "Another game profile") + " took " + (was || "this profile") + "'s place on " + device + ".";
    },
    saveOrDiscardThere: function (now, whose) {
      return "Select Save to put your " + (whose ? whose + " " : "") + "changes in " + (now || "that game profile") + ", or Discard to throw them away.";
    },
    saveOrDiscard: "Select Save to keep your version, or Discard to load the outside changes.",
    saved: "Saved.",
    savingTo: function (device) { return "Saving to " + device; },
    newSteps: "Your changes are in effect now.",
    filesKept: function (files) {
      return "Commander doesn't keep comments in the files it saves. " + (files.length > 1 ? "Your originals are in " : "Your original is in ") + files.join(", ") + ".";
    },
    programsMoved: "Each program that was linked to a profile now has its own game profile in the sidebar.",
    labelLeft: function (device, whose, count) {
      return device + " can't show " + whose + (count > 1 ? " small labels under these buttons, so the labels were left out." : " small label under this button, so the label was left out.");
    },
    textCut: function (text, count) { return "The text didn't fit on " + (count > 1 ? count + " buttons" : "the button") + ", so it was shortened to " + quoted(text.replace(/\s+/g, " ")) + (count > 1 ? " on each of them." : "."); },
    lightLeft: function (where, light) { return (where || thatProfile) + " doesn't have the status light " + quoted(light) + ", so that step was left out."; },
    noRoom: function (how, count, result) {
      return failed(how, count) + (result.missing ? "These buttons don't fit there." : result.taken ? "The spot you chose is taken." : emptySpots("This page", result.room));
    },
    thatProfile: thatProfile,
    on: function (profile, device) { return profile + " on " + device; },
    sent: function (how, count, where, page) {
      return (how === "copy" ? "Copied " : "Moved ") + count + (count === 1 ? " button to " : " buttons to ") + where + (page ? ", page " + page : "") + ".";
    },
    deleted: function (count) { return "Deleted " + count + " buttons."; },
    holdsAgain: function (count) {
      return count > 1 ? "You have to hold these buttons again before they run, because they moved." : "You have to hold this button again before it runs, because it moved.";
    }
  };

  var shows = {
    heading: "What this button shows",
    nothing: "Nothing",
    none: "None",
    text: "Text",
    plugin: "Plugin",
    picture: "Picture",
    either: function (kinds) {
      return kinds.map(function (kind, i) { return i ? kind.toLowerCase() : kind; }).join(kinds.length > 2 ? ", " : " or ").replace(/, (?=[^,]*$)/, ", or ");
    },
    textOnButton: "Text on the button",
    choosePicture: "Choose picture",
    choosing: "Choosing",
    noFile: "Could not use this file",
    noDialog: "Could not open the file dialog",
    tooLong: "This text doesn't fit on the button. Shorten it.",
    textOff: "The text is off. You can turn it on under How this button looks.",
    runs: function (action) { return "Pressing this button runs " + action + "."; },
    holds: function (action, ms) { return "Holding this button for " + count(ms / 1000) + " s runs " + action + "."; },
    runsNothing: "Pressing this button does nothing.",
    keeps: function (n) { return "Pressing this button still runs your own " + (n > 1 ? "steps" : "step") + ". You can change " + (n > 1 ? "them" : "it") + " under What this button does."; }
  };

  var picture = {
    drag: "Drag the picture to choose what shows.",
    keys: "Use the arrow keys to move the picture.",
    zoom: "Zoom",
    fit: "Fit",
    fill: "Fill",
    reset: "Reset picture",
    on: "On the picture",
    larger: "Enlarge the buttons"
  };

  var looks = {
    heading: "How this button looks",
    icon: "Icon",
    moreIcons: "More icons...",
    fromFile: "From a file",
    noIcons: "Could not read the icons",
    iconSize: "Icon size",
    ownSize: "Reset size",
    color: "Icon color",
    textColor: "Text color",
    anyColor: "Any color",
    hue: "Hue",
    saturation: "Saturation",
    brightness: "Brightness",
    code: "Hex code",
    font: "Font",
    moreFonts: "More fonts...",
    noFont: "Could not use this font file.",
    size: "Text size",
    small: "Small",
    medium: "Medium",
    large: "Large",
    preview: "The button.",
    drag: "Drag the text to move it.",
    keys: "Use the arrow keys to move the text.",
    moveBack: "Reset position",
    asText: "Show text",
    frame: "Show frame",
    nothingLeft: "This button would be empty. Turn on the text, or choose an icon.",
    name: "Text before the value",
    after: "Text after the value",
    whole: "Text with the plugin's value",
    wholeHelp: "{value} is replaced by the plugin's value.",
    tooLong: "This text doesn't fit on the button. Shorten the text before or after the value.",
    fromPlugin: "From the plugin",
    paints: { blue: "Blue", orange: "Orange", green: "Green", red: "Red", purple: "Purple", yellow: "Yellow", white: "White", dark: "Dark" },
    fonts: ["Barlow Condensed SemiBold", "Orbitron", "Rajdhani SemiBold", "Share Tech Mono"]
  };

  var several = {
    how: "Hold Ctrl or Shift while you click to select several buttons.",
    drag: function (n) {
      return "Drag one of these buttons to move " + (n === 2 ? "both" : "all " + n) + ". Hold Ctrl while you drag to copy them.";
    },
    back: "Press Esc to select only one button.",
    selected: function (n) { return n + " buttons selected"; },
    shows: "What these buttons show",
    does: "What these buttons do",
    look: function (n) { return "How these " + n + " buttons look"; },
    mixed: "Mixed",
    steps: "Steps",
    selectOne: "Select one button to change this.",
    keepOwn: "Each button keeps its own text, icon, and steps.",
    onlyPictures: "Buttons that show only a picture have no color or font to change.",
    keepText: function (names) {
      return names.length > 1 ? names.length + " buttons keep their text, because they have nothing else to show." :
        names.length ? names[0] + " keeps its text, because it has nothing else to show." : "";
    },
    problem: function (name, message) { return name + ": " + message; }
  };

  var steps = {
    heading: "What this button does",
    kinds: {
      keys: { name: "Press keys", help: "Presses a key or a key combination, as if you typed it." },
      wait: { name: "Wait", help: "Waits this long before the next step." },
      run: { name: "Start a program", help: "Starts a program. Arguments are extra options for the program. You can leave them empty." },
      open: {
        name: "Open a website, file, or folder",
        help: "Opens a website in your browser, a file in its usual program, or a folder in File Explorer."
      },
      plugin: { name: "Plugin action", help: "" },
      game: { name: "Switch game profile", help: "Switches your devices to another game profile." },
      state: { name: "Turn a status light on or off", help: "" }
    },
    unknown: "A step Commander can't show",
    about: function (name) { return "About " + name; },
    openWebsite: "Open a website",
    openFile: "Open a file",
    openFolder: "Open a folder",
    add: "Add step",
    remove: function (n) { return "Remove step " + n; },
    up: function (n) { return "Move step " + n + " up"; },
    down: function (n) { return "Move step " + n + " down"; },
    keys: "Keys",
    program: "Program",
    arguments: "Arguments",
    target: "Website, file, or folder",
    browse: "Browse",
    browseFile: "Browse file",
    browseFolder: "Browse folder",
    time: "Time",
    milliseconds: function (n) { return n + " ms"; },
    unit: "ms",
    profile: "Profile",
    action: "Action",
    choice: "Option",
    addedWith: function (value) { return "Added because you chose " + value + "."; },
    light: "Status light",
    onButton: { open: "Open", light: "Light" }
  };

  var runs = {
    when: "When to run",
    press: "When you press it",
    after: "After you hold it",
    afterFor: function (ms) { return "After you hold it for " + count(ms / 1000) + " s"; },
    during: "While you hold it",
    duringHelp: "The keys stay down for as long as you hold the button.",
    howLong: "How long to hold"
  };

  var recording = {
    start: "Record keys",
    stop: "Stop",
    done: "Done",
    chord: "Press the keys for this step together, or add them from the list.",
    steps: "Recording. A pause between keys becomes a Wait step. Recording stops when you select Stop or don't press a key for 10 seconds.",
    pick: "Add a key from the list",
    skipped: function (names) { return "Commander can't press these keys, so they were skipped: " + names.join(", ") + "."; },
    windows: "Some keys can't be recorded because Windows uses them, such as Print Screen and shortcuts with the Windows key. Add those with Add step."
  };

  var checks = {
    noStep: "Add a step or choose a status light.",
    noStepHere: "Add at least one step.",
    noKeys: "Add the keys for this step.",
    wait: "Enter a wait of 1 to 60000 ms.",
    noProgram: "Enter the program to start, or browse for it.",
    noTarget: "Enter the website, file, or folder to open."
  };

  var popup = {
    cancel: "Cancel",
    back: "Back",
    next: "Next",
    save: "Save",
    saving: "Saving"
  };

  var menu = {
    own: "Commander",
    search: "Search",
    clear: "Clear search",
    all: "All groups",
    ownIcons: "Standard icons",
    values: "What you'd see now",
    presses: "When you press it",
    toChoose: "You choose",
    ask: "Choose what happens when you press the button.",
    actions: "What it can do",
    runs: "How it runs",
    example: "Example",
    noValue: "Nothing right now",
    notFound: function (words) { return "Nothing found for " + quoted(words) + "."; },
    notRunning: function (plugin, why) { return notRunning(plugin, why, ", so these are examples"); },
    off: function (plugin, why) { return notRunning(plugin, why, ""); },
    noPlugin: {
      values: function (id) { return "Commander can't find the plugin " + quoted(id) + ". Put its folder back, or choose another value."; },
      actions: function (id) { return "Commander can't find the plugin " + quoted(id) + ". Put its folder back, or choose another action."; }
    },
    notOffered: {
      values: function (plugin) { return plugin + " doesn't offer this value. Choose another one."; },
      actions: function (plugin) { return plugin + " doesn't offer this action. Choose another one."; }
    },
    noPlugins: "No plugins found. Each plugin has its own folder inside the plugins folder of your configuration folder.",
    noValues: "Your plugins have no values to show on a button.",
    noActions: "Your plugins have no actions.",
    valuesNotRead: function (plugin) { return "Could not read the values of " + plugin; },
    iconsNotRead: function (plugin) { return "Could not read the icons of " + plugin; }
  };

  var place = {
    copy: "Copy the button to",
    move: "Move the button to",
    device: "Device",
    profile: "Game profile",
    choose: "Choose a spot. If it already has a button, the two swap.",
    chooseEmpty: "Choose an empty spot.",
    withoutValue: function (device, hasName) {
      return device + " can't show plugin values, so the button " + (hasName ? "only shows the text before the value there." : "has no text there.");
    },
    noStep: {
      copy: "Could not copy the button. Add at least one step first.",
      move: "Could not move the button. Add at least one step first."
    },
    needsStep: function (device, count) {
      return device + " can't show plugin values, and " + (count > 1 ? "these buttons do nothing when you press them" : "this button does nothing when you press it") + ". Add a step first.";
    },
    changed: function (how, count) { return failed(how, count) + (count > 1 ? "One of them changed in the meantime." : "It changed in the meantime."); },
    severalTo: function (how, count) { return (how === "move" ? "Move " : "Copy ") + count + " buttons to"; },
    preview: function (swaps) { return "Choose " + (swaps ? "a" : "an empty") + " spot. The preview shows the result."; },
    values: function (device, count) {
      return device + " can't show plugin values, so " + (count > 1 ? "those buttons show only their name and icon." : "that button shows only its name and icon.");
    },
    stays: function (how, count) {
      var one = count === 1;
      return (one ? "One button only shows" : count + " buttons only show") + " a plugin value, so " +
        (how === "move" ? one ? "it stays where it is." : "they stay where they are." : one ? "it's left out." : "they're left out.");
    },
    stayed: function (device, count, how) {
      var one = count === 1;
      return device + " can't show plugin values, so " + (one ? "one button that only shows" : count + " buttons that only show") + " a value " +
        (how === "move" ? one ? "stayed where it was." : "stayed where they were." : one ? "was left out." : "were left out.");
    },
    tight: function (room, profile, hasPages) { return emptySpots(hasPages ? "This page" : profile, room) + another(hasPages); },
    stuck: function (hasPages) { return "These buttons don't fit anywhere else on this page." + another(hasPages); },
    refused: function (how, count, res, profile, hasPages) {
      var name = profile || thatProfile;
      return failed(how, count) + {
        full: "All spots in that game profile are taken.",
        room: hasPages ? name + " has no page with enough empty spots." : emptySpots(name, res.room),
        taken: "The spot you chose is taken.",
        step: count > 1 ? (res.name || "One of them") + " has no steps. Add at least one first." : "Add at least one step first.",
        file: res.says
      }[res.why];
    },
    full: {
      copy: "Could not copy the button. That game profile is full.",
      move: "Could not move the button. That game profile is full."
    }
  };

  var danger = {
    held: "Runs after you hold the button",
    rightAway: "Runs right away",
    ask: "Turn off holding for this button?",
    then: function (names) { return "One press then runs " + andList(names) + "."; },
    off: "Turn off holding",
    isOff: function (names) { return "One press runs " + andList(names) + ". Holding is off."; },
    notOff: "Could not turn off holding. You still have to hold the button."
  };

  window.CommanderButtonWords = {
    page: page, shows: shows, picture: picture, looks: looks, several: several, steps: steps, runs: runs, recording: recording,
    checks: checks, popup: popup, menu: menu, place: place, danger: danger
  };
})();
