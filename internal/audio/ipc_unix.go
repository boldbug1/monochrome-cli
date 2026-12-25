//go:build !windows

package audio

import (
	"fmt"
	"net"
	"path/filepath"
	"os"
	"time"
)

func ipcEndpoint(pid int) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("monochrome-mpv-%d.sock", pid))
}

func dialIPC(path string) (net.Conn, error) {
	return net.DialTimeout("unix", path, 250*time.Millisecond)
}
