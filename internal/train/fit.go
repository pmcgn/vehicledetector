// Package train fits and evaluates the per-spot classifiers.
package train

import (
	"errors"
	"math"

	"vehicledetector/internal/detect"
)

const (
	lambda     = 0.01 // L2 penalty
	iterations = 400
	minScale   = 0.01 // avoids amplifying features that barely vary
)

// Fit trains an L2-regularised logistic regression by gradient descent with a
// backtracking line search. Both classes are weighted equally.
func Fit(x [][]float32, y []bool) (*detect.LogReg, error) {
	n := len(x)
	if n == 0 || n != len(y) {
		return nil, errors.New("no training examples")
	}
	d := len(x[0])
	var positives int
	for i, row := range x {
		if len(row) != d {
			return nil, errors.New("examples differ in length")
		}
		if y[i] {
			positives++
		}
	}
	if positives == 0 || positives == n {
		return nil, errors.New("need both occupied and empty examples")
	}

	m := &detect.LogReg{Mean: make([]float64, d), Scale: make([]float64, d), Weights: make([]float64, d)}
	for _, row := range x {
		for j, v := range row {
			m.Mean[j] += float64(v) / float64(n)
		}
	}
	for _, row := range x {
		for j, v := range row {
			diff := float64(v) - m.Mean[j]
			m.Scale[j] += diff * diff / float64(n)
		}
	}
	for j := range m.Scale {
		m.Scale[j] = math.Max(math.Sqrt(m.Scale[j]), minScale)
	}
	z := make([]float64, n*d)
	for i, row := range x {
		for j, v := range row {
			z[i*d+j] = (float64(v) - m.Mean[j]) / m.Scale[j]
		}
	}
	weight := make([]float64, n)
	for i := range weight {
		if y[i] {
			weight[i] = 0.5 / float64(positives)
		} else {
			weight[i] = 0.5 / float64(n-positives)
		}
	}

	grad := make([]float64, d)
	// loss returns the penalised loss; with a gradient it also fills grad.
	loss := func(w []float64, b float64, wantGrad bool) (float64, float64) {
		var total, gradB float64
		if wantGrad {
			clear(grad)
		}
		for i := 0; i < n; i++ {
			row := z[i*d : (i+1)*d]
			s := b
			for j, v := range row {
				s += w[j] * v
			}
			target := 0.0
			if y[i] {
				target = 1
			}
			// log(1+e^s) - target*s, computed without overflow
			total += weight[i] * (math.Max(s, 0) + math.Log1p(math.Exp(-math.Abs(s))) - target*s)
			if wantGrad {
				e := weight[i] * (1/(1+math.Exp(-s)) - target)
				gradB += e
				for j, v := range row {
					grad[j] += e * v
				}
			}
		}
		for j, v := range w {
			total += lambda / 2 * v * v
			if wantGrad {
				grad[j] += lambda * v
			}
		}
		return total, gradB
	}

	w, next := make([]float64, d), make([]float64, d)
	var b float64
	step := 1.0
	for range iterations {
		current, gradB := loss(w, b, true)
		norm := gradB * gradB
		for _, g := range grad {
			norm += g * g
		}
		if norm < 1e-10 {
			break
		}
		for ; step > 1e-12; step /= 2 {
			for j := range next {
				next[j] = w[j] - step*grad[j]
			}
			if l, _ := loss(next, b-step*gradB, false); l <= current-step/2*norm {
				break
			}
		}
		w, next = next, w
		b -= step * gradB
		step *= 2
	}
	m.Weights, m.Bias = w, b
	return m, nil
}
