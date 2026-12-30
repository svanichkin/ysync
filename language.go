package main

import "github.com/svanichkin/ysync/internal/lang"

func useLanguage(tag string) {
	if !lang.Set(tag) {
		lang.UseSystem()
	}
}
func tr(key lang.Key) string { return lang.T(key) }
