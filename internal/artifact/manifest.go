package artifact

import (
	"strconv"
	"strings"
)

const androidNS = "http://schemas.android.com/apk/res/android"

type manifestAttr struct {
	ns    string
	name  string
	value string
}

type manifest struct {
	pkg              string
	versionCode      int
	targetSDK        int
	requiredFeatures []string
}

func (m manifest) headOnly() manifest {
	return manifest{pkg: m.pkg, versionCode: m.versionCode}
}

func versionCodeOf(attrs []manifestAttr) int {
	if n, ok := parseManifestInt(androidAttr(attrs, "versionCode")); ok && n > 0 {
		return n
	}
	return 0
}

func (m *manifest) observe(element string, attrs []manifestAttr) {
	switch element {
	case "uses-sdk":
		if n, ok := parseManifestInt(androidAttr(attrs, "targetSdkVersion")); ok && n > 0 {
			m.targetSDK = n
		}
	case "uses-feature":
		name := androidAttr(attrs, "name")
		if name == "" || strings.EqualFold(strings.TrimSpace(androidAttr(attrs, "required")), "false") {
			return
		}
		m.requiredFeatures = append(m.requiredFeatures, name)
	}
}

func androidAttr(attrs []manifestAttr, name string) string {
	for _, a := range attrs {
		if a.ns == androidNS && a.name == name {
			return a.value
		}
	}
	return ""
}

func parseManifestInt(v string) (int, bool) {
	v = strings.TrimSpace(v)
	base := 10
	if len(v) > 2 && (v[:2] == "0x" || v[:2] == "0X") {
		v, base = v[2:], 16
	}
	n, err := strconv.ParseInt(v, base, 32)
	return int(n), err == nil
}
