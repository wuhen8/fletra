//go:build linux

package main

import "golang.org/x/sys/unix"

const serialReadTermios = unix.TCGETS
const serialWriteTermios = unix.TCSETS

func getSerialTermios(fd int) (*unix.Termios, error) {
	return unix.IoctlGetTermios(fd, serialReadTermios)
}

func setSerialTermios(fd int, t *unix.Termios) error {
	return unix.IoctlSetTermios(fd, serialWriteTermios, t)
}

func applySerialSpeed(t *unix.Termios, baud int) bool {
	var speed uint32
	switch baud {
	case 1200:
		speed = unix.B1200
	case 2400:
		speed = unix.B2400
	case 4800:
		speed = unix.B4800
	case 9600:
		speed = unix.B9600
	case 19200:
		speed = unix.B19200
	case 38400:
		speed = unix.B38400
	case 57600:
		speed = unix.B57600
	case 115200:
		speed = unix.B115200
	case 230400:
		speed = unix.B230400
	default:
		return false
	}
	t.Cflag &^= unix.CBAUD
	t.Cflag |= speed
	t.Ispeed = speed
	t.Ospeed = speed
	return true
}
