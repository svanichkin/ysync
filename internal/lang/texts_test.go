package lang

import (
	"regexp"
	"slices"
	"testing"
)

func TestTranslations(t *testing.T) {
	format := regexp.MustCompile("%[a-z]")
	for _, code := range Supported() {
		table := Own().In(code)
		for k, en := range Own().In("en") {
			if table[k] == "" || !slices.Equal(format.FindAllString(table[k], -1), format.FindAllString(en, -1)) {
				t.Errorf("%s %s: %q", code, k, table[k])
			}
		}
	}
}
func TestPreferences(t *testing.T) {
	defer Set("en")
	SetLanguages("unknown,xx-XX,ru_RU.UTF-8,en-US")
	if Language() != "ru" {
		t.Fatal(Language())
	}
	for tag, want := range map[string]string{"zh_TW.UTF-8": "zh-Hant", "zh-Hant-HK": "zh-Hant", "zh-CN": "zh", "pt-BR": "pt", "no-NO": "nb", "nn": "nb", "ja_JP": "ja"} {
		if Match(tag) != want {
			t.Fatal(tag, Match(tag))
		}
	}
	Set("en-GB")
	if Language() != "en" {
		t.Fatal(Language())
	}
}
