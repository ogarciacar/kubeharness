//go:build e2e

package inference_test

import (
	"testing"
	"time"

	"github.com/ogarciacar/kubeharness"
)

const k02Requests = 100

func TestK02WeightedSplit(t *testing.T) {
	split := loadSplit(t)
	h := kubeharness.New(t)
	gc := h.InstallGateway(kubeharness.AgentGateway())
	loadKronk(t, h)
	h.Apply("testdata/k01")
	h.Apply("testdata/k02")
	h.WaitReady("kronk")
	k := watchKronk(t, h)
	gw := gc.Gateway("edge")
	gw.AwaitRoute("llm", kubeharness.RouteReady)
	k.await(t, gw, completion(t, "/v1/chat/completions", "split"), func(o observed) error {
		_, err := o.answeredByOne(split)
		return err
	})

	client := gw.Client()
	client.Timeout = 30 * time.Second
	got := map[model]int{}
	for i := 1; i <= k02Requests; i++ {
		resp, err := client.Do(completion(t, "/v1/chat/completions", "split"))
		if err != nil {
			t.Fatalf("request %d of %d: %v", i, k02Requests, err)
		}
		o, err := k.observe(resp)
		resp.Body.Close()
		if err != nil {
			t.Fatalf("request %d of %d: %v", i, k02Requests, err)
		}
		m, err := o.answeredByOne(split)
		if err != nil {
			t.Fatalf("request %d of %d: %v", i, k02Requests, err)
		}
		got[m]++
		t.Logf("request %d of %d answered by %s", i, k02Requests, m.alias)
	}
	t.Logf("split: %s", tally(split, got))
	if err := checkSplit(split, got); err != nil {
		t.Fatal(err)
	}
}
