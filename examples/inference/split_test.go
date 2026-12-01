package inference_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

type share struct {
	m      model
	weight int
}

var k02Split = []share{{qwen, 50}, {smol, 30}, {gemma, 20}}

// agentgateway v1.4.1 picks each request's backend at random by weight, so a
// correct split only lands near its weights. band is the expected count plus
// or minus three binomial standard deviations.
func band(split []share, s share, n int) (lo, hi int) {
	total := 0
	for _, t := range split {
		total += t.weight
	}
	p := float64(s.weight) / float64(total)
	mean := float64(n) * p
	sd := math.Sqrt(float64(n) * p * (1 - p))
	return int(math.Ceil(mean - 3*sd)), int(math.Floor(mean + 3*sd))
}

func requests(got map[model]int) int {
	n := 0
	for _, c := range got {
		n += c
	}
	return n
}

func tally(split []share, got map[model]int) string {
	n := requests(got)
	parts := make([]string, len(split))
	for i, s := range split {
		lo, hi := band(split, s, n)
		parts[i] = fmt.Sprintf("%s %d (%d to %d)", s.m.alias, got[s.m], lo, hi)
	}
	return strings.Join(parts, ", ") + fmt.Sprintf(" of %d", n)
}

func checkSplit(split []share, got map[model]int) error {
	n := requests(got)
	var errs []error
	for _, s := range split {
		if lo, hi := band(split, s, n); got[s.m] < lo || got[s.m] > hi {
			errs = append(errs, fmt.Errorf("%s answered %d of %d, want %d to %d for weight %d", s.m.alias, got[s.m], n, lo, hi, s.weight))
		}
	}
	return errors.Join(errs...)
}

func (o observed) answeredByOne(split []share) (model, error) {
	aliases := make([]string, len(split))
	for i, s := range split {
		if o.answeredBy(s.m) == nil {
			return s.m, nil
		}
		aliases[i] = s.m.alias
	}
	return model{}, fmt.Errorf("want one of %s to answer, got %v", strings.Join(aliases, ", "), o)
}

func TestSplitBands(t *testing.T) {
	for _, c := range []struct {
		s      share
		lo, hi int
	}{
		{k02Split[0], 35, 65},
		{k02Split[1], 17, 43},
		{k02Split[2], 8, 32},
	} {
		if lo, hi := band(k02Split, c.s, 100); lo != c.lo || hi != c.hi {
			t.Errorf("band(%s, 100) = %d to %d, want %d to %d", c.s.m.alias, lo, hi, c.lo, c.hi)
		}
	}
}

func TestCheckSplit(t *testing.T) {
	for _, c := range []struct {
		name              string
		qwen, smol, gemma int
		pass              bool
	}{
		{"exact weights", 50, 30, 20, true},
		{"every band at its low edge", 35, 43, 22, true},
		{"every band at its high edge", 65, 27, 8, true},
		{"qwen one under its band", 34, 43, 23, false},
		{"weights swapped", 20, 30, 50, false},
		{"route sends everything to qwen", 100, 0, 0, false},
		{"gemma never answers", 50, 50, 0, false},
	} {
		err := checkSplit(k02Split, map[model]int{qwen: c.qwen, smol: c.smol, gemma: c.gemma})
		if (err == nil) != c.pass {
			t.Errorf("%s: checkSplit returned %v, want pass=%t", c.name, err, c.pass)
		}
	}
}

func TestSplitFalseFailureRate(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	passRate := func(weights []int) float64 {
		const runs = 20000
		total := 0
		for _, w := range weights {
			total += w
		}
		passed := 0
		for range runs {
			got := map[model]int{}
			for range 100 {
				r := rng.IntN(total)
				for i, w := range weights {
					if r < w {
						got[k02Split[i].m]++
						break
					}
					r -= w
				}
			}
			if checkSplit(k02Split, got) == nil {
				passed++
			}
		}
		return float64(passed) / runs
	}
	if r := passRate([]int{50, 30, 20}); r < 0.99 {
		t.Errorf("a gateway that splits 50/30/20 passed %.4f of runs, want at least 0.99", r)
	} else {
		t.Logf("a gateway that splits 50/30/20 passed %.4f of runs", r)
	}
	if r := passRate([]int{20, 30, 50}); r > 0.001 {
		t.Errorf("a gateway that splits 20/30/50 passed %.4f of runs, want at most 0.001", r)
	}
	t.Logf("a gateway that splits 60/30/10 passed %.4f of runs", passRate([]int{60, 30, 10}))
}

func TestAnsweredByOne(t *testing.T) {
	m, err := observed{200, smol.id, []string{smol.label()}}.answeredByOne(k02Split)
	if err != nil || m != smol {
		t.Errorf("smol reply: answeredByOne = %v, %v, want smol", m.alias, err)
	}
	for name, o := range map[string]observed{
		"reply names smol but kronk served qwen": {200, smol.id, []string{qwen.label()}},
		"gateway error":                          {502, "", nil},
	} {
		if _, err := o.answeredByOne(k02Split); err == nil {
			t.Errorf("%s: answeredByOne accepted %v", name, o)
		}
	}
}
