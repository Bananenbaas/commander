// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package winsvc

func System() Backend { return none{} }

type none struct{}

func (none) State(string) (State, error) { return State{}, nil }
func (none) Off(string) error            { return ErrUnsupported }
func (none) On(string) error             { return ErrUnsupported }
