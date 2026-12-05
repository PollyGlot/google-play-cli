package artifact

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"os"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/artifacttest"
)

type readRecorder struct {
	r     *bytes.Reader
	reads [][2]int64
}

func (rr *readRecorder) ReadAt(p []byte, off int64) (int, error) {
	n, err := rr.r.ReadAt(p, off)
	rr.reads = append(rr.reads, [2]int64{off, off + int64(n)})
	return n, err
}

func TestInspect_readsNativeLibrariesOnlyWhenThePageSizeCheckApplies(t *testing.T) {
	for _, tc := range []struct {
		name     string
		target   int
		policy   Policy
		wantRead bool
	}{
		{"policy off", 36, PolicyOff, false},
		{"target 34", 34, PolicyWarn, false},
		{"target 34 refuse", 34, PolicyRefuse, false},
		{"target 35 warn", 35, PolicyWarn, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := artifacttest.OrderedZip(t, t.TempDir(), "app.aab", []artifacttest.Member{
				{Name: aabBundleConfigPath},
				{Name: aabManifestPath, Data: artifacttest.ProtoManifestOf(artifacttest.Manifest{Package: "com.example.app", TargetSDK: tc.target})},
				{Name: "base/lib/arm64-v8a/libgame.so", Data: artifacttest.SharedLib(elf.ELFCLASS64, 4096)},
			})
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			rec := &readRecorder{r: bytes.NewReader(raw)}
			zr, err := zip.NewReader(rec, int64(len(raw)))
			if err != nil {
				t.Fatal(err)
			}
			lib := zr.File[2]
			start, err := lib.DataOffset()
			if err != nil {
				t.Fatal(err)
			}
			end := start + int64(lib.CompressedSize64)
			rec.reads = nil

			info := inspectZip(zr, tc.policy)

			read := false
			for _, r := range rec.reads {
				if r[0] < end && r[1] > start {
					read = true
				}
			}
			if read != tc.wantRead || (len(info.NativeLibs) > 0) != tc.wantRead {
				t.Errorf("library data read = %v, native libraries = %+v; want read %v", read, info.NativeLibs, tc.wantRead)
			}
		})
	}
}
