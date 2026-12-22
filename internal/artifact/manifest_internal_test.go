package artifact

import (
	"encoding/binary"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
)

func TestManifest_readsTheValuesAapt2Accepts(t *testing.T) {
	android := func(name, value string) manifestAttr { return manifestAttr{ns: androidNS, name: name, value: value} }
	for _, c := range []struct {
		value string
		want  int
	}{{"34", 34}, {" 34 ", 34}, {"0x22", 34}, {"0X22", 34}, {"034", 34}, {"S", 0}, {"", 0}} {
		var m manifest
		m.observe("uses-sdk", []manifestAttr{android("targetSdkVersion", c.value)})
		if m.targetSDK != c.want {
			t.Errorf("targetSdkVersion %q read as %d, want %d", c.value, m.targetSDK, c.want)
		}
	}
	for _, c := range []struct {
		required string
		want     int
	}{{"false", 0}, {"False", 0}, {" FALSE ", 0}, {"true", 1}, {"", 1}} {
		var m manifest
		m.observe("uses-feature", []manifestAttr{android("name", "android.software.leanback"), android("required", c.required)})
		if len(m.requiredFeatures) != c.want {
			t.Errorf("required=%q gives %d required features, want %d", c.required, len(m.requiredFeatures), c.want)
		}
	}
}

func TestManifest_aBrokenChildKeepsTheVersionCode(t *testing.T) {
	m := artifacttest.Manifest{Package: "com.example.app", VersionCode: 142, TargetSDK: 34}
	apk := artifacttest.BinaryXMLManifestOf(m)
	for name, parse := range map[string]func() (manifest, error){
		"APK": func() (manifest, error) { return parseBinaryXMLManifest(apk[:len(apk)-40]) },
		"AAB": func() (manifest, error) {
			element := artifacttest.ProtoManifestOf(m)
			_, n := binary.Uvarint(element[1:])
			root := append(append([]byte{}, element[1+n:]...), 0x2a, 0x01, 0xff)
			return parseProtoManifest(append(binary.AppendUvarint([]byte{0x0a}, uint64(len(root))), root...))
		},
	} {
		got, err := parse()
		if err != nil || got.pkg != "com.example.app" || got.versionCode != 142 || got.targetSDK != 0 {
			t.Errorf("%s: manifest = %+v, err = %v, want the package and versionCode 142 only", name, got, err)
		}
	}
}
