package locale

import (
	"fmt"
	"slices"
)

const (
	SourceURL    = "https://support.google.com/googleplay/android-developer/answer/9844778"
	SourceReadOn = "2026-12-22"
)

var listed = []string{
	"af", "am", "ar", "az-AZ", "be", "bg", "bn-BD", "ca", "cs-CZ",
	"da-DK", "de-DE", "el-GR", "en-AU", "en-CA", "en-GB", "en-IN", "en-SG", "en-US",
	"en-ZA", "es-419", "es-ES", "es-US", "et", "eu-ES", "fa", "fa-AE", "fa-AF",
	"fa-IR", "fi-FI", "fil", "fr-CA", "fr-FR", "gl-ES", "gu", "hi-IN", "hr",
	"hu-HU", "hy-AM", "id", "is-IS", "it-IT", "iw-IL", "ja-JP", "ka-GE", "kk",
	"km-KH", "kn-IN", "ko-KR", "ky-KG", "lo-LA", "lt", "lv", "mk-MK", "ml-IN",
	"mn-MN", "mr-IN", "ms", "ms-MY", "my-MM", "ne-NP", "nl-NL", "no-NO", "pa",
	"pl-PL", "pt-BR", "pt-PT", "rm", "ro", "ru-RU", "si-LK", "sk", "sl",
	"sq", "sr", "sv-SE", "sw", "ta-IN", "te-IN", "th", "tr-TR", "uk",
	"ur", "vi", "zh-CN", "zh-HK", "zh-TW",
}

var unlisted = map[string]string{
	"de-AT": "",
	"de-CH": "",
	"fr-CH": "",
	"gu-IN": "gu",
	"he-IL": "iw-IL",
	"nb-NO": "no-NO",
	"uz":    "",
	"zu":    "",
}

func IsKnown(code string) bool {
	_, isUnlisted := unlisted[code]
	return isUnlisted || slices.Contains(listed, code)
}

func Listed() []string { return slices.Clone(listed) }

func UnlistedWarnings(codes, allowed []string) []string {
	var out []string
	for _, code := range codes {
		equivalent, isUnlisted := unlisted[code]
		if !isUnlisted || slices.Contains(allowed, code) {
			continue
		}
		msg := fmt.Sprintf("locale %q is not on Google's list of store listing languages (%s, read %s): Play may refuse it", code, SourceURL, SourceReadOn)
		if equivalent != "" {
			msg += fmt.Sprintf("; the listed code is %q", equivalent)
		}
		out = append(out, msg)
	}
	return out
}
