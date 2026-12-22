package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/pathguard"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
)

type Entry struct {
	ProductID string
	Raw       json.RawMessage
	From      api.Source
}

type FileError struct {
	Name string
	Err  error
}

func (e *FileError) Error() string { return fmt.Sprintf("read catalog file %q: %v", e.Name, e.Err) }

func (e *FileError) ExitCode() int { return 20 }

func Read(dir string) (map[string]json.RawMessage, error) {
	dirents, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read catalog directory %q: %w", dir, err)
	}
	local := map[string]json.RawMessage{}
	for _, de := range dirents {
		if !isCatalogFile(de) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return nil, &FileError{Name: de.Name(), Err: err}
		}
		var probe struct {
			ProductID string `json:"productId"`
		}
		if err := json.Unmarshal(b, &probe); err != nil {
			return nil, exit.Usagef("catalog file %q is not a JSON catalog resource: %v", de.Name(), err)
		}
		id := strings.TrimSuffix(de.Name(), ".json")
		if id == "" {
			return nil, exit.Usagef("catalog file %q has an empty filename stem: the stem is the product ID and cannot be empty", de.Name())
		}
		if probe.ProductID != "" && probe.ProductID != id {
			return nil, exit.Usagef("catalog file %q declares productId %q: the filename stem is the reconciliation key and must match", de.Name(), probe.ProductID)
		}
		local[id] = json.RawMessage(b)
	}
	return local, nil
}

func Count(dir string) int {
	dirents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, de := range dirents {
		if isCatalogFile(de) {
			n++
		}
	}
	return n
}

func isCatalogFile(de os.DirEntry) bool {
	return !de.IsDir() && strings.HasSuffix(de.Name(), ".json")
}

func ResolveDefault(rel string) (string, error) {
	root, err := pathguard.Root(".")
	if err != nil {
		return "", err
	}
	if _, err := pathguard.Contain(root, rel); err != nil {
		return "", exit.Usagef("%v Pass --dir to write the catalog there on purpose.", err)
	}
	return rel, nil
}

func Write(dir string, entries []Entry) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create catalog directory %q: %w", dir, err)
	}
	keep := map[string]struct{}{}
	for _, e := range entries {
		if e.ProductID == "" || e.ProductID != filepath.Base(e.ProductID) ||
			e.ProductID == "." || e.ProductID == ".." || strings.ContainsAny(e.ProductID, `/\`) {
			return nil, fmt.Errorf("live subscription has unsafe productId %q: refusing to write it as a catalog filename", e.ProductID)
		}
		var m map[string]any
		if err := json.Unmarshal(e.Raw, &m); err != nil {
			return nil, e.From.DecodeFailure(fmt.Sprintf("decode live product %q", e.ProductID), err)
		}
		delete(m, "packageName")
		delete(m, "archived")
		var b bytes.Buffer
		if err := output.WriteJSON(&b, m); err != nil {
			return nil, fmt.Errorf("encode subscription %q: %w", e.ProductID, err)
		}
		name := e.ProductID + ".json"
		if err := writeNoFollow(dir, name, b.Bytes()); err != nil {
			return nil, err
		}
		keep[name] = struct{}{}
	}
	dirents, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read catalog directory %q: %w", dir, err)
	}
	var removed []string
	for _, de := range dirents {
		if !isCatalogFile(de) {
			continue
		}
		if _, ok := keep[de.Name()]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(dir, de.Name())); err != nil {
			return nil, fmt.Errorf("remove stale catalog file %q: %w", de.Name(), err)
		}
		removed = append(removed, de.Name())
	}
	sort.Strings(removed)
	return removed, nil
}

func writeNoFollow(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("write catalog file %q: %w", name, err)
	}
	tmpName := tmp.Name()
	cleanup := func(cause error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write catalog file %q: %w", name, cause)
	}
	if _, err := tmp.Write(data); err != nil {
		return cleanup(err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		return cleanup(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write catalog file %q: %w", name, err)
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("write catalog file %q: %w", name, err)
	}
	return nil
}
