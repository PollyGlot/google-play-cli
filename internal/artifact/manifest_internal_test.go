package artifact

import "testing"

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
