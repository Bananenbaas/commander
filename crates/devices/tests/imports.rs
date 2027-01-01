// SPDX-License-Identifier: GPL-2.0-or-later

#![cfg(windows)]
#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

use std::fs;

const LIBRARIES: &[&str] = &[
    "advapi32.dll",
    "api-ms-win-core-synch-l1-2-0.dll",
    "api-ms-win-crt-",
    "bcryptprimitives.dll",
    "kernel32.dll",
    "msvcrt.dll",
    "ntdll.dll",
    "vcruntime140",
];
const NEVER: &[&str] = &[
    "CopyFile",
    "CreateDirectory",
    "CreateHardLink",
    "CreateProcess",
    "CreateSymbolicLink",
    "DeleteFile",
    "MoveFile",
    "NtCreateFile",
    "RemoveDirectory",
    "ReplaceFile",
    "SendInput",
    "SetFileAttributes",
    "WinExec",
    "WriteFileEx",
];
const FUNCTIONS: &str = include_str!("imports.txt");

#[derive(Debug, Eq, PartialEq)]
struct Import {
    library: String,
    function: String,
}

struct Image(Vec<u8>);

impl Image {
    fn number<const N: usize>(&self, at: usize) -> usize {
        let bytes = self.0[at..at + N].iter().rev();
        bytes.fold(0, |all, byte| all << 8 | usize::from(*byte))
    }

    fn text(&self, at: usize) -> String {
        let bytes = self.0[at..].iter().take_while(|byte| **byte != 0);
        bytes.map(|byte| char::from(*byte)).collect()
    }

    fn header(&self) -> usize {
        let at = self.number::<4>(0x3c);
        assert_eq!(self.0[at..at + 4], *b"PE\0\0");
        assert_eq!(self.number::<2>(at + 24), 0x20b, "not a 64-bit program");
        at
    }

    fn place(&self, address: usize) -> usize {
        let header = self.header();
        let sections = header + 24 + self.number::<2>(header + 20);
        let mut all = (0..self.number::<2>(header + 6)).map(|i| sections + 40 * i);
        let holds = |section: &usize| {
            let start = self.number::<4>(section + 12);
            (start..start + self.number::<4>(section + 16)).contains(&address)
        };
        let section = all.find(holds).unwrap();
        address - self.number::<4>(section + 12) + self.number::<4>(section + 20)
    }

    fn imports(&self) -> Vec<Import> {
        let directories = self.header() + 24 + 112;
        assert_eq!(self.number::<4>(directories + 13 * 8), 0, "delayed imports");
        let mut library_at = self.place(self.number::<4>(directories + 8));
        let mut found = Vec::new();
        while self.number::<4>(library_at + 12) != 0 {
            let library = self.text(self.place(self.number::<4>(library_at + 12)));
            let mut name_at = self.place(self.number::<4>(library_at));
            while self.number::<8>(name_at) != 0 {
                let name = self.number::<8>(name_at);
                let function = if name >> 63 == 1 {
                    format!("number {}", name & 0xffff)
                } else {
                    self.text(self.place(name) + 2)
                };
                found.push(Import {
                    library: library.to_lowercase(),
                    function,
                });
                name_at += 8;
            }
            library_at += 20;
        }
        found
    }
}

fn problems(imports: &[Import], every_function_is_known: bool) -> Vec<String> {
    let known: Vec<&str> = FUNCTIONS.lines().skip(1).collect();
    let wrong = |import: &&Import| {
        let library = LIBRARIES
            .iter()
            .any(|start| import.library.starts_with(start));
        let never = NEVER.iter().any(|start| import.function.starts_with(start));
        let listed = known.contains(&import.function.as_str());
        !library || never || every_function_is_known && !listed
    };
    let wrong = imports.iter().filter(wrong);
    wrong
        .map(|import| format!("{} from {}", import.function, import.library))
        .collect()
}

#[allow(clippy::disallowed_methods)]
fn program() -> Vec<u8> {
    fs::read(env!("CARGO_BIN_EXE_commander-devices")).unwrap()
}

fn of_the_program() -> Vec<Import> {
    Image(program()).imports()
}

fn has(file: &[u8], name: &str) -> bool {
    file.windows(name.len()).any(|part| part == name.as_bytes())
}

#[test]
fn the_list_of_a_real_program_can_be_read() {
    let imports = of_the_program();
    for (library, function) in [
        ("kernel32.dll", "GetStdHandle"),
        ("kernel32.dll", "SetErrorMode"),
        ("ntdll.dll", "NtWriteFile"),
    ] {
        let import = Import {
            library: library.into(),
            function: function.into(),
        };
        assert!(imports.contains(&import), "{function}");
    }
}

#[test]
#[cfg_attr(
    debug_assertions,
    ignore = "only a release build leaves out what it doesn't use"
)]
fn the_program_sends_no_keys_uses_no_network_and_starts_nothing() {
    let imports = of_the_program();
    let gnu = cfg!(target_env = "gnu");
    assert_eq!(problems(&imports, gnu), Vec::<String>::new());
}

#[test]
#[cfg_attr(
    debug_assertions,
    ignore = "only a release build leaves out what it doesn't use"
)]
fn no_name_of_such_a_function_is_there_to_be_looked_up_while_running() {
    let file = program();
    assert!(has(&file, "HidD_GetAttributes") && has(&file, "hid.dll"));
    let more = ["ShellExecute", "user32", "ws2_32", "winhttp", "wininet"];
    let names = NEVER.iter().chain(&more);
    let found: Vec<_> = names.filter(|name| has(&file, name)).collect();
    assert_eq!(found, Vec::<&&str>::new());
}

#[test]
fn a_function_that_may_not_be_there_is_found() {
    let import = |library: &str, function: &str| Import {
        library: library.into(),
        function: function.into(),
    };
    assert!(problems(&[import("kernel32.dll", "GetStdHandle")], true).is_empty());
    assert_eq!(problems(&[import("kernel32.dll", "Beep")], true).len(), 1);
    assert!(problems(&[import("kernel32.dll", "Beep")], false).is_empty());
    for (library, function) in [
        ("user32.dll", "SendInput"),
        ("ws2_32.dll", "connect"),
        ("ws2_32.dll", "number 4"),
        ("kernel32.dll", "CreateProcessW"),
        ("kernel32.dll", "DeleteFileW"),
        ("shell32.dll", "ShellExecuteW"),
    ] {
        assert_eq!(problems(&[import(library, function)], false).len(), 1);
    }
}
