package hud

import (
	"reflect"
	"testing"
)

func TestFrameGeometry(t *testing.T) {
	for seed := range uint64(256) {
		for _, chat := range []bool{false, true} {
			st := Generate(seed, chat)
			if seed < 5 && (!reflect.DeepEqual(StyleOf(seed, chat), st) || !reflect.DeepEqual(StyleOf(seed, chat), st)) {
				t.Fatal("cache", seed, chat)
			}
			for _, c := range st.Cuts() {
				if c <= 0 {
					t.Fatal(seed, c)
				}
			}
			for _, group := range [][]Stretch{st.Plates(), st.Rails(), st.Steps()} {
				for _, s := range group {
					if s.Side < 0 || s.Side > 3 || s.From < 0 || s.To > 1 || s.From >= s.To {
						t.Fatal(seed, s)
					}
				}
			}
		}
		edges := BorderStretches(seed)
		for _, side := range []int{0, 2} {
			count, striped, end := 0, false, 0.0
			for _, s := range edges {
				if s.Side == side {
					if s.From < end || s.To <= s.From || s.To > 1 {
						t.Fatal(seed, s)
					}
					count++
					striped = striped || s.Striped
					end = s.To
				}
			}
			if count < 3 || count > 5 || !striped {
				t.Fatal(seed, side, edges)
			}
		}
	}
}
