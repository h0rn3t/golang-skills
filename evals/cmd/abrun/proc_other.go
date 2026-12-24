//go:build !unix

package main

import "os/exec"

func ownGroup(*exec.Cmd) {}

// killGroup reaches only the go command here: its children can outlive it.
func killGroup(cmd *exec.Cmd) error { return cmd.Process.Kill() }
