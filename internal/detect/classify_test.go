package detect

import "testing"

func TestDecide(t *testing.T) {
	cases := []struct {
		p    float64
		want State
	}{{0.99, Present}, {0.9, Present}, {0.89, Unknown}, {0.5, Unknown}, {0.11, Unknown}, {0.09, Absent}, {0, Absent}}
	for _, c := range cases {
		got := Decide(c.p, 0.9)
		if got.State != c.want {
			t.Fatalf("p=%v: %s, want %s", c.p, got.State, c.want)
		}
		if (got.State == Unknown) != (got.Reason == LowConfidence) {
			t.Fatalf("p=%v: reason %q", c.p, got.Reason)
		}
	}
}

func TestProbability(t *testing.T) {
	m := &LogReg{Mean: []float64{1, 0}, Scale: []float64{2, 1}, Weights: []float64{4, 0}, Bias: 0}
	if !m.Valid(2) || m.Valid(3) {
		t.Fatal("validity")
	}
	if p := m.Probability([]float32{1, 5}); p != 0.5 {
		t.Fatalf("p=%v", p)
	}
	if hi, lo := m.Probability([]float32{5, 0}), m.Probability([]float32{-3, 0}); hi < 0.99 || lo > 0.01 {
		t.Fatalf("hi=%v lo=%v", hi, lo)
	}
}
