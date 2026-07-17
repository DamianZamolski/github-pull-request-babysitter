package main

import "os"

var green, red, yellow, dim, bold, off string

func initColors() {
	if !isTty() {
		return
	}
	green, red, yellow = "\033[32m", "\033[31m", "\033[33m"
	dim, bold, off = "\033[2m", "\033[1m", "\033[0m"
}

func isTty() bool {
	info, error := os.Stdout.Stat()
	return error == nil && (info.Mode()&os.ModeCharDevice) != 0
}
