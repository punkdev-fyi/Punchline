// Package eventlog is a small local diagnostic log file, capped in size with
// one previous file kept. No telemetry: nothing leaves the machine.
package eventlog

import (
	"os"
	"path/filepath"
	"sync"
)

// DefaultMax is the size at which the log rotates.
const DefaultMax = 1 << 20

// Log is an io.Writer appending to a capped file.
type Log struct {
	mutex sync.Mutex
	path  string
	max   int64
	file  *os.File
	size  int64
}

// Open opens (creating) the log at path.
func Open(path string, max int64) (*Log, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	rotating := &Log{path: path, max: max}
	if err := rotating.open(); err != nil {
		return nil, err
	}
	return rotating, nil
}

func (rotating *Log) open() error {
	file, err := os.OpenFile(rotating.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	details, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	rotating.file, rotating.size = file, details.Size()
	return nil
}

// Write appends content, rotating first if it would exceed the cap.
func (rotating *Log) Write(content []byte) (int, error) {
	rotating.mutex.Lock()
	defer rotating.mutex.Unlock()
	if rotating.file == nil {
		return 0, os.ErrClosed
	}
	if rotating.size+int64(len(content)) > rotating.max && rotating.size > 0 {
		rotating.file.Close()
		os.Remove(rotating.path + ".1")
		os.Rename(rotating.path, rotating.path+".1")
		if err := rotating.open(); err != nil {
			rotating.file = nil
			return 0, err
		}
	}
	written, err := rotating.file.Write(content)
	rotating.size += int64(written)
	return written, err
}

// Close closes the file.
func (rotating *Log) Close() error {
	rotating.mutex.Lock()
	defer rotating.mutex.Unlock()
	if rotating.file == nil {
		return nil
	}
	err := rotating.file.Close()
	rotating.file = nil
	return err
}
