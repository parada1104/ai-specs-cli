package mcpbridge

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

// readEvents parses a server-sent event stream and hands over each event that
// carries data. A stream that simply ends is not an error.
func readEvents(r io.Reader, event func(id string, data []byte)) error {
	reader := bufio.NewReaderSize(r, 64<<10)
	var id string
	var data []byte
	has := false
	for {
		line, err := readLine(reader)
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0:
			if has && len(bytes.TrimSpace(data)) > 0 {
				event(id, data)
			}
			data, has = nil, false
		case line[0] == ':':
		default:
			field, value, _ := bytes.Cut(line, []byte(":"))
			value = bytes.TrimPrefix(value, []byte(" "))
			switch string(field) {
			case "data":
				if has {
					data = append(data, '\n')
				}
				data, has = append(data, value...), true
				if len(data) > maxMessageBytes {
					return errors.New("event exceeds the size limit")
				}
			case "id":
				id = string(value)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				if has && len(bytes.TrimSpace(data)) > 0 {
					event(id, data)
				}
				return nil
			}
			return err
		}
	}
}
