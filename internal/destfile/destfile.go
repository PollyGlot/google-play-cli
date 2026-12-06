package destfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Error struct {
	Path  string
	Cause error
}

func (e *Error) Error() string { return fmt.Sprintf("write %s: %v", e.Path, e.Cause) }
func (e *Error) Unwrap() error { return e.Cause }
func (e *Error) ExitCode() int { return 20 }

func open(path string) (f *os.File, created string, err error) {
	f, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	if err == nil {
		return f, path, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return nil, "", err
	}
	f, err = os.OpenFile(path, os.O_RDWR, 0)
	if !errors.Is(err, fs.ErrNotExist) {
		return f, "", err
	}
	target := linkTarget(path)
	f, err = os.OpenFile(target, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	if err == nil {
		return f, target, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return nil, "", err
	}
	f, err = os.OpenFile(path, os.O_RDWR, 0)
	return f, "", err
}

func linkTarget(path string) string {
	for range 40 {
		next, err := os.Readlink(path)
		if err != nil {
			return path
		}
		if !filepath.IsAbs(next) {
			next = path[:strings.LastIndexAny(path, `/`+string(filepath.Separator))+1] + next
		}
		path = next
	}
	return path
}

func Stream(path string, fetch func(w io.Writer) (int64, error)) (int64, error) {
	f, created, err := open(path)
	if err != nil {
		return 0, &Error{Path: path, Cause: err}
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		removeCreated(created)
		return 0, &Error{Path: path, Cause: err}
	}
	if created != "" || !fi.Mode().IsRegular() {
		return direct(f, path, created, fetch)
	}
	tmp, err := createTemp(path)
	if err != nil {
		_ = f.Close()
		return 0, &Error{Path: path, Cause: err}
	}
	return staged(f, tmp, path, fetch)
}

func removeCreated(created string) {
	if created != "" {
		_ = os.Remove(created)
	}
}

func createTemp(path string) (*os.File, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".gplay-*")
	if err == nil {
		return tmp, nil
	}
	tmp, tmpErr := os.CreateTemp("", "gplay-*")
	if tmpErr != nil {
		return nil, fmt.Errorf("no writable folder to stage the download: %w", errors.Join(err, tmpErr))
	}
	return tmp, nil
}

func direct(f *os.File, path, created string, fetch func(w io.Writer) (int64, error)) (int64, error) {
	n, err := fetch(f)
	closeErr := f.Close()
	if err == nil && closeErr != nil {
		err = &Error{Path: path, Cause: closeErr}
	}
	if err != nil {
		removeCreated(created)
		return 0, err
	}
	return n, nil
}

func staged(f, tmp *os.File, path string, fetch func(w io.Writer) (int64, error)) (int64, error) {
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	n, err := fetch(tmp)
	if err != nil {
		_ = f.Close()
		return 0, err
	}
	return direct(f, path, path, func(w io.Writer) (int64, error) {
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
