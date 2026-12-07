package main

import "github.com/wuhen8/fletra/internal/localssh"

// Compatibility layer for the OpenSSH ControlMaster helper.

type localSSHControl = localssh.Control

func newLocalSSHControl() (*localSSHControl, error) { return localssh.New() }
