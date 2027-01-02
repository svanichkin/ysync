package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
	"github.com/svanichkin/ysync/internal/lang"
	"github.com/svanichkin/ysync/internal/profile"
)

func TestMain(m *testing.M) {
	// The original navigation fixtures exercise the Russian UI.
	lang.Set("ru")
	os.Exit(m.Run())
}
func TestMenuLanguage(t *testing.T) {
	defer lang.Set("ru")
	for code, want := range map[string]string{"en-US": "Devices", "ru_RU.UTF-8": "Устройства", "de-AT": "Geräte", "fr-FR": "Appareils", "es-MX": "Dispositivos", "tr-TR": "Cihazlar", "uk-UA": "Пристрої"} {
		UseLanguage(code)
		m := classic{home: t.TempDir(), ctx: t.Context()}
		if err := profile.InitHome(m.home); err != nil {
			t.Fatal(err)
		}
		m.init()
		if got := m.top().items[0].name; got != want {
			t.Fatalf("%s: %s", code, got)
		}
	}
}

func TestAllMenuLocales(t *testing.T) {
	defer lang.Set("ru")
	home := t.TempDir()
	if err := profile.InitHome(home); err != nil {
		t.Fatal(err)
	}
	for _, code := range lang.Supported() {
		if !lang.Set(code) || lang.Language() != code {
			t.Fatal(code)
		}
		m := classic{home: home, ctx: t.Context()}
		m.init()
		if m.top().items[0].name != lang.Own().In(code)["Devices"] {
			t.Fatal(code)
		}
		for key, label := range lang.Own().In(code) {
			for _, w := range []int{12, 37, 72} {
				lines := wrap(label, w)
				if strings.Join(lines, "") != label {
					t.Errorf("%s: %s lost text", code, key)
				}
				for _, line := range lines {
					if uniseg.StringWidth(line) > w {
						t.Errorf("%s: %s too wide", code, key)
					}
				}
			}
		}
		const userTitle = "Photos 写真 Фото"
		cfg := profile.Config{Groups: profile.GroupMap{"peer": {"g": profile.SyncGroup{Title: userTitle, Revision: 1}}}}
		if got := m.syncMenu(cfg, "peer").items[0].name; got != userTitle {
			t.Fatal(code, got)
		}
	}
}
