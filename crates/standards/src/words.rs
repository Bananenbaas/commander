// SPDX-License-Identifier: GPL-2.0-or-later

fn in_a_name(c: char) -> bool {
    c.is_alphanumeric() || c == '_'
}

pub fn squeezed(text: &str) -> String {
    let mut out = String::new();
    let mut gap = false;
    for c in text.chars() {
        if c.is_whitespace() {
            gap = true;
            continue;
        }
        if gap && in_a_name(c) && out.ends_with(in_a_name) {
            out.push(' ');
        }
        gap = false;
        out.push(c);
    }
    out
}

fn after<'a>(code: &'a str, word: &'a str) -> impl Iterator<Item = &'a str> {
    let starts = code.match_indices(word);
    let whole = starts.filter(|(at, _)| !code[..*at].ends_with(in_a_name));
    whole.map(|(at, _)| &code[at + word.len()..])
}

pub fn has(code: &str, word: &str) -> bool {
    let open = word.ends_with(in_a_name);
    after(code, word).any(|rest| !open || !rest.starts_with(in_a_name))
}

pub fn grouped(code: &str, of: &str) -> Vec<String> {
    let start = format!("{of}::{{");
    let mut names = Vec::new();
    for group in after(code, &start) {
        let mut depth = 0;
        let mut first = true;
        for (at, c) in group.char_indices() {
            if first && depth == 0 {
                let name = group[at..].split(|c| !in_a_name(c)).next();
                names.extend(name.map(str::to_string));
                first = false;
            }
            match c {
                '{' => depth += 1,
                '}' if depth == 0 => break,
                '}' => depth -= 1,
                ',' if depth == 0 => first = true,
                _ => {}
            }
        }
    }
    names
}

pub fn makes_checks(code: &str) -> bool {
    let is_made = |rest: &str| {
        let named = rest.strip_prefix("::<").and_then(|rest| {
            let mut depth = 1;
            let end = rest.find(|c| {
                depth += i32::from(c == '<') - i32::from(c == '>');
                depth == 0
            })?;
            rest.get(end + 1..)
        });
        named.unwrap_or(rest).starts_with("::new")
    };
    after(code, "Checks").any(is_made) || has(code, "Checks as ")
}

pub fn unlocks(code: &str) -> bool {
    let with_a_firmware = |(at, word): (usize, &str)| !code[at + word.len()..].starts_with(')');
    code.contains("::unlock") || code.match_indices(".unlock(").any(with_a_firmware)
}

pub fn brings_in(code: &str, name: &str) -> bool {
    let uses = code.split(';').filter_map(|part| part.rsplit_once("use "));
    uses.map(|(_, what)| what).any(|what| has(what, name))
}

pub fn of_the_tests(code: &str) -> &str {
    let module = "#[cfg(test)]mod ";
    let inline = code.match_indices(module).find(|(at, _)| {
        let name = &code[at + module.len()..];
        name.trim_start_matches(in_a_name).starts_with('{')
    });
    let start = [inline.map(|(at, _)| at), code.find("#[test]")];
    let start = start.into_iter().flatten().min();
    start.map_or("", |start| &code[start..])
}

#[test]
fn only_a_gap_between_two_names_is_kept() {
    assert_eq!(
        squeezed("use  std ::\n    { fs , io } ;\nimpl Gate\n for X"),
        "use std::{fs,io};impl Gate for X"
    );
}

#[test]
fn the_names_of_a_group_are_those_of_its_first_level() {
    let names = grouped(
        "use std::{io::{self,fs},mem,net::A,};use mystd::{fs};",
        "std",
    );
    assert_eq!(names, ["io", "mem", "net", ""]);
}
