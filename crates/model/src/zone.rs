// SPDX-License-Identifier: GPL-2.0-or-later

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Cell {
    pub row: u8,
    pub column: u8,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Zone {
    pub id: String,
    pub label: String,
    pub rows: (u8, u8),
    pub columns: (u8, u8),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Untried {
    pub id: String,
    pub label: String,
}

impl Zone {
    pub fn holds(&self, cell: Cell) -> bool {
        let (top, bottom) = self.rows;
        let (left, right) = self.columns;
        (top..=bottom).contains(&cell.row) && (left..=right).contains(&cell.column)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_zone_holds_its_corners_and_nothing_beside_them() {
        let zone = Zone {
            id: "strip".into(),
            label: "Light strip".into(),
            rows: (1, 2),
            columns: (3, 5),
        };
        let held: Vec<(u8, u8)> = (0..=255)
            .flat_map(|row| (0..=255).map(move |column| (row, column)))
            .filter(|&(row, column)| zone.holds(Cell { row, column }))
            .collect();
        assert_eq!(held, [(1, 3), (1, 4), (1, 5), (2, 3), (2, 4), (2, 5)]);
    }
}
