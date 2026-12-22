package artifact

import (
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
)

func FuzzParseBinaryXMLPackage(f *testing.F) {
	f.Add(artifacttest.BinaryXMLManifest("com.example.app", false))
	f.Add(artifacttest.BinaryXMLManifest(strings.Repeat("a.", 200)+"z", false))
	f.Add([]byte{})
	f.Add([]byte{0x03, 0x00, 0x08, 0x00})
	f.Add([]byte{0x03, 0x00, 0x08, 0x00, 0xff, 0xff, 0xff, 0xff})
	f.Add([]byte{0x03, 0x00, 0x08, 0x00, 0x10, 0x00, 0x00, 0x00, 0x01, 0x00, 0x1c, 0x00, 0xff, 0xff, 0xff, 0x7f})
	f.Add([]byte("not binary xml at all"))

	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := parseBinaryXMLManifest(b)
		pkg := m.pkg
		if err != nil {
			if pkg != "" {
				t.Errorf("parseBinaryXMLManifest returned package %q alongside error %v: a failed parse must yield no package", pkg, err)
			}
			return
		}
		if pkg == "" {
			t.Error("parseBinaryXMLManifest returned a nil error and an empty package: success must carry a value")
		}
	})
}

func FuzzParseProtoManifestPackage(f *testing.F) {
	f.Add(artifacttest.ProtoManifest("com.example.app"))
	f.Add(artifacttest.ProtoManifest(""))
	f.Add(artifacttest.ProtoManifest(strings.Repeat("a.", 200) + "z"))
	f.Add([]byte{})
	f.Add([]byte{0x0a})
	f.Add([]byte{0x0a, 0xff, 0xff, 0xff})
	f.Add([]byte{0x08, 0x01})
	f.Add([]byte{0x0b, 0x00})
	f.Add([]byte("not protobuf"))

	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := parseProtoManifest(b)
		pkg := m.pkg
		if err != nil {
			if pkg != "" {
				t.Errorf("parseProtoManifest returned package %q alongside error %v: a failed parse must yield no package", pkg, err)
			}
			return
		}
		if pkg == "" {
			t.Error("parseProtoManifest returned a nil error and an empty package: success must carry a value")
		}
	})
}

func TestFuzzSeeds_parseBackToTheirPackage(t *testing.T) {
	longPkg := strings.Repeat("a.", 200) + "z"
	if len(longPkg) <= 0x7F {
		t.Fatalf("seed package is %d bytes, need more than 127", len(longPkg))
	}
	for _, pkg := range []string{"com.example.app", longPkg} {
		if m, err := parseBinaryXMLManifest(artifacttest.BinaryXMLManifest(pkg, false)); err != nil || m.pkg != pkg {
			t.Errorf("parseBinaryXMLManifest(seed %d bytes) = %q, %v; want %q, nil", len(pkg), m.pkg, err, pkg)
		}
		if m, err := parseProtoManifest(artifacttest.ProtoManifest(pkg)); err != nil || m.pkg != pkg {
			t.Errorf("parseProtoManifest(seed %d bytes) = %q, %v; want %q, nil", len(pkg), m.pkg, err, pkg)
		}
	}
}
