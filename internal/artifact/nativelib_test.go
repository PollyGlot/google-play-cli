package artifact_test

import (
	"bytes"
	"debug/elf"
	"errors"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/artifact"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

const pkg = "com.example.app"

type libsFixture struct {
	apk    bool
	target int
	config []byte
	libs   []artifacttest.Member
}

func (fx libsFixture) build(t *testing.T) string {
	t.Helper()
	if fx.apk {
		manifest := artifacttest.Member{Name: "AndroidManifest.xml", Data: artifacttest.BinaryXMLManifestOf(artifacttest.Manifest{Package: pkg, TargetSDK: fx.target})}
		return artifacttest.OrderedZip(t, t.TempDir(), "app.apk", append([]artifacttest.Member{manifest}, fx.libs...))
	}
	return artifacttest.OrderedZip(t, t.TempDir(), "app.aab", append([]artifacttest.Member{
		{Name: "BundleConfig.pb", Data: fx.config},
		{Name: "base/manifest/AndroidManifest.xml", Data: artifacttest.ProtoManifestOf(artifacttest.Manifest{Package: pkg, TargetSDK: fx.target})},
	}, fx.libs...))
}

func bundleWithLibs(t *testing.T, target int, libs ...artifacttest.Member) string {
	t.Helper()
	return libsFixture{target: target, libs: libs}.build(t)
}

func apkWithLibs(t *testing.T, target int, libs ...artifacttest.Member) string {
	t.Helper()
	return libsFixture{apk: true, target: target, libs: libs}.build(t)
}

func pageSizeFindings(t *testing.T, path string) []artifact.Finding {
	t.Helper()
	err := artifact.Verify(&bytes.Buffer{}, path, artifact.Expect{Package: pkg}, artifact.Options{Policy: artifact.PolicyRefuse, Now: afterDeadline})
	if err == nil {
		return nil
	}
	var pe *artifact.PolicyError
	if !errors.As(err, &pe) {
		t.Fatalf("Verify: %v, want nil or *artifact.PolicyError", err)
	}
	var out []artifact.Finding
	for _, f := range pe.Findings {
		if f.Code == exit.CodeNativeLibNot16KBAligned {
			out = append(out, f)
		}
	}
	return out
}

var (
	lib4K  = artifacttest.SharedLib(elf.ELFCLASS64, 16384, 4096)
	lib16K = artifacttest.SharedLib(elf.ELFCLASS64, 16384, 16384, 65536)
	lib32  = artifacttest.SharedLib(elf.ELFCLASS32, 4096)
)

func TestPageSize_flagsEach4KBLibraryByPathAndABI(t *testing.T) {
	for _, tc := range []struct {
		name string
		fx   libsFixture
		want []string
	}{
		{"aab every module", libsFixture{target: 36, libs: []artifacttest.Member{
			{Name: "base/lib/arm64-v8a/libgame.so", Data: lib4K},
			{Name: "feature/lib/x86_64/libcodec.so", Data: lib4K},
			{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K},
			{Name: "base/lib/armeabi-v7a/libold.so", Data: lib32},
			{Name: "base/lib/x86/libold.so", Data: lib32},
			{Name: "base/assets/lib/arm64-v8a/x.so", Data: lib4K},
			{Name: "base/lib/arm64-v8a/notalib.txt", Data: lib4K},
			{Name: "base/lib/arm64-v8a/sub/libin.so", Data: lib4K},
		}}, []string{"base/lib/arm64-v8a/libgame.so (arm64-v8a)", "feature/lib/x86_64/libcodec.so (x86_64)"}},
		{"apk compressed", libsFixture{apk: true, target: 36, libs: []artifacttest.Member{
			{Name: "lib/arm64-v8a/libgame.so", Data: lib4K},
			{Name: "lib/x86_64/libfine.so", Data: lib16K},
			{Name: "lib/armeabi-v7a/libold.so", Data: lib32},
		}}, []string{"lib/arm64-v8a/libgame.so (arm64-v8a)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pageSizeFindings(t, tc.fx.build(t))
			if len(got) != len(tc.want) {
				t.Fatalf("findings = %+v, want one per library in %q", got, tc.want)
			}
			joined := ""
			for _, f := range got {
				joined += f.Message + "\n"
			}
			for _, w := range tc.want {
				if !strings.Contains(joined, w) {
					t.Errorf("findings %q do not name %q", joined, w)
				}
			}
			if !strings.Contains(joined, "aligned to 4096 bytes") || !strings.Contains(joined, "2027-02-01") {
				t.Errorf("findings %q do not give the alignment and the deadline", joined)
			}
		})
	}
}

func TestPageSize_16KBLibrariesAndOldTargetsAreSilent(t *testing.T) {
	for _, tc := range []struct {
		name string
		fx   libsFixture
	}{
		{"aab 16 KB", libsFixture{target: 36, libs: []artifacttest.Member{{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}}}},
		{"aab target 34 with a 4 KB library", libsFixture{target: 34, libs: []artifacttest.Member{{Name: "base/lib/arm64-v8a/libgame.so", Data: lib4K}}}},
		{"apk target 34 with a misaligned stored 4 KB library", libsFixture{apk: true, target: 34, libs: []artifacttest.Member{{Name: "lib/arm64-v8a/libgame.so", Data: lib4K, Stored: true}}}},
		{"apk 16 KB stored on a 16 KB boundary", libsFixture{apk: true, target: 35, libs: []artifacttest.Member{{Name: "lib/arm64-v8a/libfine.so", Data: lib16K, Stored: true, Align: 16384}}}},
		{"apk 32-bit only", libsFixture{apk: true, target: 35, libs: []artifacttest.Member{{Name: "lib/armeabi-v7a/libold.so", Data: lib32, Stored: true}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pageSizeFindings(t, tc.fx.build(t)); len(got) != 0 {
				t.Fatalf("findings = %+v, want none", got)
			}
		})
	}
}

func TestPageSize_flagsAStoredAPKLibraryOffA16KBBoundary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		member artifacttest.Member
		want   []string
	}{
		{"16 KB ELF at a 4 KB offset", artifacttest.Member{Name: "lib/arm64-v8a/libfine.so", Data: lib16K, Stored: true, Align: 4096},
			[]string{"stored uncompressed at zip offset", "off a 16 KB boundary"}},
		{"4 KB ELF at a 4 KB offset", artifacttest.Member{Name: "lib/x86_64/libgame.so", Data: lib4K, Stored: true, Align: 4096},
			[]string{"aligned to 4096 bytes", "off a 16 KB boundary", "(x86_64)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pageSizeFindings(t, apkWithLibs(t, 35, tc.member))
			if len(got) != 1 {
				t.Fatalf("findings = %+v, want exactly one for %s", got, tc.member.Name)
			}
			for _, w := range append(tc.want, tc.member.Name) {
				if !strings.Contains(got[0].Message, w) {
					t.Errorf("finding %q does not contain %q", got[0].Message, w)
				}
			}
		})
	}
}

func TestPageSize_aStoredAABLibraryIsNotOffsetChecked(t *testing.T) {
	path := bundleWithLibs(t, 35, artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K, Stored: true, Align: 4096})
	if got := pageSizeFindings(t, path); len(got) != 0 {
		t.Fatalf("findings = %+v, want none: a zip offset inside an AAB does not carry over to the APKs Google Play generates", got)
	}
}

func TestPageSize_unreadableELFIsANoteNeverARefusal(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"not ELF", []byte("definitely not an ELF file"), "not an ELF file"},
		{"32-bit in a 64-bit ABI", lib32, "not a 64-bit ELF file"},
		{"truncated", lib16K[:80], "program headers lie past"},
		{"no PT_LOAD", artifacttest.SharedLib(elf.ELFCLASS64), "no PT_LOAD segment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := bundleWithLibs(t, 36, artifacttest.Member{Name: "base/lib/arm64-v8a/libodd.so", Data: tc.data})
			var stderr bytes.Buffer
			if err := artifact.Verify(&stderr, path, artifact.Expect{Package: pkg}, artifact.Options{Policy: artifact.PolicyRefuse, Now: afterDeadline}); err != nil {
				t.Fatalf("Verify: %v, want a note, not a refusal", err)
			}
			for _, w := range []string{"NOTE: artifact preflight", "base/lib/arm64-v8a/libodd.so", tc.want, "16 KB page alignment not checked"} {
				if !strings.Contains(stderr.String(), w) {
					t.Errorf("stderr %q does not contain %q", stderr.String(), w)
				}
			}
		})
	}
}

func TestPageSize_warnsOrRefusesThroughThePolicy(t *testing.T) {
	path := bundleWithLibs(t, 36, artifacttest.Member{Name: "base/lib/arm64-v8a/libgame.so", Data: lib4K})
	want := artifact.Expect{Package: pkg}

	var stderr bytes.Buffer
	if err := artifact.Verify(&stderr, path, want, artifact.Options{Policy: artifact.PolicyWarn, Now: afterDeadline}); err != nil {
		t.Fatalf("warn: %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: [NATIVE_LIB_NOT_16KB_ALIGNED]") {
		t.Errorf("stderr %q, want the coded warning", stderr.String())
	}

	err := artifact.Verify(&bytes.Buffer{}, path, want, artifact.Options{Policy: artifact.PolicyRefuse, Now: afterDeadline})
	var pe *artifact.PolicyError
	if !errors.As(err, &pe) {
		t.Fatalf("refuse: %v, want *artifact.PolicyError", err)
	}
	if d := exit.Classify(err); d.ExitCode != 20 || d.Code != exit.CodeNativeLibNot16KBAligned {
		t.Errorf("Classify = %d/%s, want 20/%s", d.ExitCode, d.Code, exit.CodeNativeLibNot16KBAligned)
	}

	stderr.Reset()
	if err := artifact.Verify(&stderr, path, want, artifact.Options{Now: afterDeadline}); err != nil || stderr.Len() != 0 {
		t.Errorf("policy off: %v, stderr %q; want silence", err, stderr.String())
	}
}

func TestPageSize_flagsABundleWhoseConfigAlignsUncompressedLibrariesBelow16KB(t *testing.T) {
	on := func(version string, alignment uint64) []byte {
		return artifacttest.BundleConfigOf(artifacttest.BundleConfig{Bundletool: version, UncompressSet: true, Uncompress: true, Alignment: alignment})
	}
	for _, tc := range []struct {
		name   string
		config []byte
		want   string
	}{
		{"PAGE_ALIGNMENT_4K", on("1.18.3", 1), "built by bundletool 1.18.3"},
		{"unspecified alignment before bundletool 1.17.0", on("1.16.0", 0), "bundletool 1.16.0"},
		{"unspecified alignment on a 1.17.0 pre-release", on("1.17.0-alpha01", 0), "bundletool 1.17.0-alpha01"},
		{"uncompression left to the 1.11.4 default", artifacttest.BundleConfigOf(artifacttest.BundleConfig{Bundletool: "1.11.4"}), "bundletool 1.11.4"},
		{"unknown alignment", on("1.18.3", 9), "bundletool 1.18.3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := libsFixture{target: 35, config: tc.config, libs: []artifacttest.Member{
				{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K},
				{Name: "feature/lib/x86_64/libalso.so", Data: lib16K},
			}}.build(t)
			got := pageSizeFindings(t, path)
			if len(got) != 1 {
				t.Fatalf("findings = %+v, want exactly one for BundleConfig.pb", got)
			}
			for _, w := range []string{"BundleConfig.pb", tc.want, "64-bit native libraries (2)", "4096-byte zip alignment", "2027-02-01", "AGP 8.5.1"} {
				if !strings.Contains(got[0].Message, w) {
					t.Errorf("finding %q does not contain %q", got[0].Message, w)
				}
			}
		})
	}
}

func TestPageSize_bundleConfigsThatKeep16KBAreSilent(t *testing.T) {
	cfg := func(c artifacttest.BundleConfig) []byte { return artifacttest.BundleConfigOf(c) }
	for _, tc := range []struct {
		name   string
		target int
		config []byte
		lib    artifacttest.Member
	}{
		{"PAGE_ALIGNMENT_16K", 35, cfg(artifacttest.BundleConfig{Bundletool: "1.16.0", UncompressSet: true, Uncompress: true, Alignment: 2}), artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
		{"PAGE_ALIGNMENT_64K", 35, cfg(artifacttest.BundleConfig{Bundletool: "1.16.0", UncompressSet: true, Uncompress: true, Alignment: 3}), artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
		{"unspecified alignment from bundletool 1.17.0", 35, cfg(artifacttest.BundleConfig{Bundletool: "1.17.0", UncompressSet: true, Uncompress: true}), artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
		{"empty config", 35, nil, artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
		{"compressed libraries", 35, cfg(artifacttest.BundleConfig{Bundletool: "1.15.6", UncompressSet: true, Alignment: 1}), artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
		{"compressed by the 0.5.0 default", 35, cfg(artifacttest.BundleConfig{Bundletool: "0.5.0"}), artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
		{"32-bit libraries only", 35, cfg(artifacttest.BundleConfig{Bundletool: "1.15.6", UncompressSet: true, Uncompress: true, Alignment: 1}), artifacttest.Member{Name: "base/lib/armeabi-v7a/libold.so", Data: lib32}},
		{"target 34", 34, cfg(artifacttest.BundleConfig{Bundletool: "1.15.6", UncompressSet: true, Uncompress: true, Alignment: 1}), artifacttest.Member{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := libsFixture{target: tc.target, config: tc.config, libs: []artifacttest.Member{tc.lib}}.build(t)
			if got := pageSizeFindings(t, path); len(got) != 0 {
				t.Fatalf("findings = %+v, want none", got)
			}
		})
	}
}

func TestPageSize_unreadableBundleConfigIsANoteNeverARefusal(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config []byte
		want   string
	}{
		{"malformed protobuf", []byte{0x12, 0x7f}, "malformed protobuf"},
		{"bundletool version not a version", artifacttest.BundleConfigOf(artifacttest.BundleConfig{Bundletool: "next"}), `bundletool version "next"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := libsFixture{target: 36, config: tc.config, libs: []artifacttest.Member{{Name: "base/lib/arm64-v8a/libfine.so", Data: lib16K}}}.build(t)
			var stderr bytes.Buffer
			if err := artifact.Verify(&stderr, path, artifact.Expect{Package: pkg}, artifact.Options{Policy: artifact.PolicyRefuse, Now: afterDeadline}); err != nil {
				t.Fatalf("Verify: %v, want a note, not a refusal", err)
			}
			for _, w := range []string{"NOTE: artifact preflight: could not read BundleConfig.pb", tc.want, "not checked"} {
				if !strings.Contains(stderr.String(), w) {
					t.Errorf("stderr %q does not contain %q", stderr.String(), w)
				}
			}
		})
	}
}
