package piagent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

// JSONLWriter provides thread-safe JSONL (JSON Lines) writing to an io.Writer.
// Each call to Write marshals the value as JSON and writes it as a single line
// terminated by '\n'.
type JSONLWriter struct {
	mu  sync.Mutex
	w   io.Writer
	buf *bufio.Writer
}

// NewJSONLWriter creates a new JSONLWriter wrapping the given writer.
func NewJSONLWriter(w io.Writer) *JSONLWriter {
	return &JSONLWriter{
		w:   w,
		buf: bufio.NewWriter(w),
	}
}

// Write marshals v as JSON and writes it as a JSONL record (one line ending with '\n').
// It is safe for concurrent use.
func (w *JSONLWriter) Write(v any) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("jsonl write: marshal: %w", err)
	}
	data = append(data, '\n')
	_, err = w.buf.Write(data)
	if err != nil {
		return fmt.Errorf("jsonl write: %w", err)
	}
	return w.buf.Flush()
}

// WriteRaw writes a raw byte slice as a JSONL record (appends '\n' if not present).
// It is safe for concurrent use.
func (w *JSONLWriter) WriteRaw(data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if len(data) == 0 || data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	_, err := w.buf.Write(data)
	if err != nil {
		return fmt.Errorf("jsonl write raw: %w", err)
	}
	return w.buf.Flush()
}

// Close flushes any buffered data. The underlying writer is not closed.
func (w *JSONLWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Flush()
}

// JSONLReader reads JSONL records from an io.Reader. It correctly splits records
// on '\n' (LF) only and strips optional trailing '\r'. Unlike bufio.Scanner, it
// does NOT split on Unicode line separators (U+2028, U+2029), which are valid
// inside JSON strings.
type JSONLReader struct {
	r       io.Reader
	buf     []byte
	scratch []byte
	closed  bool
}

// NewJSONLReader creates a new JSONLReader. The caller should use ReadLine to
// read individual records.
func NewJSONLReader(r io.Reader) *JSONLReader {
	return &JSONLReader{
		r:   r,
		buf: make([]byte, 0, 4096),
	}
}

// ReadLine reads the next JSONL record. It returns the record bytes (without the
// trailing '\n' and optional '\r'), or an error. io.EOF is returned when the
// underlying reader is exhausted and no more data remains in the buffer.
//
// The returned byte slice is only valid until the next call to ReadLine.
func (r *JSONLReader) ReadLine() ([]byte, error) {
	for {
		// Look for a newline in the buffer
		nl := -1
		for i := 0; i < len(r.buf); i++ {
			if r.buf[i] == '\n' {
				nl = i
				break
			}
		}

		if nl >= 0 {
			line := r.buf[:nl]
			r.buf = r.buf[nl+1:]

			// Strip optional trailing '\r'
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}

			// Return a copy since the buffer will be reused
			result := make([]byte, len(line))
			copy(result, line)
			return result, nil
		}

		// Need more data
		if r.closed {
			if len(r.buf) > 0 {
				// Return remaining data as the last line
				line := r.buf
				r.buf = nil
				if len(line) > 0 && line[len(line)-1] == '\r' {
					line = line[:len(line)-1]
				}
				result := make([]byte, len(line))
				copy(result, line)
				return result, nil
			}
			return nil, io.EOF
		}

		// Read more data
		if len(r.scratch) == 0 {
			r.scratch = make([]byte, 4096)
		}
		n, err := r.r.Read(r.scratch)
		if n > 0 {
			r.buf = append(r.buf, r.scratch[:n]...)
		}
		if err != nil {
			r.closed = true
			if err == io.EOF && len(r.buf) > 0 {
				// Continue loop to process remaining buffer
				continue
			}
			if err != io.EOF {
				return nil, fmt.Errorf("jsonl read: %w", err)
			}
		}
	}
}

// Decode reads the next JSONL record and unmarshals it into v. Returns io.EOF
// when no more records are available.
func (r *JSONLReader) Decode(v any) error {
	line, err := r.ReadLine()
	if err != nil {
		return err
	}
	if err := json.Unmarshal(line, v); err != nil {
		return fmt.Errorf("jsonl decode: %w: %s", err, string(line))
	}
	return nil
}

// Lines returns a channel that yields each JSONL line as a raw string. The channel
// is closed when the reader is exhausted. For streaming use in a goroutine.
func (r *JSONLReader) Lines() <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		for {
			line, err := r.ReadLine()
			if err != nil {
				return
			}
			ch <- string(line)
		}
	}()
	return ch
}

// ValidateJSONL checks that each line in data is valid JSON. It splits on '\n'
// only, stripping optional '\r', and returns the first error encountered.
func ValidateJSONL(data []byte) error {
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		if !json.Valid([]byte(line)) {
			return fmt.Errorf("invalid JSON: %s", line)
		}
	}
	return nil
}
