//go:build linux

package brutal

import (
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"syscall"

	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/unix"
)

const (
	Available          = true
	TCP_BRUTAL_PARAMS  = 23301
	TCP_BRUTAL_VERSION = 23302
	MinKernelVersion   = 0x020000
)

func CheckKernelSupport() error {
	_, err := os.Stat(rulesPath)
	if err != nil {
		if os.IsNotExist(err) {
			return E.New("tcp-brutal v2 kernel module is not loaded: ", rulesPath, " not found; please install and load tcp-brutal v2 (https://github.com/HyNetworks/tcp-brutal)")
		}
		return E.Cause(err, "check tcp-brutal v2 rules file ", rulesPath)
	}
	return nil
}

func SetOptions(conn net.Conn, sendBPS uint64, groupID uint64) error {
	syscallConn, loaded := common.Cast[syscall.Conn](conn)
	if !loaded {
		return E.New(
			"brutal: cannot convert ", reflect.TypeOf(conn),
			" to syscall.Conn, final type: ", reflect.TypeOf(common.Top(conn)),
		)
	}
	return control.Conn(syscallConn, func(fd uintptr) error {
		err := unix.SetsockoptString(int(fd), unix.IPPROTO_TCP, unix.TCP_CONGESTION, "brutal")
		if err != nil {
			if errors.Is(err, unix.EPERM) {
				// On a connection covered by a locked destination rule, the route locks
				// TCP_CONGESTION even when brutal is already active.
				cc, getErr := unix.GetsockoptString(int(fd), unix.IPPROTO_TCP, unix.TCP_CONGESTION)
				if getErr != nil || strings.TrimRight(cc, "\x00") != "brutal" {
					return os.NewSyscallError("setsockopt IPPROTO_TCP TCP_CONGESTION brutal", err)
				}
			} else {
				return E.Extend(
					os.NewSyscallError("setsockopt IPPROTO_TCP TCP_CONGESTION brutal", err),
					"please make sure you have installed the tcp-brutal v2 kernel module",
				)
			}
		}
		params := packParams(sendBPS, DefaultCwndGain, groupID)
		err = unix.SetsockoptString(int(fd), unix.IPPROTO_TCP, TCP_BRUTAL_PARAMS, string(params[:]))
		if err != nil {
			if errors.Is(err, unix.EPERM) {
				// Governed by a locked destination rule: carry on without overriding.
				return nil
			}
			return os.NewSyscallError("setsockopt IPPROTO_TCP TCP_BRUTAL_PARAMS", err)
		}
		return nil
	})
}

func GetVersion(conn net.Conn) (uint32, error) {
	syscallConn, loaded := common.Cast[syscall.Conn](conn)
	if !loaded {
		return 0, E.New(
			"brutal: cannot convert ", reflect.TypeOf(conn),
			" to syscall.Conn, final type: ", reflect.TypeOf(common.Top(conn)),
		)
	}
	var version uint32
	err := control.Conn(syscallConn, func(fd uintptr) error {
		rawVersion, getErr := unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, TCP_BRUTAL_VERSION)
		if getErr != nil {
			return os.NewSyscallError("getsockopt IPPROTO_TCP TCP_BRUTAL_VERSION", getErr)
		}
		version = uint32(rawVersion)
		return nil
	})
	return version, err
}
