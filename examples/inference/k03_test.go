//go:build e2e

package inference_test

import (
	"testing"

	"github.com/ogarciacar/kubeharness"
)

const k03Requests = 100

// TestK03VirtualModelSplit publishes one model name, a weighted virtual
// AgentgatewayModel over three Internal models, and checks the split the way
// K02 does. testdata/k03 has no HTTPRoute, so the first answered chat is the
// readiness signal.
func TestK03VirtualModelSplit(t *testing.T) {
	name, split := loadVirtualSplit(t)
	h := kubeharness.New(t)
	gc := h.InstallGateway(kubeharness.AgentGatewayModels())
	loadKronk(t, h)
	h.Apply("testdata/k03")
	h.WaitReady("kronk")
	k := watchKronk(t, h)
	gw := gc.Gateway("edge")
	k.await(t, gw, completion(t, "/v1/chat/completions", name), func(o observed) error {
		_, err := o.answeredByOne(split)
		return err
	})

	got := k.countAnswers(t, gw, split, name, k03Requests)
	t.Logf("split: %s", tally(split, got))
	if err := checkSplit(split, got); err != nil {
		t.Fatal(err)
	}
}
