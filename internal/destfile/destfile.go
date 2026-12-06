package destfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

type Error struct {
	Path  string
	Cause error
}

func (e *Error) Error() string { return fmt.Sprintf("write %s: %v", e.Path, e.Cause) }
func (e *Error) Unwrap() error { return e.Cause }
func (e *Error) ExitCode() int { return 20 }

func open(path string) (f *os.File, created bool, err error) {
	f, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	if err == nil {
		return f, true, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return nil, false, err
	}
	f, err = os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		f, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o666)
	}
	return f, false, err
}

func Stream(path string, fetch func(w io.Writer) (int64, error)) (int64, error) {
	f, created, err := open(path)
	if err != nil {
		return 0, &Error{Path: path, Cause: err}
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		if created {
			_ = os.Remove(path)
		}
		return 0, &Error{Path: path, Cause: err}
	}
	if created || !fi.Mode().IsRegular() {
		return direct(f, path, created, fetch)
	}
	return staged(f, path, fetch)
}

func direct(f *os.File, path string, created bool, fetch func(w io.Writer) (int64, error)) (int64, error) {
	n, err := fetch(f)
	closeErr := f.Close()
	if err == nil && closeErr != nil {
		err = &Error{Path: path, Cause: closeErr}
	}
	if err != nil {
		if created {
			_ = os.Remove(path)
		}
		return 0, err
	}
	return n, nil
}

func staged(f *os.File, path string, fetch func(w io.Writer) (int64, error)) (int64, error) {
	tmp, err := os.CreateTemp("", "gplay-*")
	if err != nil {
		if err := f.Truncate(0); err != nil {
			_ = f.Close()
			return 0, &Error{Path: path, Cause: err}
		}
		return direct(f, path, false, fetch)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	n, err := fetch(tmp)
	if err != nil {
		_ = f.Close()
		return 0, err
	}
	return direct(f, path, false, func(w io.Writer) (int64, error) {
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return 0, &Error{Path: path, Cause: err}
		}
		if err := f.Truncate(0); err != nil {
			return 0, &Error{Path: path, Cause: err}
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return 0, &Error{Path: path, Cause: err}
		}
		if _, err := io.Copy(w, tmp); err != nil {
			return 0, &Error{Path: path, Cause: err}
		}
		return n, nil
	})
}
