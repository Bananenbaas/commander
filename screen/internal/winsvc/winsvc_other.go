// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package winsvc

// System is the backend of a system without Windows services: every
// service is not there, and nothing can be switched.
func System() Backend { return none{} }

type none struct{}

func (none) State(string) (State, error) { return State{}, nil }
func (none) Off(string) error            { return ErrUnsupported }
func (none) On(string) error             { return ErrUnsupported }
