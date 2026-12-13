package providers

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

const maxEventBytes = 4 << 20

// sseReader reads server sent events.
type sseReader struct {
	body   io.ReadCloser
	reader *bufio.Reader
}

func newSSEReader(body io.ReadCloser) sseReader {
	return sseReader{body: body, reader: bufio.NewReader(body)}
}

// event returns the data of the next event, joining multi line data.
func (s *sseReader) event() ([]byte, error) {
	var data []byte
	size := 0
	for {
		line, err := s.reader.ReadSlice('\n')
		size += len(line)
		if size > maxEventBytes {
			return nil, ErrInvalidResponse
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			// Collect a line longer than the buffer.
			long := bytes.Clone(line)
			for errors.Is(err, bufio.ErrBufferFull) && size <= maxEventBytes {
				line, err = s.reader.ReadSlice('\n')
				size += len(line)
				long = append(long, line...)
			}
			line = long
		}
		if err != nil {
			// The stream must end with [DONE], so any end here is a cut.
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return nil, fmt.Errorf("providers: read stream: %w", err)
		}
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			if data != nil {
				return data, nil
			}
			size = 0
			continue
		}
		// Comments and other fields such as "event:" are ignored.
		if value, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			if data != nil {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimPrefix(value, []byte(" "))...)
		}
	}
}

// Close closes the response body.
func (s *sseReader) Close() error {
	if err := s.body.Close(); err != nil {
		return fmt.Errorf("providers: close stream: %w", err)
	}
	return nil
}
