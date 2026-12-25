//go:build windows

package audio

import (
	"fmt"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

func ipcEndpoint(pid int) string {
	return fmt.Sprintf(`\\.\pipe\monochrome-mpv-%d`, pid)
}

func dialIPC(path string) (net.Conn, error) {
	timeout := 250 * time.Millisecond
	return winio.DialPipe(path, &timeout)
}
