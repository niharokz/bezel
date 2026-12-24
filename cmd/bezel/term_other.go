//go:build !linux

package main

func isTerminal() bool { return false }
func echo(bool)        {}
