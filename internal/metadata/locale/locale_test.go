package locale_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/internal/metadata/locale"
)

var googleList = []string{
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

var unlistedCodes = []string{"de-AT", "de-CH", "fr-CH", "gu-IN", "he-IL", "nb-NO", "uz", "zu"}

func TestIsKnown_acceptsEveryCodeOnGooglesList(t *testing.T) {
	if len(googleList) != 86 {
		t.Fatalf("googleList holds %d codes, want the 86 of the Help page", len(googleList))
	}
	for _, code := range googleList {
		if !locale.IsKnown(code) {
			t.Errorf("IsKnown(%q) = false, want true (on Google's list)", code)
		}
	}
}

func TestIsKnown_keepsAcceptingTheUnlistedCodes(t *testing.T) {
	for _, code := range unlistedCodes {
		if !locale.IsKnown(code) {
			t.Errorf("IsKnown(%q) = false, want true (accepted since 1.x)", code)
		}
	}
}

func TestIsKnown_rejectsTyposAndFabrications(t *testing.T) {
	for _, code := range []string{
		"en_US",
		"pt-XX",
		"",
		"en-us",
		"klingon",
	} {
		if locale.IsKnown(code) {
			t.Errorf("IsKnown(%q) = true, want false", code)
		}
	}
}

func TestListed_isExactlyGooglesList(t *testing.T) {
	if got := locale.Listed(); !slices.Equal(got, googleList) {
		t.Errorf("Listed() = %v, want %v", got, googleList)
	}
}

func TestUnlistedWarnings_onlyForUnlistedCodes(t *testing.T) {
	if got := locale.UnlistedWarnings(append(locale.Listed(), "xy-ZZ"), nil); len(got) != 0 {
		t.Errorf("UnlistedWarnings(listed codes) = %v, want none", got)
	}
	got := locale.UnlistedWarnings(unlistedCodes, []string{"uz"})
	if len(got) != len(unlistedCodes)-1 {
		t.Fatalf("UnlistedWarnings = %d warning(s), want %d", len(got), len(unlistedCodes)-1)
	}
	for _, w := range got {
		if !strings.Contains(w, locale.SourceURL) || !strings.Contains(w, locale.SourceReadOn) {
			t.Errorf("warning %q does not cite its source and date", w)
		}
	}
}
