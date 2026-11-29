//go:build !linux

package brutal

import (
	"net"

	E "github.com/sagernet/sing/common/exceptions"
)

const Available = false

func CheckKernelSupport() error {
	return E.New("TCP Brutal is only supported on Linux")
}

func SetOptions(conn net.Conn, sendBPS uint64, groupID uint64) error {
	return E.New("TCP Brutal is only supported on Linux")
}

func GetVersion(conn net.Conn) (uint32, error) {
	return 0, E.New("TCP Brutal is only supported on Linux")
}
