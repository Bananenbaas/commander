// SPDX-License-Identifier: GPL-2.0-or-later

use crate::text::{NAME_LEFT_OUT, PATH_LEFT_OUT};

const MOST_LETTERS: usize = 300;
const A_NAME: char = '\u{1}';

pub(crate) fn typed(text: &str, names: &[String]) -> String {
    let readable = text.chars().map(|c| if c == '\t' { ' ' } else { c });
    let readable: String = readable
        .filter(|c| !c.is_control() && *c != char::REPLACEMENT_CHARACTER)
        .collect();
    let short: String = readable.trim().chars().take(MOST_LETTERS).collect();
    let hidden = without_paths(&without_names(&short, names));
    hidden.replace(A_NAME, NAME_LEFT_OUT)
}

fn without_names(text: &str, names: &[String]) -> String {
    let mut names: Vec<Vec<char>> = names.iter().map(|name| lower(name.trim())).collect();
    names.retain(|name| !name.is_empty());
    names.sort_by_key(|name| std::cmp::Reverse(name.len()));
    let mut left: Vec<char> = text.chars().collect();
    let mut kept = String::new();
    let mut before = None;
    while let Some(&next) = left.first() {
        let found = names.iter().find(|name| {
            let after = left.get(name.len()).copied();
            starts_with(&left, name) && !in_a_word(before) && !in_a_word(after)
        });
        let length = found.map_or(1, Vec::len);
        match found {
            Some(_) => kept.push(A_NAME),
            None => kept.push(next),
        }
        before = left.drain(..length).next_back();
    }
    kept
}

fn lower(text: &str) -> Vec<char> {
    text.chars().map(lowest).collect()
}

fn lowest(letter: char) -> char {
    letter.to_lowercase().next().unwrap_or(letter)
}

fn starts_with(text: &[char], name: &[char]) -> bool {
    text.len() >= name.len() && text.iter().zip(name).all(|(a, b)| lowest(*a) == *b)
}

fn in_a_word(letter: Option<char>) -> bool {
    letter.is_some_and(char::is_alphanumeric)
}

fn without_paths(text: &str) -> String {
    let is_a_path = |word: &str| {
        let word = word.to_lowercase();
        word.contains('\\') || word.contains("vid_") || word.contains("://")
    };
    let words = text.split(' ');
    let kept = words.map(|word| if is_a_path(word) { PATH_LEFT_OUT } else { word });
    kept.collect::<Vec<_>>().join(" ")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn hidden(text: &str) -> String {
        let names = ["Jan".to_string(), "Jan de Boer".into(), String::new()];
        typed(text, &names)
    }

    #[test]
    fn a_name_is_left_out_as_a_whole_word_only() {
        for (typed, kept) in [
            ("JAN saw red", "(name left out) saw red"),
            ("saw jan, red", "saw (name left out), red"),
            ("jan de boer saw it", "(name left out) saw it"),
            ("January, janus and trojan", "January, janus and trojan"),
            ("jan jan", "(name left out) (name left out)"),
            ("nothing", "nothing"),
            ("", ""),
        ] {
            assert_eq!(hidden(typed), kept);
        }
    }

    #[test]
    fn a_path_is_left_out() {
        for typed in [
            r"\\?\hid#vid_1532&pid_0287#8",
            r"C:\Users\someone\a.txt",
            r"C:\Users\Jan de Boer\a.txt",
            "hid#VID_1532",
            "file:///home/someone",
        ] {
            assert_eq!(hidden(typed), PATH_LEFT_OUT);
        }
        assert_eq!(hidden("red/green"), "red/green");
    }

    #[test]
    fn signs_that_cannot_be_read_go_and_a_long_text_is_cut() {
        assert_eq!(hidden(" a\tb\u{7}\u{fffd}c\n"), "a bc");
        assert_eq!(hidden(&"x".repeat(400)).len(), 300);
    }
}
