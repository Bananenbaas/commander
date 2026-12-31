// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::mpsc::{channel, sync_channel};
use std::time::{Duration, Instant};

use wire::Wanted;

use crate::NotAlone;
use crate::hands::Hands;
use crate::job::{Do, Job, Turn};
use crate::outbox::{Heard, Outbox};
use crate::program::{Ended, Program};
use crate::router::Incoming;
use crate::search_tests::count;
use crate::worker::Thread;

const LONGEST: Duration = Duration::from_secs(180);

fn hands(out: Outbox) -> Hands {
    let (to_self, _) = sync_channel(1);
    let program = Program::new(|| Err(NotAlone::OtherCopy));
    Hands::new(program, to_self, out)
}

fn save(rev: u64) -> Job {
    let wanted = Wanted {
        rev: count(rev),
        parts: Vec::new(),
    };
    Job::Save(wanted, count(rev))
}

#[test]
fn after_the_first_word_that_nobody_hears_no_job_begins() {
    let (out, lines) = Outbox::new();
    drop(lines);
    let mut hands = hands(out);
    let (first, waits, _) = Thread::with_jobs(hands.out.heard.clone());
    let (second, given, _) = Thread::with_jobs(hands.out.heard.clone());
    hands.threads.extend([(1, first), (2, second)]);
    let turns = [Turn::default(), Turn::default()];
    hands.does(Do::Job(1, save(1), turns[0].clone()));
    hands.does(Do::Say(crate::program::fault(wire::Thread::Router, "")));
    hands.does(Do::Job(2, save(2), turns[1].clone()));
    for jobs in [waits, given] {
        let (_, turn) = jobs.waiting().unwrap();
        assert!(!jobs.begins(&turn, Instant::now));
    }
}

#[test]
fn a_write_is_given_up_after_its_longest_time_also_with_a_full_inbox() {
    let (out, lines) = Outbox::new();
    let mut hands = hands(out);
    let (mut thread, _jobs, _) = Thread::with_jobs(Heard::default());
    let turn = Turn::default();
    thread.does(save(7), turn.clone());
    assert!(turn.begins(|| Instant::now().checked_sub(LONGEST).unwrap()));
    hands.threads.insert(1, thread);
    let (to, inbox) = channel();
    for _ in 0..1000 {
        to.send(Incoming::TooLong).unwrap();
    }
    drop(to);
    let ended = hands.breaks_down(&inbox, "a test".into());
    assert_eq!(ended, Ended::Failed("a test".into()));
    assert_eq!(inbox.try_iter().count(), 1000);
    drop(hands);
    let mut said = Vec::new();
    lines.write_all(&mut said).unwrap();
    let said = String::from_utf8(said).unwrap();
    assert!(said.lines().nth(1).unwrap().contains("unknown"), "{said}");
}
