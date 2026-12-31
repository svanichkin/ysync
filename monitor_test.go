package main

import "testing"

func TestMonitorSeen(t *testing.T) {
	d := deviceStatus(100, map[string]string{"a": "Laptop"}, []string{"a", "b"}, []string{"a"}, nil)
	if len(d) != 2 || !d[0].Online || d[0].Name != "Laptop" || d[1].Seen != 0 || d[1].Online {
		t.Fatal(d)
	}
	d = deviceStatus(200, nil, []string{"a"}, nil, d)
	if len(d) != 1 || d[0].Online || d[0].Seen != 100 || d[0].Name != "a" {
		t.Fatal(d)
	}
}
