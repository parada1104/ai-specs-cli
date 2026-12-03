//go:build linux

package blackbox

import (
	"fmt"
	"os"
	"unsafe"
)

const (
	// ioctls the linux pty multiplexer needs: unlock the slave, read its index,
	// then set the window size.
	tiocsptlck = 0x40045431
	tiocgptn   = 0x80045430
	tiocswinsz = 0x5414
)

// syscallNoctty keeps the opening process from acquiring the terminal.
const syscallNoctty = 0x100

// openPTY returns a connected master/slave pseudo-terminal pair.
func openPTY() (*os.File, *os.File, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscallNoctty, 0)
	if err != nil {
		return nil, nil, err
	}
	fd := master.Fd()

	var unlock int32
	if err := ioctlPtr(fd, tiocsptlck, unsafe.Pointer(&unlock)); err != nil {
		_ = master.Close()
		return nil, nil, err
	}

	var index uint32
	if err := ioctlPtr(fd, tiocgptn, unsafe.Pointer(&index)); err != nil {
		_ = master.Close()
		return nil, nil, err
	}

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", index), os.O_RDWR|syscallNoctty, 0)
	if err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

func setWindowSize(file *os.File, rows, cols uint16) error {
	size := winsize{Row: rows, Col: cols}
	return ioctlPtr(file.Fd(), tiocswinsz, unsafe.Pointer(&size))
}
