//go:build e2e

package inference_test

import (
	"testing"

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

	got := k.countAnswers(t, gw, split, "split", k02Requests)
	t.Logf("split: %s", tally(split, got))
	if err := checkSplit(split, got); err != nil {
		t.Fatal(err)
	}
}
