// SPDX-License-Identifier: GPL-2.0-or-later

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Kind {
    Feature,
    Output,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Packet {
    name: Option<u16>,
    kind: Kind,
    bytes: Vec<u8>,
}

impl Packet {
    pub fn new(kind: Kind, bytes: Vec<u8>) -> Self {
        let name = None;
        Self { name, kind, bytes }
    }

    pub fn named(name: u16, kind: Kind, bytes: Vec<u8>) -> Self {
        let name = Some(name);
        Self { name, kind, bytes }
    }

    pub fn name(&self) -> Option<u16> {
        self.name
    }

    pub fn kind(&self) -> Kind {
        self.kind
    }

    pub fn bytes(&self) -> &[u8] {
        &self.bytes
    }
}
