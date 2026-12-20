// shop-node is the forced command for the controller's dedicated SSH identity.
package main

import (
	"io"
	"net"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 2 || os.Getenv("SSH_ORIGINAL_COMMAND") != "" {
		os.Exit(2)
	}
	c, err := net.DialTimeout("unix", os.Args[1], 5*time.Second)
	if err != nil {
		os.Exit(1)
	}
	defer c.Close()
	go func() { _, _ = io.Copy(c, os.Stdin); _ = c.(*net.UnixConn).CloseWrite() }()
	if _, err = io.Copy(os.Stdout, c); err != nil {
		os.Exit(1)
	}
}
