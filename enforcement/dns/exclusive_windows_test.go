package dns

import (
	"context"
	"net"
	"testing"
)

func TestExclusiveBindRespectsExistingLocalListener(t *testing.T) {
	ctx := context.Background()
	ordinary := net.ListenConfig{}
	exclusive := net.ListenConfig{Control: exclusiveAddress}
	for _, network := range []string{"tcp4", "udp4"} {
		t.Run(network, func(t *testing.T) {
			bind := func(config net.ListenConfig, addr string) (net.Addr, func() error, error) {
				if network == "tcp4" {
					socket, err := config.Listen(ctx, network, addr)
					if err != nil {
						return nil, nil, err
					}
					return socket.Addr(), socket.Close, nil
				}
				socket, err := config.ListenPacket(ctx, network, addr)
				if err != nil {
					return nil, nil, err
				}
				return socket.LocalAddr(), socket.Close, nil
			}
			addr, closeExisting, err := bind(ordinary, "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer closeExisting()
			if _, closeCopy, err := bind(exclusive, addr.String()); err == nil {
				closeCopy()
				t.Fatal("exclusive bind replaced an existing socket")
			}
			if err := closeExisting(); err != nil {
				t.Fatal(err)
			}
			_, closeClaim, err := bind(exclusive, addr.String())
			if err != nil {
				t.Fatal(err)
			}
			defer closeClaim()
			if _, closeCopy, err := bind(ordinary, addr.String()); err == nil {
				closeCopy()
				t.Fatal("a second listener could share an exclusively reserved socket")
			}
		})
	}
}
