package lang

import (
	"testing"
	"testing/fstest"
)

func TestLocalizedFallback(t *testing.T) {
	defer current.Store(current.Load())
	UseSystem()
	if !Set("ru") {
		t.Fatal("ru")
	}
	texts := Load(fstest.MapFS{"texts/en.json": {Data: []byte(`{"Name":"Name %s","Only":"Only"}`)}, "texts/ru.json": {Data: []byte(`{"Name":"Имя %s"}`)}})
	if texts.T("Name", "A") != "Имя A" || texts.T("Only") != "Only" || texts.T("Unknown") != "" || T("CheckName") == "" {
		t.Fatal("translation fallback")
	}
	if Set("xx-XX") || Language() != "ru" {
		t.Fatal(Language())
	}
}
