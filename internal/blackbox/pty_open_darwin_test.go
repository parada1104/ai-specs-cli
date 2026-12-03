//go:build darwin

package blackbox

import (
	"os"
	"strings"
	"unsafe"
)

const (
	// ioctls the darwin pty multiplexer needs: grant access to the slave,
	// unlock it, read its name, then set the window size.
	tiocptygrant = 0x20007454
	tiocptyunlk  = 0x20007452
	tiocptygname = 0x40807453
	tiocswinsz   = 0x80087467
)

// syscallNoctty keeps the opening process from acquiring the terminal.
const syscallNoctty = 0x20000

// openPTY returns a connected master/slave pseudo-terminal pair.
func openPTY() (*os.File, *os.File, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscallNoctty, 0)
	if err != nil {
		return nil, nil, err
	}
	fd := master.Fd()

	if err := ioctl(fd, tiocptygrant, 0); err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	if err := ioctl(fd, tiocptyunlk, 0); err != nil {
		_ = master.Close()
		return nil, nil, err
	}

	var nameBuf [128]byte
	if err := ioctlPtr(fd, tiocptygname, unsafe.Pointer(&nameBuf[0])); err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	name := string(nameBuf[:])
	if i := strings.IndexByte(name, 0); i >= 0 {
		name = name[:i]
	}

	slave, err := os.OpenFile(name, os.O_RDWR|syscallNoctty, 0)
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
