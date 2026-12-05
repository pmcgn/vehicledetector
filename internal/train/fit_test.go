package train

import (
	"math/rand/v2"
	"testing"
)

// points returns noisy feature vectors whose first entry tells the class.
func point(r *rand.Rand, occupied bool, d int) []float32 {
	x := make([]float32, d)
	for j := range x {
		x[j] = float32(r.NormFloat64() * 0.1)
	}
	if occupied {
		x[0] += 1
		x[1] -= 1
	}
	return x
}

func TestFitSeparatesClasses(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var x [][]float32
	var y []bool
	for i := range 200 {
		occ := i%4 == 0 // unbalanced
		x = append(x, point(r, occ, 64))
		y = append(y, occ)
	}
	m, err := Fit(x, y)
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if p := m.Probability(point(r, true, 64)); p < 0.9 {
			t.Fatalf("occupied: %v", p)
		}
		if p := m.Probability(point(r, false, 64)); p > 0.1 {
			t.Fatalf("empty: %v", p)
		}
	}
}

func TestFitNeedsBothClasses(t *testing.T) {
	if _, err := Fit([][]float32{{1}, {2}}, []bool{true, true}); err == nil {
		t.Fatal("one class accepted")
	}
	if _, err := Fit(nil, nil); err == nil {
		t.Fatal("no data accepted")
	}
}
