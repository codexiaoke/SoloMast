// Command probe provides two private fixtures for the isolated Docker network test.
package main

import (
	"encoding/binary"
	"fmt"
	"net"
	"os"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "stun" {
		serveSTUN()
		return
	}
	l, err := net.Listen("tcp4", ":18181")
	if err != nil {
		panic(err)
	}
	for {
		c, err := l.Accept()
		if err != nil {
			panic(err)
		}
		_, _ = fmt.Fprint(c, c.LocalAddr().String())
		_ = c.Close()
	}
}

// Only answer IPv4 binding requests. The translated source address is the test input.
func serveSTUN() {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: 3478})
	if err != nil {
		panic(err)
	}
	var request [1024]byte
	for {
		n, peer, err := conn.ReadFromUDP(request[:])
		if err != nil {
			panic(err)
		}
		if n < 20 || binary.BigEndian.Uint16(request[:]) != 1 || binary.BigEndian.Uint32(request[4:]) != 0x2112a442 {
			continue
		}
		var reply [44]byte
		copy(reply[:20], request[:20])
		reply[0], reply[3] = 1, 24
		for i, kind := range []byte{1, 32} {
			attr := reply[20+i*12:][:12]
			attr[1], attr[3], attr[5] = kind, 8, 1
			binary.BigEndian.PutUint16(attr[6:], uint16(peer.Port))
			copy(attr[8:], peer.IP.To4())
			if kind == 32 {
				for j, offset := range []int{4, 5, 4, 5, 6, 7} {
					attr[6+j] ^= request[offset]
				}
			}
		}
		_, _ = conn.WriteToUDP(reply[:], peer)
	}
}
