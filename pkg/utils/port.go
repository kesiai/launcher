package utils

import (
	"fmt"
	"net"
)

// CheckIfPortUsed 检查端口是否被使用
//
// protocol 协议. TCP or UDP
//
// port 端口号.
func CheckIfPortUsed(protocol string, port uint16) (bool, error) {
	switch protocol {
	case "tcp":
		listener, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
		if err != nil {
			return true, nil
		}
		return false, listener.Close()
	case "udp":
		listener, err := net.Listen("udp", fmt.Sprintf("0.0.0.0:%d", port))
		if err != nil {
			return true, nil
		}
		return false, listener.Close()
	default:
		return false, fmt.Errorf("不支持的协议: %s", protocol)
	}
}
