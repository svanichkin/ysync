//go:build !darwin

package daemon

func previousExit(home string) string { return "" }
