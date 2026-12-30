package main

import (
	"github.com/svanichkin/ysync/internal/lang"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// The original navigation fixtures exercise the Russian UI.
	lang.Set("ru")
	os.Exit(m.Run())
}
func TestMenuLanguage(t *testing.T) {
	defer lang.Set("ru")
	for code, want := range map[string]string{"en-US": "Devices", "ru_RU.UTF-8": "Устройства", "de-AT": "Geräte", "fr-FR": "Appareils", "es-MX": "Dispositivos", "tr-TR": "Cihazlar", "uk-UA": "Пристрої"} {
		useLanguage(code)
		m := classic{home: t.TempDir(), ctx: t.Context()}
		if err := initHome(m.home); err != nil {
			t.Fatal(err)
		}
		m.init()
		if got := m.top().items[0].name; got != want {
			t.Fatalf("%s: %s", code, got)
		}
	}
}
