//go:build !unix

package netservice

import (
	"net"
	"os"
)

// GetSystemdFileDescriptors retrieves file descriptors passed by systemd for socket activation.
//
// Socket activation only exists on unix systems: on this system, file
// descriptors are never provided.
func GetSystemdFileDescriptors(bool) ([]*os.File, bool, error) { return nil, false, nil }

// GetSystemdListeners converts systemd file descriptors to net.Listener instances.
//
// Socket activation only exists on unix systems: on this system, listeners
// are never provided.
func GetSystemdListeners(bool) ([]net.Listener, error) { return nil, nil }
