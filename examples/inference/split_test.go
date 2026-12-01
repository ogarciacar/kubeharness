package inference_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

type share struct {
	m      model
	weight int
}

const k02Route = "testdata/k02/route.yaml"

type backendRef struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Weight int    `json:"weight"`
}

type routeDoc struct {
	Kind string `json:"kind"`
	Spec struct {
		Rules []struct {
			BackendRefs []backendRef `json:"backendRefs"`
		} `json:"rules"`
	} `json:"spec"`
}

func loadSplit(t *testing.T) []share {
	t.Helper()
	b, err := os.ReadFile(k02Route)
	if err != nil {
		t.Fatal(err)
	}
	var doc routeDoc
	if err := utilyaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Kind != "HTTPRoute" {
		t.Fatalf("kind %s, want HTTPRoute", doc.Kind)
	}
	if len(doc.Spec.Rules) != 1 {
		t.Fatalf("%s has %d rules, want 1", k02Route, len(doc.Spec.Rules))
	}
	refs := doc.Spec.Rules[0].BackendRefs
	split := make([]share, 0, len(refs))
	seen := map[string]bool{}
	for _, ref := range refs {
		if ref.Kind != "AgentgatewayBackend" {
			t.Fatalf("backend %s kind %s, want AgentgatewayBackend", ref.Name, ref.Kind)
		}
		if ref.Weight < 1 {
			t.Fatalf("backend %s weight %d, want at least 1", ref.Name, ref.Weight)
		}
		if seen[ref.Name] {
			t.Fatalf("backend %s is listed twice", ref.Name)
		}
		seen[ref.Name] = true
		var found model
		ok := false
		for _, m := range models {
			if m.alias == ref.Name {
				found = m
				ok = true
				break
			}
		}
		if !ok {
			t.Fatalf("backend %s has no K01 model", ref.Name)
		}
		split = append(split, share{found, ref.Weight})
	}
	if len(split) == 0 {
		t.Fatal("route has no backends")
	}
	return split
}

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

func TestK02RouteWeights(t *testing.T) {
	got := loadSplit(t)
	want := []share{{qwen, 50}, {smol, 30}, {gemma, 20}}
	if len(got) != len(want) {
		t.Fatalf("backends %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("backend %d = %s weight %d, want %s weight %d", i, got[i].m.alias, got[i].weight, want[i].m.alias, want[i].weight)
		}
	}
}

func TestSplitBands(t *testing.T) {
	split := loadSplit(t)
	for _, c := range []struct {
		s      share
		lo, hi int
	}{
		{split[0], 35, 65},
		{split[1], 17, 43},
		{split[2], 8, 32},
	} {
		if lo, hi := band(split, c.s, 100); lo != c.lo || hi != c.hi {
			t.Errorf("band(%s, 100) = %d to %d, want %d to %d", c.s.m.alias, lo, hi, c.lo, c.hi)
		}
	}
}

func TestCheckSplit(t *testing.T) {
	split := loadSplit(t)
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
		err := checkSplit(split, map[model]int{qwen: c.qwen, smol: c.smol, gemma: c.gemma})
		if (err == nil) != c.pass {
			t.Errorf("%s: checkSplit returned %v, want pass=%t", c.name, err, c.pass)
		}
	}
}

func TestSplitFalseFailureRate(t *testing.T) {
	split := loadSplit(t)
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
						got[split[i].m]++
						break
					}
					r -= w
				}
			}
			if checkSplit(split, got) == nil {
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
	split := loadSplit(t)
	m, err := observed{200, smol.id, []string{smol.label()}}.answeredByOne(split)
	if err != nil || m != smol {
		t.Errorf("smol reply: answeredByOne = %v, %v, want smol", m.alias, err)
	}
	for name, o := range map[string]observed{
		"reply names smol but kronk served qwen": {200, smol.id, []string{qwen.label()}},
		"gateway error":                          {502, "", nil},
	} {
		if _, err := o.answeredByOne(split); err == nil {
			t.Errorf("%s: answeredByOne accepted %v", name, o)
		}
	}
}
