// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

use std::io::{BufRead, BufReader, Read, Write};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};

use serde_json::Value;

const HELLO: &str = r#"{"id":1,"call":"hello","within":15000,"args":{"protocol":1,"log":"debug","families":["razer"]}}"#;
const PING: &str = r#"{"id":3,"call":"ping","within":1000,"args":{}}"#;
const STOP: &str = r#"{"id":2,"call":"stop","within":1000,"args":{"why":"quit"}}"#;
const REAL: &str = env!("CARGO_BIN_EXE_commander-devices");

#[allow(clippy::disallowed_methods)]
fn start(program: &Path, args: &[&str]) -> Child {
    Command::new(program)
        .args(args)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap()
}

fn the_real_one_which_never_gets_a_hello(lines: &str, args: &[&str]) -> Child {
    assert!(!lines.contains("hello"), "it would look for real devices");
    let mut program = start(Path::new(REAL), args);
    let mut stdin = program.stdin.take().unwrap();
    let _ = stdin.write_all(lines.as_bytes());
    program
}

fn the_pretend_one(args: &[&str]) -> Child {
    let real = Path::new(REAL);
    let name = format!("pretend{}", std::env::consts::EXE_SUFFIX);
    let path: PathBuf = real.with_file_name("examples").join(name);
    assert!(
        path.exists(),
        "build it with: cargo build --example pretend"
    );
    start(&path, args)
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
fn the_real_program_answers_and_stops_with_nothing_but_messages_on_stdout() {
    let program = the_real_one_which_never_gets_a_hello(&format!("nonsense\n{STOP}\n"), &[]);
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    let heard = lines(&done.stdout);
    assert_eq!(heard.len(), 2);
    assert!(heard[0]["error"].is_object());
    assert_eq!(heard[1]["id"], 2);
    assert!(done.stderr.is_empty());
}

#[test]
fn the_real_program_ends_when_stdin_closes() {
    let done = the_real_one_which_never_gets_a_hello("", &[]);
    let done = done.wait_with_output().unwrap();
    assert!(done.status.success());
    assert!(done.stdout.is_empty());
}

#[test]
fn the_real_program_refuses_another_argument_and_not_on_stdout() {
    for args in [&["--help"][..], &["--echo", "more"], &["--pretend"]] {
        let done = the_real_one_which_never_gets_a_hello("", args);
        let done = done.wait_with_output().unwrap();
        assert!(!done.status.success());
        assert!(done.stdout.is_empty());
        assert!(!done.stderr.is_empty());
    }
}

#[test]
fn a_program_says_hello_and_stops() {
    let mut program = the_pretend_one(&[]);
    let mut stdin = program.stdin.take().unwrap();
    writeln!(stdin, "{HELLO}\n{STOP}").unwrap();
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    let heard = lines(&done.stdout);
    let by = |key: &str, value: Value| heard.iter().any(|line| line[key] == value);
    assert!(by("id", 1.into()) && by("id", 2.into()));
    assert!(done.stderr.is_empty());
}

#[test]
fn it_ends_when_nobody_reads_anymore() {
    let mut program = the_pretend_one(&[]);
    drop(program.stdout.take());
    let mut stdin = program.stdin.take().unwrap();
    writeln!(stdin, "{HELLO}").unwrap();
    assert!(!program.wait().unwrap().success());
    let mut said = String::new();
    let mut stderr = program.stderr.take().unwrap();
    stderr.read_to_string(&mut said).unwrap();
    assert!(!said.is_empty());
}

#[test]
fn an_echo_gives_a_press_for_each_ping() {
    let mut program = the_pretend_one(&["--echo"]);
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
