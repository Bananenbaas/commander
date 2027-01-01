// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

use std::io::{BufRead, BufReader, Read, Write};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::time::Duration;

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
fn the_pretend_computer_can_be_told_what_happens() {
    let mut program = the_pretend_one(&["keyboard"]);
    let mut stdin = program.stdin.take().unwrap();
    let mut out = BufReader::new(program.stdout.take().unwrap());
    let mut until = |what: &str| loop {
        let mut line = String::new();
        assert_ne!(out.read_line(&mut line).unwrap(), 0, "no {what}");
        let line = lines(line.as_bytes()).remove(0);
        if line["event"] == what || line["data"]["state"] == what {
            return line;
        }
    };
    let used = r#""unit":"u1","gen":1,"within":2000,"args":{}}"#;
    let changed = r#"{"id":5,"call":"devices_changed","within":5000,"args":{}}"#;
    writeln!(stdin, "{HELLO}").unwrap();
    assert_eq!(until("found")["data"]["usb"], "1532:ff02");
    writeln!(stdin, r#"{{"id":4,"call":"use",{used}"#).unwrap();
    assert_eq!(until("ready")["data"]["firmware"], "1.3");
    writeln!(stdin, "pretend maker_software_starts\npretend later 2").unwrap();
    until("held");
    writeln!(stdin, "pretend maker_software_ends\npretend later 2").unwrap();
    until("ready");
    writeln!(stdin, "pretend plugged_in mouse\n{changed}").unwrap();
    assert_eq!(until("found")["data"]["usb"], "1532:ff01");
    writeln!(stdin, "pretend unplugged keyboard\n{changed}").unwrap();
    until("gone");
    drop(stdin);
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    let said = String::from_utf8(done.stderr).unwrap();
    let sent: Vec<&str> = said.lines().collect();
    assert_eq!(sent.len(), 2, "{said}");
    assert!(sent[0].starts_with("sent keyboard 00 00 ff 00 00 00 02 00 81 00"));
}

#[cfg(windows)]
#[test]
fn a_device_that_ends_the_program_is_named() {
    for (words, code) in [
        ("overflows keyboard", 0xc000_00fd_u32),
        ("panics_twice keyboard", 0xc000_0409),
        ("list_overflows keyboard", 0xc000_00fd),
    ] {
        let mut program = the_pretend_one(&["keyboard", "mouse"]);
        let mut stdin = program.stdin.take().unwrap();
        let mut out = BufReader::new(program.stdout.take().unwrap());
        writeln!(stdin, "{HELLO}").unwrap();
        let mut ready = [false; 2];
        while ready != [true; 2] {
            let mut line = String::new();
            assert_ne!(out.read_line(&mut line).unwrap(), 0, "it ended: {words}");
            let line = lines(line.as_bytes()).remove(0);
            let unit = line["unit"].as_str().unwrap_or_default();
            if line["event"] == "found" {
                let usb = if unit == "u2" {
                    "1532:ff02"
                } else {
                    "1532:ff01"
                };
                assert_eq!(line["data"]["usb"], usb);
                let id = if unit == "u2" { 11 } else { 10 };
                let of = format!(r#""unit":"{unit}","gen":{id},"within":2000,"args":{{}}"#);
                writeln!(stdin, r#"{{"id":{id},"call":"use",{of}}}"#).unwrap();
            }
            if line["data"]["state"] == "ready" {
                ready[usize::from(unit == "u2")] = true;
            }
        }
        let shows = |id: usize, unit: &str, r#gen: usize| {
            let args = format!(r#"{{"rev":{id},"parts":[{{"part":"lighting","zones":[]}}]}}"#);
            let of = format!(r#""unit":"{unit}","gen":{gen},"within":9000"#);
            format!(r#"{{"id":{id},"call":"apply",{of},"args":{args}}}"#)
        };
        for id in 20..40 {
            writeln!(stdin, "{}", shows(id, "u1", 10)).unwrap();
        }
        let list = r#"{"id":50,"call":"devices_changed","within":5000,"args":{}}"#;
        writeln!(stdin, "pretend {words}\n{}\n{list}", shows(40, "u2", 11)).unwrap();
        for id in 51..60 {
            let _ = writeln!(stdin, "{}", shows(id, "u1", 10));
        }
        let mut rest = Vec::new();
        out.read_to_end(&mut rest).unwrap();
        let done = program.wait_with_output().unwrap();
        assert_eq!(
            done.status.code().map(i32::cast_unsigned),
            Some(code),
            "{words}"
        );
        let said = String::from_utf8_lossy(&done.stderr);
        let mut said: Vec<&str> = said.lines().filter(|l| l.starts_with("fault ")).collect();
        said.dedup();
        assert_eq!(said, [format!("fault {code:08x} 1532:ff02")], "{words}");
    }
}

#[test]
fn the_pretend_controller_gets_lights_and_loses_them() {
    let mut program = the_pretend_one(&["controller", "keyboard"]);
    let mut stdin = program.stdin.take().unwrap();
    let mut out = BufReader::new(program.stdout.take().unwrap());
    let mut until = |what: &str, unit: &str| loop {
        let mut line = String::new();
        assert_ne!(out.read_line(&mut line).unwrap(), 0, "no {what} of {unit}");
        let line = lines(line.as_bytes()).remove(0);
        let is_it = line["event"] == what || line["data"]["state"] == what;
        if is_it && (line["unit"] == unit || line["data"]["usb"] == unit) {
            return line;
        }
    };
    let uses = |id: u8, unit: &Value| {
        format!(r#"{{"id":{id},"call":"use","unit":{unit},"gen":1,"within":2000,"args":{{}}}}"#)
    };
    let changed =
        |id: u8| format!(r#"{{"id":{id},"call":"devices_changed","within":5000,"args":{{}}}}"#);
    writeln!(
        stdin,
        "{}",
        HELLO.replace("[\"razer\"", "[\"razer\",\"nzxt\"")
    )
    .unwrap();
    let mut unit = until("found", "1e71:ff02")["unit"].clone();
    writeln!(stdin, "{}", uses(10, &unit)).unwrap();
    let ready = until("ready", unit.as_str().unwrap());
    let zones = |ready: &Value| ready["data"]["parts"][0]["zones"].to_string();
    assert_eq!(zones(&ready), r#"["channel-1","channel-2","channel-3"]"#);
    for (at, words, want) in [
        (
            0,
            "lights_connected 5",
            r#"["channel-1","channel-2","channel-3","channel-5"]"#,
        ),
        (1, "lights_disconnected 1 2 3 5", "[]"),
        (2, "lights_connected 2", r#"["channel-2"]"#),
    ] {
        writeln!(stdin, "pretend {words}\n{}", changed(20 + at)).unwrap();
        until("gone", unit.as_str().unwrap());
        writeln!(stdin, "pretend later 2\n{}", changed(30 + at)).unwrap();
        unit = until("found", "1e71:ff02")["unit"].clone();
        writeln!(stdin, "{}", uses(40 + at, &unit)).unwrap();
        assert_eq!(zones(&until("ready", unit.as_str().unwrap())), want);
    }
    writeln!(
        stdin,
        "pretend maker_software_starts controller\npretend later 2"
    )
    .unwrap();
    let held = until("held", unit.as_str().unwrap());
    assert_eq!(held["data"]["reasons"][0]["name"], "NZXT CAM");
    writeln!(
        stdin,
        "pretend maker_software_ends controller\npretend later 2"
    )
    .unwrap();
    until("ready", unit.as_str().unwrap());
    drop(stdin);
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    let said = String::from_utf8(done.stderr).unwrap();
    assert!(
        said.lines()
            .all(|line| line.starts_with("sent controller ")),
        "{said}"
    );
}

#[test]
#[allow(clippy::disallowed_methods)]
fn the_pretend_computer_follows_a_file() {
    let name = format!("commander-pretend-{}.txt", std::process::id());
    let file = std::env::temp_dir().join(name);
    std::fs::write(&file, "plugged_in mouse\r\nrain\r\nunplugged mou").unwrap();
    let mut program = the_pretend_one(&["keyboard", "--follow", file.to_str().unwrap()]);
    let mut stdin = program.stdin.take().unwrap();
    let mut out = BufReader::new(program.stdout.take().unwrap());
    let mut until = |what: &str| loop {
        let mut line = String::new();
        assert_ne!(out.read_line(&mut line).unwrap(), 0, "no {what}");
        let line = lines(line.as_bytes()).remove(0);
        if line["event"] == what {
            return line["data"]["usb"].clone();
        }
    };
    let changed = r#""call":"devices_changed","within":5000,"args":{}}"#;
    std::thread::sleep(Duration::from_secs(1));
    writeln!(stdin, "{HELLO}").unwrap();
    writeln!(stdin, r#"{{"id":4,{changed}"#).unwrap();
    let mut found = [until("found"), until("found")].map(|usb| usb.to_string());
    found.sort();
    assert_eq!(found, [r#""1532:ff01""#, r#""1532:ff02""#]);
    let mut more = std::fs::OpenOptions::new()
        .append(true)
        .open(&file)
        .unwrap();
    more.write_all(b"se\n").unwrap();
    std::thread::sleep(Duration::from_secs(1));
    writeln!(stdin, r#"{{"id":5,{changed}"#).unwrap();
    until("gone");
    drop(stdin);
    let done = program.wait_with_output().unwrap();
    assert!(done.status.success());
    let said = String::from_utf8(done.stderr).unwrap();
    assert_eq!(said.trim(), "nothing is called rain");
    std::fs::remove_file(&file).unwrap();
}

#[test]
fn a_word_that_the_pretend_computer_does_not_know_ends_it() {
    for words in [
        "pretend rain",
        "pretend unplugged toaster",
        "pretend later",
        "pretend lights_connected 7",
        "pretend lights_connected 0",
        "pretend lights_connected",
        "pretend maker_software_starts toaster",
    ] {
        let mut program = the_pretend_one(&[]);
        let mut stdin = program.stdin.take().unwrap();
        writeln!(stdin, "{words}").unwrap();
        drop(stdin);
        let done = program.wait_with_output().unwrap();
        assert!(!done.status.success(), "{words}");
        assert!(done.stdout.is_empty());
    }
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
