//go:build !windows && !linux && !darwin

package local

import (
	"fmt"
	"net"
)

func peer(net.Conn) (uint32, uint32, error) {
	return 0, 0, fmt.Errorf("unsupported peer authentication")
}
