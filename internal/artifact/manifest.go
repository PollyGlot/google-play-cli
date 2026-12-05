package artifact

import "strconv"

const androidNS = "http://schemas.android.com/apk/res/android"

type manifestAttr struct {
	ns    string
	name  string
	value string
}

type manifest struct {
	pkg              string
	targetSDK        int
	requiredFeatures []string
}

func (m *manifest) observe(element string, attrs []manifestAttr) {
	switch element {
	case "uses-sdk":
		if n, err := strconv.Atoi(androidAttr(attrs, "targetSdkVersion")); err == nil && n > 0 {
			m.targetSDK = n
		}
	case "uses-feature":
		name := androidAttr(attrs, "name")
		if name == "" || androidAttr(attrs, "required") == "false" {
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
