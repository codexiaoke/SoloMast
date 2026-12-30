package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func sameGitUser(fd uintptr) bool {
	peer, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	return err == nil && int(peer.Uid) == os.Geteuid()
}
