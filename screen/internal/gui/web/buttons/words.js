/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  function quoted(name) {
    return "\"" + name + "\"";
  }

  function andList(names) {
    return names.length < 2 ? names.join("") : names.slice(0, -1).join(", ") + " and " + names[names.length - 1];
  }

  function inSettings(hasStopped) {
    return (hasStopped ? "See why" : "Switch it on") + " in Settings, under Plugins.";
  }

  function count(n) {
    return String(Math.round(n * 100) / 100);
  }

  var page = {
    buttons: "Buttons",
    buttonsOn: function (n) { return "Buttons on page " + n; },
    place: function (row, column) { return "Row " + row + ", place " + column; },
    empty: "empty",
    noTitle: "button without a title",
    page: "Page",
    pages: "Pages",
    pageNumber: function (n) { return "Page " + n; },
    picturesInUse: function (used, all) { return used + " of " + all + " pictures in use"; },
    change: "Change",
    copyTo: "Copy to...",
    moveTo: "Move to...",
    remove: "Delete",
    notRead: "Could not read this profile",
    notDrawn: "Could not draw this button",
    notSaved: "Could not save",
    noReason: "Commander did not say why",
    needsAFix: "Could not save. A button needs a fix.",
    dragging: "Drag a button to another place, or onto a game profile to move it there. Hold Ctrl to copy.",
    changedOutside: "This profile was changed outside Commander since you opened it.",
    changedElsewhere: function (profile, device) { return profile + " on " + device + " was changed outside Commander in the meantime."; },
    anotherProfile: "Another game profile",
    saveOrDiscard: "Save to replace that change, or Discard to load it.",
    saved: "Saved.",
    savingTo: function (device) { return "Saving to " + device; },
    newSteps: "Commander uses the new steps now.",
    filesKept: function (files) {
      return "Commander doesn't keep comments, so it copied your original file to " + files.join(", ") + " first.";
    },
    programsMoved: "Programs that switch profiles are now game profiles in the sidebar.",
    labelLeft: function (from, to) { return from + " label is not shown on " + to + "."; },
    lightLeft: function (where, light) { return (where || "That game profile") + " doesn't have the status light " + quoted(light) + ", so that step was left out."; },
    textShortened: "The text didn't fit on the button there, so it was shortened.",
    holdsAgain: "Holding is on again, because the button moved."
  };

  var shows = {
    heading: "What this button shows",
    nothing: "Nothing",
    none: "None",
    text: "Text",
    plugin: "Plugin",
    picture: "Picture",
    textOnButton: "Text on the button",
    choosePicture: "Choose picture",
    choosing: "Choosing",
    noFile: "Could not use this file",
    noDialog: "Could not open the file dialog",
    tooLong: "This text doesn't fit on the button. Shorten it.",
    alsoRuns: function (action) { return "Pressing this button also runs " + action + "."; },
    stillRuns: function (action) { return "Pressing this button still runs " + action + ". You can change that under What this button does."; }
  };

  var picture = {
    drag: "Drag the picture to choose what shows.",
    keys: "Use the arrow keys to move the picture.",
    zoom: "Zoom",
    fit: "Fit",
    fill: "Fill",
    reset: "Reset picture",
    on: "On the picture",
    larger: "Larger view of the buttons"
  };

  var looks = {
    heading: "How it looks",
    icon: "Icon",
    moreIcons: "More icons...",
    fromFile: "From a file",
    noIcons: "Could not read the icons",
    color: "Color",
    anyColor: "Any color",
    hue: "Hue",
    saturation: "Saturation",
    brightness: "Brightness",
    font: "Font",
    moreFonts: "More fonts...",
    noFont: "Could not use this font file.",
    size: "Title size",
    small: "Small",
    medium: "Medium",
    large: "Large",
    preview: "The button.",
    drag: "Drag the text to move it.",
    keys: "Use the arrow keys to move the text.",
    moveBack: "Move the text back",
    name: "Name",
    after: "Text after the value",
    whole: "Text with the plugin's value",
    wholeHelp: "{value} is replaced by the plugin's value.",
    tooLong: "This text doesn't fit on the button. Shorten the name or the text after the value.",
    fromPlugin: "From the plugin",
    paints: { blue: "Blue", orange: "Orange", green: "Green", red: "Red", purple: "Purple", yellow: "Yellow", white: "White", dark: "Dark" },
    fonts: ["Barlow Condensed SemiBold", "Orbitron", "Rajdhani SemiBold", "Share Tech Mono"]
  };

  var steps = {
    heading: "What this button does",
    kinds: {
      keys: { name: "Press keys", help: "Presses a key or a key combination, as if you typed it." },
      wait: { name: "Wait", help: "Waits this long before the next step." },
      run: { name: "Start a program", help: "Starts a program. Arguments are options the program takes, and can stay empty." },
      open: {
        name: "Open a website, file or folder",
        help: "Opens a web address, a file or a folder the way Windows does: in your browser, in the program for that file, or in Explorer."
      },
      plugin: { name: "Plugin action", help: "" },
      game: { name: "Switch game profile", help: "Makes another game profile the active one on every device." },
      state: { name: "Switch a status light", help: "" }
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
    target: "Website, file or folder",
    website: "Website",
    file: "File",
    folder: "Folder",
    browse: "Browse",
    browseFile: "Browse file",
    browseFolder: "Browse folder",
    time: "Time",
    milliseconds: function (n) { return n + " ms"; },
    unit: "ms",
    profile: "Profile",
    action: "Action",
    choice: "What it does",
    addedWith: function (value) { return "Added with " + value + "."; },
    light: "Status light",
    onButton: { open: "Open", light: "Light" }
  };

  var runs = {
    label: "Runs",
    when: "When the button runs",
    press: "When you press",
    after: "After you hold",
    afterFor: function (ms) { return "After you hold for " + count(ms / 1000) + " s"; },
    during: "While you hold",
    duringHelp: "The keys stay down until you let go.",
    howLong: "How long to hold"
  };

  var recording = {
    start: "Record keys",
    stop: "Stop",
    done: "Done",
    chord: "Press the keys for this step together, or add them from the list.",
    steps: "Recording. A pause between keys becomes a Wait step. It stops when you select Stop or don't press a key for 10 seconds.",
    pick: "Add a key from the list",
    skipped: function (names) { return "Commander can't press these keys, so they were skipped: " + names.join(", ") + "."; },
    windows: "Windows keeps some keys for itself, such as the Windows key combinations and Print Screen; add those with Add step."
  };

  var checks = {
    noStep: "Add at least one step, or pick a status light.",
    noStepHere: "Add at least one step.",
    noKeys: "Pick the keys for this step.",
    wait: "A wait is 1 to 60000 ms.",
    noProgram: "Type the program to start.",
    noTarget: "Type the website, file or folder to open."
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
    values: "What you'd see now",
    actions: "What it can do",
    runs: "How it runs",
    example: "Example",
    noValue: "Nothing right now",
    notFound: function (words) { return "Nothing found for " + quoted(words) + "."; },
    notRunning: function (plugin, hasStopped) { return plugin + " isn't running, so you see examples. " + inSettings(hasStopped); },
    off: function (plugin, hasStopped) { return plugin + " isn't running. " + inSettings(hasStopped); },
    noPlugin: {
      values: function (id) { return "Commander can't find the plugin " + quoted(id) + ". Put its folder back, or choose another value."; },
      actions: function (id) { return "Commander can't find the plugin " + quoted(id) + ". Put its folder back, or choose another action."; }
    },
    notOffered: {
      values: function (plugin) { return plugin + " doesn't offer this value. Choose another one."; },
      actions: function (plugin) { return plugin + " doesn't offer this action. Choose another one."; }
    },
    noPlugins: "No plugins found. A plugin is a folder in plugins\\ in the configuration folder.",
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
    choose: "Choose a place. If it's taken, the two buttons swap places.",
    chooseEmpty: "Choose an empty place.",
    withoutValue: function (device, hasName) {
      return device + " can't show plugin values, so the button " + (hasName ? "shows only the name there." : "has no text there.");
    },
    needsStep: function (device) { return device + " can't show plugin values, and this button does nothing when you press it. Add a step first."; },
    changed: {
      copy: "Could not copy the button. It changed in the meantime.",
      move: "Could not move the button. It changed in the meantime."
    },
    full: {
      copy: "Could not copy the button. All places of that game profile are taken.",
      move: "Could not move the button. All places of that game profile are taken."
    }
  };

  var danger = {
    held: "Runs after you hold",
    rightAway: "Runs right away",
    ask: "Switch off holding for this button?",
    then: function (names) { return "One press then runs " + andList(names) + "."; },
    off: "Switch off holding",
    isOff: function (names) { return "One press runs " + andList(names) + ". Holding is off."; },
    notOff: "Could not switch off holding. The button still runs after you hold."
  };

  window.CommanderButtonWords = {
    page: page, shows: shows, picture: picture, looks: looks, steps: steps, runs: runs, recording: recording,
    checks: checks, popup: popup, menu: menu, place: place, danger: danger
  };
})();