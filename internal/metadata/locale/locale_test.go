package locale_test

import (
	"sort"
	"testing"

	"github.com/PollyGlot/google-play-cli/internal/metadata/locale"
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

func TestAll_nonEmptyAndNoDuplicates(t *testing.T) {
	all := locale.All()
	if len(all) == 0 {
		t.Fatal("All() returned an empty list")
	}
	if !sort.StringsAreSorted(all) {
		t.Errorf("All() is not sorted: %v", all)
	}
	seen := make(map[string]bool, len(all))
	for _, c := range all {
		if seen[c] {
			t.Errorf("All() contains duplicate %q", c)
		}
		seen[c] = true
		if !locale.IsKnown(c) {
			t.Errorf("All() returned %q but IsKnown(%q) = false", c, c)
		}
	}
}
