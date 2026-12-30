package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func sameGitUser(fd uintptr) bool {
	peer, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	return err == nil && int(peer.Uid) == os.Geteuid()
}
