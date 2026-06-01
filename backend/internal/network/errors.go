package network

import "errors"

var (
	ErrNoInterface       = errors.New("no active IPv4 network interface found")
	ErrInterfaceNotFound = errors.New("network interface not found")
)
