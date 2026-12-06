package destfile

import (
	"fmt"
	"io"
	"os"
)

type Error struct {
	Path  string
	Cause error
}

func (e *Error) Error() string { return fmt.Sprintf("write %s: %v", e.Path, e.Cause) }
func (e *Error) Unwrap() error { return e.Cause }
func (e *Error) ExitCode() int { return 20 }

type lazyFile struct {
	path    string
	f       *os.File
	openErr error
}

func (l *lazyFile) open() error {
	if l.f == nil && l.openErr == nil {
		l.f, l.openErr = os.Create(l.path)
	}
	return l.openErr
}

func (l *lazyFile) Write(p []byte) (int, error) {
	if err := l.open(); err != nil {
		return 0, err
	}
	return l.f.Write(p)
}

func Stream(path string, fetch func(w io.Writer) (int64, error)) (int64, error) {
	l := &lazyFile{path: path}
	n, err := fetch(l)
	if l.openErr != nil {
		return 0, &Error{Path: path, Cause: l.openErr}
	}
	if err != nil {
		if l.f != nil {
			_ = l.f.Close()
			_ = os.Remove(path)
		}
		return 0, err
	}
	if err := l.open(); err != nil {
		return 0, &Error{Path: path, Cause: err}
	}
	if err := l.f.Close(); err != nil {
		_ = os.Remove(path)
		return 0, &Error{Path: path, Cause: err}
	}
	return n, nil
}
