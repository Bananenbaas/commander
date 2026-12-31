// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

use std::io::{BufRead, BufReader, Read, Write};
use std::process::{Child, Command, Stdio};

use serde_json::Value;

const HELLO: &str = r#"{"id":1,"call":"hello","within":15000,"args":{"protocol":1,"log":"debug","families":["razer"]}}"#;
const PING: &str = r#"{"id":3,"call":"ping","within":1000,"args":{}}"#;
const STOP: &str = r#"{"id":2,"call":"stop","within":1000,"args":{"why":"quit"}}"#;

#[allow(clippy::disallowed_methods)]
fn start(args: &[&str]) -> Child {
    Command::new(env!("CARGO_BIN_EXE_commander-devices"))
        .args(args)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap()
}

fn lines(bytes: &[u8]) -> Vec<Value> {
    let text = std::str::from_utf8(bytes).unwrap();
    assert!(text.is_empty() || text.ends_with('\n'));
    let read = |line: &str| {
        wire::read(line.as_bytes(), wire::Side::Rust).unwrap();
        serde_json::from_str(line).unwrap()
    };
    text.lines().map(read).collect()
}

#[test]
fn it_starts_answers_and_stops_with_nothing_but_messages_on_stdout() {
    let mut program = start(&[]);
    let mut stdin = program.stdin.take().unwrap();
    writeln!(stdin, "{HELLO}\nnonsense\n{STOP}").unwrap();
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    let heard = lines(&done.stdout);
    assert_eq!(heard.len(), 3);
    let by = |key: &str, value: Value| heard.iter().any(|line| line[key] == value);
    assert!(by("id", 1.into()) && by("id", 2.into()));
    assert!(done.stderr.is_empty());
}

#[test]
fn it_ends_when_stdin_closes() {
    let mut program = start(&[]);
    drop(program.stdin.take());
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    assert!(done.stdout.is_empty());
}

#[test]
fn it_ends_when_nobody_reads_anymore() {
    let mut program = start(&[]);
    drop(program.stdout.take());
    let mut stdin = program.stdin.take().unwrap();
    writeln!(stdin, "{HELLO}").unwrap();
    assert!(!program.wait().unwrap().success());
    let mut said = String::new();
    program
        .stderr
        .take()
        .unwrap()
        .read_to_string(&mut said)
        .unwrap();
    assert!(!said.is_empty());
}

#[test]
fn another_argument_is_refused_and_not_on_stdout() {
    for args in [&["--help"][..], &["--echo", "more"]] {
        let done = start(args).wait_with_output().unwrap();
        assert!(!done.status.success());
        assert!(done.stdout.is_empty());
        assert!(!done.stderr.is_empty());
    }
}

#[test]
fn echo_is_a_switch_of_the_program_itself() {
    let mut program = start(&["--echo"]);
    let mut stdin = program.stdin.take().unwrap();
    let mut out = BufReader::new(program.stdout.take().unwrap());
    let mut next = || {
        let mut line = String::new();
        out.read_line(&mut line).unwrap();
        lines(line.as_bytes()).remove(0)
    };
    writeln!(stdin, "{HELLO}").unwrap();
    assert!(next()["result"].is_object());
    writeln!(stdin, "{PING}").unwrap();
    assert!([next(), next()].iter().any(|line| line["event"] == "press"));
    drop(stdin);
    assert!(program.wait().unwrap().success());
}
