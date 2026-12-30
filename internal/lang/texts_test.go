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
	SetLanguages("unknown,zh-TW,ru_RU.UTF-8,en-US")
	if Language() != "ru" {
		t.Fatal(Language())
	}
	Set("en-GB")
	if Language() != "en" {
		t.Fatal(Language())
	}
}
