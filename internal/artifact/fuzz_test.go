package artifact

import (
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/artifacttest"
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
		pkg, err := parseBinaryXMLPackage(b)
		if err != nil {
			if pkg != "" {
				t.Errorf("parseBinaryXMLPackage returned package %q alongside error %v: a failed parse must yield no package", pkg, err)
			}
			return
		}
		if pkg == "" {
			t.Error("parseBinaryXMLPackage returned a nil error and an empty package: success must carry a value")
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
		pkg, err := parseProtoManifestPackage(b)
		if err != nil {
			if pkg != "" {
				t.Errorf("parseProtoManifestPackage returned package %q alongside error %v: a failed parse must yield no package", pkg, err)
			}
			return
		}
		if pkg == "" {
			t.Error("parseProtoManifestPackage returned a nil error and an empty package: success must carry a value")
		}
	})
}

func TestFuzzSeeds_parseBackToTheirPackage(t *testing.T) {
	longPkg := strings.Repeat("a.", 200) + "z"
	if len(longPkg) <= 0x7F {
		t.Fatalf("seed package is %d bytes, need more than 127", len(longPkg))
	}
	for _, pkg := range []string{"com.example.app", longPkg} {
		got, err := parseBinaryXMLPackage(artifacttest.BinaryXMLManifest(pkg, false))
		if err != nil || got != pkg {
			t.Errorf("parseBinaryXMLPackage(seed %d bytes) = %q, %v; want %q, nil", len(pkg), got, err, pkg)
		}
		if got, err := parseProtoManifestPackage(artifacttest.ProtoManifest(pkg)); err != nil || got != pkg {
			t.Errorf("parseProtoManifestPackage(seed %d bytes) = %q, %v; want %q, nil", len(pkg), got, err, pkg)
		}
	}
}
