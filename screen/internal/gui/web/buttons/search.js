/* SPDX-License-Identifier: GPL-2.0-or-later */
"use strict";

(function () {
  var WHOLE_NAME = 0;
  var IN_NAME = 1;
  var IN_CHOICE_OR_EXAMPLE = 2;
  var IN_GROUP = 3;
  var known = new WeakMap();

  function plain(text) {
    return String(text || "").normalize("NFD").replace(/\p{M}+/gu, "").toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ").trim();
  }

  function wordsOf(text) {
    return plain(text).split(" ").filter(Boolean);
  }

  function stem(word) {
    return word.length > 3 && /[^s]s$/.test(word) ? word.slice(0, -1) : word;
  }

  function matches(word, asked) {
    return word === asked.word || stem(word) === asked.stem || (asked.start && (word.startsWith(asked.word) || word.startsWith(asked.stem)));
  }

  function has(words, asked) {
    return words.some(function (word) {
      return matches(word, asked);
    });
  }

  function hasAll(words, all) {
    return all.every(function (asked) {
      return has(words, asked);
    });
  }

  function readable(line) {
    if (!known.has(line)) {
      var name = wordsOf(line.name);
      var choices = line.choices.map(function (one) {
        return wordsOf(one.choice);
      });
      known.set(line, {
        name: name, whole: name.join(" "), choices: choices,
        ends: name.map(function (_, i) {
          return name.slice(i).join("");
        }),
        more: name.concat.apply(name, line.example.map(wordsOf).concat(line.choices.map(function (one) {
          return wordsOf(one.name);
        }))),
        around: name.concat(wordsOf(line.group), wordsOf(line.source))
      });
    }
    return known.get(line);
  }

  function score(line, asked, whole) {
    var read = readable(line);
    var joined = whole.replace(/ /g, "");
    if (read.whole === whole) {
      return { line: line, choice: null, score: WHOLE_NAME };
    }
    if (hasAll(read.name, asked) || read.ends.some(function (end) {
      return end.startsWith(joined);
    })) {
      return { line: line, choice: null, score: IN_NAME };
    }
    var at = read.choices.findIndex(function (words) {
      return hasAll(read.name.concat(words), asked) && asked.some(function (one) {
        return has(words, one) && !has(read.name, one);
      });
    });
    if (at >= 0 || hasAll(read.more, asked)) {
      return { line: line, choice: line.choices[at] || null, score: IN_CHOICE_OR_EXAMPLE };
    }
    return hasAll(read.around, asked) ? { line: line, choice: null, score: IN_GROUP } : null;
  }

  function find(lines, text) {
    var whole = plain(text);
    var list = wordsOf(text);
    function look(everyStart) {
      var asked = list.map(function (word, i) {
        return { word: word, stem: stem(word), start: everyStart || i === list.length - 1 };
      });
      return {
        words: asked,
        hits: lines.map(function (line) {
          return score(line, asked, whole);
        }).filter(Boolean).sort(function (a, b) {
          return a.score - b.score;
        })
      };
    }
    if (!list.length) {
      return { words: [], hits: [] };
    }
    var found = look(false);
    return found.hits.length ? found : look(true);
  }

  function best(found, text) {
    var whole = plain(text);
    var closer = found.hits.some(function (hit) {
      return hit.score < IN_GROUP;
    });
    return found.hits.filter(function (hit) {
      return !closer || hit.score < IN_GROUP || plain(hit.line.group) === whole;
    });
  }

  function parts(text, words) {
    return String(text).split(/([\p{L}\p{N}\p{M}]+)/u).filter(Boolean).reduce(function (out, part) {
      var hit = wordsOf(part).some(function (word) {
        return words.some(function (asked) {
          return matches(word, asked);
        });
      });
      var last = out[out.length - 1];
      if (last && last.hit === hit) {
        last.text += part;
      } else {
        out.push({ text: part, hit: hit });
      }
      return out;
    }, []);
  }

  function hasIn(text, words) {
    return hasAll(wordsOf(text), words);
  }

  window.CommanderOfferSearch = {
    find: find, best: best, parts: parts, hasIn: hasIn, IN_CHOICE_OR_EXAMPLE: IN_CHOICE_OR_EXAMPLE, IN_GROUP: IN_GROUP
  };
})();
