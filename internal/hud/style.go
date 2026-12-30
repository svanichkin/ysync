// Adapted from Say c6784e7 hud/geometry.go and hud/draw.go (AGPL-3.0).
package hud

import (
	"math/rand/v2"
	"sort"
	"sync"
)

// side of a frame: things are laid along it.
type side int

const (
	top side = iota
	right
	bottom
	left
)

// Style describes a frame (see generate).
type Style struct {
	cuts   [4]float64 // corner cuts in cells: top left, top right, bottom right, bottom left
	plates []plate
	rails  []plate // stretches where the gap between the two lines is filled
	teeth  []tooth
	label  float64 // where the caption plate starts along the bottom (0..1); -1 centred, -2 none
	steps  [4][]edgeStep
	traces []plate
}

// A shallow change in the silhouette, with diagonal shoulders. Depth is
// in cell widths; positive is outward, negative is a recess in the gutter.
type edgeStep struct {
	from, to, depth float64
}

type plate struct {
	side     side
	from, to float64 // along the side, 0..1 (left to right, top to bottom)
	stripes  bool
}

type tooth struct {
	side side
	at   float64 // along the side, 0..1
}

// Generate builds a frame from a seed, by these rules:
//
//   - corners: a big diagonal pair (top left and bottom right, or the other
//     two) with the rest small, or all four medium;
//   - armour plates: 2 to 4 (3 to 4 for the chat), on the top more often than
//     elsewhere, each 18 to 40% of its side, clear of the corners and of one
//     another; the first on the top is cut with hazard stripes, a bottom one
//     sometimes too;
//   - teeth: one or two groups of 2 to 4 on free stretches;
//   - the caption: under the bottom edge on the left, in the middle or on
//     the right (the chat has none: the right half of its bottom stays
//     bare for the version written under it); bottom plates keep clear of it.
//
// The same seed gives the same frame throughout a launch, including resizes.
func Generate(seed uint64, chat bool) Style {
	r := rand.New(rand.NewPCG(seed, seed^0x5851f42d4c957f2d))
	big := []float64{2.5, 3}[r.IntN(2)]
	small := []float64{0.6, 1.2}[r.IntN(2)]
	var st Style
	switch r.IntN(3) {
	case 0:
		st.cuts = [4]float64{big, small, big, small}
	case 1:
		st.cuts = [4]float64{small, big, small, big}
	default:
		m := []float64{1.4, 2}[r.IntN(2)]
		st.cuts = [4]float64{m, m, m, m}
	}
	// Unequal chamfers make the silhouette asymmetric without cutting deeply
	// into the video. The chat uses smaller cuts to keep text clear.
	for i := range st.cuts {
		st.cuts[i] *= 0.65 + r.Float64()*0.6
		if chat {
			st.cuts[i] = min(st.cuts[i], 1.1)
		}
	}
	var used [4][][2]float64 // taken stretches of each side
	free := func(s side, a, b float64) bool {
		if a < 0.08 || b > 0.92 {
			return false
		}
		for _, u := range used[s] {
			if a < u[1]+0.04 && b > u[0]-0.04 {
				return false
			}
		}
		return true
	}
	take := func(s side, a, b float64) { used[s] = append(used[s], [2]float64{a, b}) }
	st.label = -2
	if chat {
		// The version is written under the right half of the bottom.
		take(bottom, 0.5, 1)
	} else {
		switch r.IntN(3) {
		case 0:
			st.label = 0.04
			take(bottom, 0.04, 0.72)
		case 1:
			st.label = -1
			take(bottom, 0.15, 0.85)
		default:
			st.label = 0.3
			take(bottom, 0.28, 0.96)
		}
	}
	// Three densities: armour, circuitry, or a mixture. All share the same
	// silhouette grammar instead of choosing from a handful of fixed frames.
	family := r.IntN(3)
	n := 2 + r.IntN(2)
	if family == 1 {
		n = 1
	}
	// Reserve silhouette changes before placing decoration, so plates and
	// circuit lines cannot intersect the sloping shoulders of a step.
	for i, count := 0, 2+r.IntN(3); i < count; i++ {
		s := side(r.IntN(4))
		length := 0.14 + r.Float64()*0.18
		a := 0.18 + r.Float64()*(0.64-length)
		if !free(s, a, a+length) {
			continue
		}
		d := 0.3 + r.Float64()*0.35
		if r.IntN(3) == 0 {
			d = -0.25
		}
		st.steps[s] = append(st.steps[s], edgeStep{a, a + length, d})
		take(s, a, a+length)
	}
	striped := false
	for tries := 0; len(st.plates) < n && tries < 60; tries++ {
		var s side
		switch w := r.IntN(20); {
		case w < 9:
			s = top
		case w < 13:
			s = left
		case w < 17:
			s = right
		default:
			s = bottom
		}
		length := 0.18 + r.Float64()*0.22
		a := 0.08 + r.Float64()*(0.84-length)
		if !free(s, a, a+length) {
			continue
		}
		take(s, a, a+length)
		pl := plate{side: s, from: a, to: a + length}
		if !striped {
			pl.stripes, striped = true, true
		} else if s == bottom && r.IntN(3) == 0 {
			pl.stripes = true
		}
		st.plates = append(st.plates, pl)
	}
	for i, rails := 0, 1+r.IntN(2); i < rails; i++ {
		s := side(r.IntN(4))
		length := 0.25 + r.Float64()*0.3
		a := 0.08 + r.Float64()*(0.84-length)
		if !free(s, a, a+length) {
			continue
		}
		take(s, a, a+length)
		st.rails = append(st.rails, plate{side: s, from: a, to: a + length})
	}
	for tries := 0; len(st.traces) < 1+family && tries < 30; tries++ {
		s := side(r.IntN(4))
		a := 0.12 + r.Float64()*0.5
		b := a + 0.12 + r.Float64()*0.18
		if !free(s, a, b) {
			continue
		}
		take(s, a, b)
		st.traces = append(st.traces, plate{side: s, from: a, to: b})
	}
	for g, groups := 0, 1+r.IntN(2); g < groups; g++ {
		count := 2 + r.IntN(3)
		span := float64(count) * 0.045
		for tries := 0; tries < 20; tries++ {
			s := side(r.IntN(4))
			a := 0.08 + r.Float64()*(0.84-span)
			if !free(s, a, a+span) {
				continue
			}
			take(s, a, a+span)
			for i := 0; i < count; i++ {
				st.teeth = append(st.teeth, tooth{side: s, at: a + float64(i)*0.045})
			}
			break
		}
	}
	for s := range st.steps {
		sort.Slice(st.steps[s], func(i, j int) bool { return st.steps[s][i].from < st.steps[s][j].from })
	}
	return st
}

// Stretch is a stretch of a frame's side (0 top, 1 right, 2 bottom, 3
// left), From..To along it (0..1, left to right, top to bottom): what a
// frame drawn in characters takes from the window's.
type Stretch struct {
	Side     int
	From, To float64
	Striped  bool // hazard stripes cut in it
}

// Cuts are how deep the frame's corners are cut, in cells: top left, top
// right, bottom right, bottom left.
func (st Style) Cuts() [4]float64 { return st.cuts }

// Plates are the stretches of the armour plates (some striped).
func (st Style) Plates() []Stretch { return stretches(st.plates) }

// Rails are the stretches where the gap between the two lines is filled.
func (st Style) Rails() []Stretch { return stretches(st.rails) }

// Steps are the stretches where the silhouette steps out (or in, a
// recess) with diagonal shoulders.
func (st Style) Steps() []Stretch {
	var out []Stretch
	for s, steps := range st.steps {
		for _, e := range steps {
			out = append(out, Stretch{Side: s, From: e.from, To: e.to})
		}
	}
	return out
}

func stretches(ps []plate) []Stretch {
	out := make([]Stretch, len(ps))
	for i, p := range ps {
		out[i] = Stretch{Side: int(p.side), From: p.from, To: p.to, Striped: p.stripes}
	}
	return out
}

var (
	styleMu    sync.Mutex
	styleCache = map[styleKey]Style{}
)

type styleKey struct {
	seed uint64
	chat bool
}

// StyleOf returns the frame generated from seed (cached).
func StyleOf(seed uint64, chat bool) Style {
	key := styleKey{seed, chat}
	styleMu.Lock()
	defer styleMu.Unlock()
	st, ok := styleCache[key]
	if !ok {
		st = Generate(seed, chat)
		styleCache[key] = st
	}
	return st
}
func BorderStretches(seed uint64) []Stretch {
	rng := rand.New(rand.NewPCG(seed, 0xb0d3))
	var out []Stretch
	for _, side := range []int{0, 2} {
		for _, pl := range edgePlates(rng, 1) { // where they go is the same for any length
			out = append(out, Stretch{Side: side, From: pl.from, To: pl.to, Striped: pl.striped})
		}
	}
	return out
}

// edgePlate is a plate on the top or bottom line: from..to along it, its
// depth a fraction of the most, plain or striped.
type edgePlate struct {
	from, to, depth float64
	striped         bool
}

// edgePlates lays three to five plates along a line length long, apart
// from each other, one of them at least striped.
func edgePlates(rng *rand.Rand, length float64) []edgePlate {
	n := 3 + rng.IntN(3)
	slot := length / float64(n)
	var out []edgePlate
	for i := range n {
		w := slot * (0.3 + rng.Float64()*0.4)
		from := float64(i)*slot + (slot-w)*rng.Float64()
		out = append(out, edgePlate{from: from, to: from + w, depth: 0.6 + rng.Float64()*0.4, striped: rng.IntN(3) == 0})
	}
	out[rng.IntN(n)].striped = true
	return out
}
