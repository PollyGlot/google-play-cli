package keystore_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/auth/keystore"
)

type fakeKeyring struct {
	mu       sync.Mutex
	store    map[string]string
	setErr   error
	getErr   error
	delErr   error
	probeErr error
	probed   bool

	calls []string
}

func isProbeUser(user string) bool {
	return strings.HasPrefix(user, "__gplay_probe")
}

func newFakeKeyring() *fakeKeyring {
	return &fakeKeyring{store: map[string]string{}}
}

func (f *fakeKeyring) key(service, user string) string {
	return service + "\x00" + user
}

func (f *fakeKeyring) Set(service, user, pass string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "Set:"+user)
	if isProbeUser(user) {
		f.probed = true
		if f.probeErr != nil {
			return f.probeErr
		}
	}
	if f.setErr != nil {
		return f.setErr
	}
	f.store[f.key(service, user)] = pass
	return nil
}

func (f *fakeKeyring) Get(service, user string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "Get:"+user)
	if f.getErr != nil {
		return "", f.getErr
	}
	v, ok := f.store[f.key(service, user)]
	if !ok {
		return "", keystore.ErrKeyringNotFound
	}
	return v, nil
}

func (f *fakeKeyring) Delete(service, user string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "Delete:"+user)
	if f.delErr != nil {
		return f.delErr
	}
	if _, ok := f.store[f.key(service, user)]; !ok {
		return keystore.ErrKeyringNotFound
	}
	delete(f.store, f.key(service, user))
	return nil
}

func TestSelect_keyringAvailable_returnsKeyringBackend(t *testing.T) {
	fk := newFakeKeyring()
	dir := t.TempDir()

	be, label, err := keystore.Select(keystore.SelectOptions{
		Keyring:  fk,
		FileRoot: dir,
	})
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if label != "keyring" {
		t.Errorf("label = %q, want %q", label, "keyring")
	}
	if !fk.probed {
		t.Errorf("Select did not probe the keyring")
	}

	if err := be.Save("alpha", []byte(`{"v":1}`)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := be.Load("alpha")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !bytes.Equal(got, []byte(`{"v":1}`)) {
		t.Errorf("Load returned %q, want %q", got, `{"v":1}`)
	}
	if entries, _ := filepath.Glob(filepath.Join(dir, "*.json")); len(entries) != 0 {
		t.Errorf("keyring backend created file artifacts: %v", entries)
	}
}

type overlappingProbes struct {
	*fakeKeyring
	allSet sync.WaitGroup
}

func (o *overlappingProbes) Set(service, user, pass string) error {
	err := o.fakeKeyring.Set(service, user, pass)
	if isProbeUser(user) {
		o.allSet.Done()
		o.allSet.Wait()
	}
	return err
}

func TestSelect_concurrentProbes_allSelectKeyringAndLeaveNoEntry(t *testing.T) {
	const probes = 8
	kr := &overlappingProbes{fakeKeyring: newFakeKeyring()}
	kr.allSet.Add(probes)
	dir := t.TempDir()

	labels := make(chan string, probes)
	for range probes {
		go func() {
			_, label, err := keystore.Select(keystore.SelectOptions{Keyring: kr, FileRoot: dir})
			if err != nil {
				label = err.Error()
			}
			labels <- label
		}()
	}
	got := map[string]int{}
	for range probes {
		got[<-labels]++
	}

	if got["keyring"] != probes {
		t.Errorf("backends selected by %d overlapping probes = %v, want all keyring", probes, got)
	}
	if len(kr.store) != 0 {
		t.Errorf("probe entries left behind: %v", kr.store)
	}
}

func TestSelect_entryLeftByKilledProcess_isReusedAndRemoved(t *testing.T) {
	fk := newFakeKeyring()
	fk.store[fk.key(keystore.KeyringService, keystore.ProbeUser(os.Getpid()))] = "ok"

	_, label, err := keystore.Select(keystore.SelectOptions{Keyring: fk, FileRoot: t.TempDir()})
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if label != "keyring" {
		t.Errorf("label = %q, want %q", label, "keyring")
	}
	if len(fk.store) != 0 {
		t.Errorf("entry of the killed process still there: %v", fk.store)
	}
}

func TestProbeUser_differsBetweenNeighbouringProcessesAndStaysBounded(t *testing.T) {
	const neighbours, limit = 100, 128
	near, all := map[string]bool{}, map[string]bool{}
	for pid := 1; pid <= 99_999; pid++ {
		all[keystore.ProbeUser(pid)] = true
		if pid <= neighbours {
			near[keystore.ProbeUser(pid)] = true
		}
	}
	if len(near) != neighbours {
		t.Errorf("%d neighbouring processes share %d probe entries", neighbours, len(near))
	}
	if len(all) > limit {
		t.Errorf("killed processes could leave %d entries, want at most %d", len(all), limit)
	}
}

func TestSelect_keyringRefusesDelete_fallsBackToFile(t *testing.T) {
	fk := newFakeKeyring()
	fk.delErr = errors.New("User interaction is not allowed")

	_, label, err := keystore.Select(keystore.SelectOptions{Keyring: fk, FileRoot: t.TempDir()})
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if label != "file" {
		t.Errorf("label = %q, want %q", label, "file")
	}
}

func TestSelect_keyringUnavailable_fallsBackToFile(t *testing.T) {
	fk := newFakeKeyring()
	fk.probeErr = errors.New("Secret Service unavailable")
	dir := t.TempDir()

	be, label, err := keystore.Select(keystore.SelectOptions{
		Keyring:  fk,
		FileRoot: dir,
	})
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if label != "file" {
		t.Errorf("label = %q, want %q", label, "file")
	}

	if err := be.Save("alpha", []byte(`{"v":1}`)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := keystore.NewFileBackend(dir).Load("alpha"); err != nil {
		t.Errorf("expected file backend persistence after fallback, got %v", err)
	}
}

func TestKeyringBackend_saveLoad_roundTrips(t *testing.T) {
	fk := newFakeKeyring()
	be := keystore.NewKeyringBackend(fk, "gplay")

	want := []byte(`{"client_email":"x@y.iam"}`)
	if err := be.Save("ci", want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := be.Load("ci")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("Load returned %q, want %q", got, want)
	}
}

func TestKeyringBackend_load_missing_returnsErrNotFound(t *testing.T) {
	fk := newFakeKeyring()
	be := keystore.NewKeyringBackend(fk, "gplay")

	_, err := be.Load("nope")
	if !errors.Is(err, keystore.ErrNotFound) {
		t.Errorf("Load: got %v, want ErrNotFound", err)
	}
}

func TestKeyringBackend_delete_removesEntry(t *testing.T) {
	fk := newFakeKeyring()
	be := keystore.NewKeyringBackend(fk, "gplay")

	if err := be.Save("ci", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := be.Delete("ci"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := be.Load("ci"); !errors.Is(err, keystore.ErrNotFound) {
		t.Errorf("after Delete: Load got %v, want ErrNotFound", err)
	}
	if err := be.Delete("ci"); !errors.Is(err, keystore.ErrNotFound) {
		t.Errorf("double Delete: got %v, want ErrNotFound", err)
	}
}

func TestKeyringBackend_list_returnsSavedNamesAndExcludesReservedIndex(t *testing.T) {
	fk := newFakeKeyring()
	be := keystore.NewKeyringBackend(fk, "gplay")

	for _, n := range []string{"alpha", "beta", "gamma"} {
		if err := be.Save(n, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	names, err := be.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	sort.Strings(names)
	want := []string{"alpha", "beta", "gamma"}
	if len(names) != len(want) {
		t.Fatalf("List returned %v, want %v", names, want)
	}
	for i, n := range want {
		if names[i] != n {
			t.Errorf("names[%d] = %q, want %q", i, names[i], n)
		}
	}
}

func TestSelect_probesOnEveryCall(t *testing.T) {
	fk := newFakeKeyring()
	dir := t.TempDir()

	opts := keystore.SelectOptions{Keyring: fk, FileRoot: dir}
	if _, _, err := keystore.Select(opts); err != nil {
		t.Fatalf("first Select: %v", err)
	}
	fk.mu.Lock()
	fk.probed = false
	fk.mu.Unlock()

	if _, _, err := keystore.Select(opts); err != nil {
		t.Fatalf("second Select: %v", err)
	}
	if !fk.probed {
		t.Errorf("Select did not probe the keyring on the second call; expected probe (no cache)")
	}
}
