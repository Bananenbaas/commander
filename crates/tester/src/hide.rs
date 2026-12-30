// SPDX-License-Identifier: GPL-2.0-or-later

use crate::text::{NAME_LEFT_OUT, PATH_LEFT_OUT};

const MOST_LETTERS: usize = 300;
const A_NAME: char = '\u{1}';
const A_PATH: char = '\u{2}';
const QUOTES: [char; 4] = ['"', '\u{201c}', '\u{201d}', '\u{201e}'];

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
    let mut kept = String::new();
    let mut rest = text;
    while let Some(at) = rest.find(QUOTES) {
        let (before, quoted) = rest.split_at(at);
        kept += before;
        let mut letters = quoted.chars();
        let quote = letters.next();
        let inside = letters.as_str();
        if inside.split(' ').next().is_some_and(is_a_path) {
            kept.push(A_PATH);
            rest = inside.split_once(QUOTES).map_or("", |(_, after)| after);
        } else {
            kept.extend(quote);
            rest = inside;
        }
    }
    kept += rest;
    without_words(&kept).replace(A_PATH, PATH_LEFT_OUT)
}

fn is_a_path(word: &str) -> bool {
    let word = word.to_lowercase();
    word.contains('\\') || word.contains("vid_") || word.contains("://") || {
        let letters: Vec<char> = word.chars().collect();
        let on_a_drive = |at: usize| match letters.get(at..at + 3) {
            Some([drive, ':', '/']) => {
                let before = at.checked_sub(1).and_then(|at| letters.get(at));
                drive.is_ascii_alphabetic() && !in_a_word(before.copied())
            }
            _ => false,
        };
        (0..letters.len()).any(on_a_drive)
    }
}

fn without_words(text: &str) -> String {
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
        for (typed, kept) in [
            ("C:/Users/someone/a.txt", "PATH"),
            ("d:/a.txt it was", "PATH it was"),
            ("(C:/Users/Jan/a.txt)", "PATH"),
            (
                r#"see "C:\Users\some one\my a.txt" for it"#,
                "see PATH for it",
            ),
            (r#"see "C:/Users/some one/a.txt", red"#, "see PATH, red"),
            (
                "see \u{201c}C:/some one/a b.txt\u{201d} now",
                "see PATH now",
            ),
            (r#"it is "D:\some one\a b"#, "it is PATH"),
            (
                r#"a "red one" and "C:/a b" and "blue""#,
                r#"a "red one" and PATH and "blue""#,
            ),
            (
                r#""red" and C:\a and "blue""#,
                r#""red" and PATH and "blue""#,
            ),
            (r#"it said "red" twice"#, r#"it said "red" twice"#),
            (r#"5" and "C:/a b""#, r#"5" and PATH"#),
            ("red/green", "red/green"),
            ("red: / green", "red: / green"),
            ("1:/2", "1:/2"),
            ("5\" from the left", "5\" from the left"),
        ] {
            assert_eq!(
                hidden(typed),
                kept.replace("PATH", PATH_LEFT_OUT),
                "{typed}"
            );
        }
    }

    #[test]
    fn a_path_in_quotation_marks_that_was_cut_is_left_out() {
        let long = format!(r#"it is "C:\some one\{}""#, "a ".repeat(200));
        assert_eq!(hidden(&long), format!("it is {PATH_LEFT_OUT}"));
    }

    #[test]
    fn signs_that_cannot_be_read_go_and_a_long_text_is_cut() {
        assert_eq!(hidden(" a\tb\u{7}\u{fffd}c\n"), "a bc");
        assert_eq!(hidden(&"x".repeat(400)).len(), 300);
    }
}
