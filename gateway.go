package kubeharness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"k8s.io/client-go/dynamic"

	"github.com/ogarciacar/kubeharness/internal/gateway"
	"github.com/ogarciacar/kubeharness/internal/kube"
	"github.com/ogarciacar/kubeharness/internal/profile"
	"github.com/ogarciacar/kubeharness/internal/trace"
)

const gatewayTimeout = readyTimeout

const (
	routeTimeout    = time.Minute
	responseTimeout = time.Minute
	probeTimeout    = time.Minute
)

// GatewayClass is the GatewayClass that every gateway profile creates. Use it
// as gatewayClassName in Gateway manifests, and the same manifests work under
// every profile.
const GatewayClass = profile.GatewayClass

const installTimeout = 4 * time.Minute

// GatewayProfile is a Gateway API controller with every version pinned: the
// Gateway API CRDs, the controller, and its images. Get one from a
// constructor such as EnvoyGateway. The zero GatewayProfile is not a profile,
// and InstallGateway rejects it.
type GatewayProfile struct{ r *profile.Recipe }

// EnvoyGateway is the gateway-api profile: Envoy Gateway on the Gateway API
// standard channel, configured so Gateways get an address on Kind.
func EnvoyGateway() GatewayProfile { return GatewayProfile{profile.EnvoyGateway()} }

// AgentGateway is the gateway-agentgateway profile: agentgateway's own
// controller on the shared Gateway API standard channel, configured so
// Gateways get an address on Kind. Manifests that work under EnvoyGateway
// work under AgentGateway unchanged, as far as the Gateway API contract goes.
func AgentGateway() GatewayProfile { return GatewayProfile{profile.AgentGateway()} }

// AgentGatewayModels is the gateway-agentgateway-models profile: AgentGateway
// with the same pins, plus the AgentgatewayModel API turned on. A listener
// that allows kind AgentgatewayModel then serves /v1/chat/completions for the
// models attached to it, with no HTTPRoute. Under AgentGateway that listener
// stays ResolvedRefs=False with reason InvalidRouteKinds.
func AgentGatewayModels() GatewayProfile { return GatewayProfile{profile.AgentGatewayModels()} }

// Name is the profile's name, such as "gateway-api", as the report line shows
// it. It is empty for the zero GatewayProfile.
func (p GatewayProfile) Name() string {
	if p.r == nil {
		return ""
	}
	return p.r.Name
}

// GatewayController is the gateway controller that InstallGateway put in a
// Harness's cluster. It is ready to serve Gateways of class GatewayClass.
type GatewayController struct {
	h  *Harness
	r  *profile.Recipe
	cl gateway.Cluster
}

// InstallGateway installs p into the cluster and returns when the controller
// can serve Gateways: the Gateway API CRDs and the controller's CRDs are
// established, the controller is rolled out, and GatewayClass kubeharness is
// Accepted. The manifests are embedded in this module, so the install needs no
// Helm and no network beyond the controller images kubelet pulls.
//
// The install has 4 minutes, less if go test -timeout ends sooner. On failure
// the test stops with what blocked it: the CRDs that are not established, the
// controller's rollout state and Pod logs, or the GatewayClass conditions with
// the controller's logs. On success the report line gains the profile name
// and the install time.
//
// A cluster holds one gateway profile. Calling InstallGateway again with the
// same profile returns the same controller and installs nothing; calling it
// with a different profile fails the test.
func (h *Harness) InstallGateway(p GatewayProfile) *GatewayController {
	h.t.Helper()
	s, ret := traceCall(h.t, h.rec, trace.FnInstallGateway, p.Name())
	defer ret()
	if p.r == nil {
		h.t.Fatalf("kubeharness: install gateway: zero GatewayProfile; use a constructor such as kubeharness.EnvoyGateway() or kubeharness.AgentGateway()")
	}
	if h.gateway != nil {
		if h.gateway.r == p.r {
			return h.gateway
		}
		h.t.Fatalf("kubeharness: install gateway %s: cluster %s already has gateway profile %s, and a cluster holds one", p.r.Name, h.name, h.gateway.r.Name)
	}
	if p.r.Pins.LoadImages {
		h.loadPinnedImages(p.r.Pins.Images)
	}
	ctx, evidence, cancel := h.op(s, installTimeout)
	defer cancel()
	began := time.Now()
	if err := h.install(ctx, evidence, h.rest, h.client, p.r); err != nil {
		h.fatalf(ctx, "kubeharness: install gateway %s failed after %s: %v", p.r.Name, time.Since(began).Round(time.Second), err)
	}
	h.env.RecordProfile(p.r.Name, time.Since(began))
	dyn, err := dynamic.NewForConfig(h.rest)
	if err != nil {
		h.t.Fatalf("kubeharness: install gateway %s: client: %v", p.r.Name, err)
	}
	h.gateway = &GatewayController{h: h, r: p.r, cl: gateway.Cluster{
		Config:         h.rest,
		Kube:           h.client,
		Dynamic:        dyn,
		Class:          GatewayClass,
		Controller:     p.r.ControllerName,
		ControllerPods: controllerRefs(p.r.Controllers),
		Kinds:          p.r.Kinds,
	}}
	return h.gateway
}

// Gateway waits until the Gateway named ref ("[namespace/]name", default
// "default") can take traffic from this test, and returns a handle to it.
//
// It returns when the Gateway is Accepted and Programmed for its current
// generation, its status address is the ClusterIP of exactly one Service,
// that Service exposes every listener port, and a loopback port-forward to a
// ready Pod behind it is up for each listener port. A Gateway that does not
// exist, or whose gatewayClassName is not GatewayClass, fails at once. Any
// other unmet condition fails after 3 minutes with the last observation and
// the Gateway's evidence.
//
// Every call returns a new handle with its own forwards, which stop when the
// test ends.
func (c *GatewayController) Gateway(ref string) *Gateway {
	h := c.h
	h.t.Helper()
	s, ret := traceCall(h.t, h.rec, trace.FnGateway, ref)
	defer ret()
	gw := h.ref("gateway", ref)
	ctx, evidence, cancel := h.op(s, gatewayTimeout)
	defer cancel()
	target, d, err := gateway.Attach(ctx, evidence, c.cl, gw, forwardTimeout)
	if err != nil {
		h.fatalf(ctx, "kubeharness: gateway %s: %v", gw, err)
	}
	h.t.Cleanup(func() {
		if err := d.Close(); err != nil {
			h.t.Logf("kubeharness: gateway %s forwards ended with: %v", gw, err)
		}
	})
	return &Gateway{c: c, target: target, transport: gateway.Transport(d), root: s.Root()}
}

// Gateway is one Gateway resource as a test reaches it: through its status
// address, the Service behind it, and loopback port-forwards to that
// Service's Pods. Get one from GatewayController.Gateway.
type Gateway struct {
	c         *GatewayController
	target    gateway.Target
	transport *http.Transport
	root      *trace.Scope
}

// Client returns an HTTP client whose every connection goes to the Gateway,
// whatever the URL host. The URL's port picks the listener. The URL host
// becomes the Host header and, for https, the SNI name, as curl --connect-to
// does. A URL port the Gateway has no listener for fails in Do. The client
// sets no Timeout. Set one on the returned value if a test needs it.
//
// Client is safe to call and use from any goroutine. Its connections fail
// once the test ends.
func (g *Gateway) Client() *http.Client {
	return &http.Client{Transport: g.root.RoundTripper(g.transport, trace.ViaClient)}
}

// AwaitRoute waits until the HTTPRoute named ref ("[namespace/]name", default
// "default") has status from this Gateway's controller, for this Gateway, for
// the route's current generation, and check accepts that status. Status
// written for an earlier generation never reaches check.
//
// Once the status matches the route generation, check is the only goal.
// Applying or deleting a ReferenceGrant does not change the route generation.
// The next AwaitRoute still polls until its check accepts the new conditions.
//
// A route that does not exist, has no parentRef to this Gateway, or has two
// status parents for this Gateway and this controller, fails at once.
// Otherwise AwaitRoute fails after 1 minute with check's last error, the
// route's conditions, and the Gateway's evidence.
func (g *Gateway) AwaitRoute(ref string, check func(RouteStatus) error) {
	h := g.c.h
	h.t.Helper()
	s, ret := traceCall(h.t, h.rec, trace.FnAwaitRoute, ref)
	defer ret()
	route := h.ref("route", ref)
	ctx, evidence, cancel := h.op(s, routeTimeout)
	defer cancel()
	err := gateway.AwaitRoute(ctx, evidence, g.c.cl, g.target, route, func(cs gateway.Conditions) error {
		return check(routeStatus(cs))
	})
	if err != nil {
		h.fatalf(ctx, "kubeharness: await route %s on gateway %s: %v", route, g.target.Gateway, err)
	}
}

// AwaitResponse sends req through the Gateway every 250ms until check accepts
// a response, and fails the test after 1 minute with the last attempt's status
// line or transport error, the head of its body, check's last error, and the
// Gateway's evidence. Each attempt sends a fresh clone of req with a 5s limit,
// so req may be reused afterwards. A req whose body cannot be replayed (GetBody
// is nil) fails at once. check sees the response with its body buffered, up to
// 1 MiB. It need not close the body. The error includes the status line the
// proxy sent.
// AwaitProbe runs probe through the Gateway every 250ms until it returns nil,
// and fails the test after 1 minute with probe's last error and the Gateway's
// evidence. Use it when one check needs several requests that belong
// together, such as a protocol session. For one request, use AwaitResponse.
//
// Each attempt gets a fresh client and a context that ends after 5s. Every
// connection the client opened, including a re-forward it is dialing, ends
// with the attempt, so probe must not keep the client or anything built on it.
// probe may replace the client's Transport with one that wraps it, for example
// to add headers. The client sends every connection to the Gateway whatever
// the URL host, exactly as Client does.
//
// The failure quotes probe's error as the attempt's whole description. Put
// what the Gateway answered in that error. The failure does not quote the
// requests probe sent.
func (g *Gateway) AwaitProbe(probe func(ctx context.Context, c *http.Client) error) {
	h := g.c.h
	h.t.Helper()
	s, ret := traceCall(h.t, h.rec, trace.FnAwaitProbe, g.target.Gateway.String())
	defer ret()
	ctx, evidence, cancel := h.op(s, probeTimeout)
	defer cancel()
	if err := gateway.AwaitProbe(ctx, evidence, g.c.cl, g.target, g.transport, probe); err != nil {
		h.fatalf(ctx, "kubeharness: await probe on gateway %s: %v", g.target.Gateway, err)
	}
}

func (g *Gateway) AwaitResponse(req *http.Request, check func(*http.Response) error) {
	h := g.c.h
	h.t.Helper()
	s, ret := traceCall(h.t, h.rec, trace.FnAwaitResponse, req.Method+" "+trace.URL(req.URL))
	defer ret()
	ctx, evidence, cancel := h.op(s, responseTimeout)
	defer cancel()
	if err := gateway.AwaitResponse(ctx, evidence, g.c.cl, g.target, g.transport, req, check); err != nil {
		h.fatalf(ctx, "kubeharness: await response %s %s on gateway %s: %v", req.Method, req.URL, g.target.Gateway, err)
	}
}

// RouteStatus is what one Gateway's controller says about one HTTPRoute
// attached to that Gateway, for the route's current generation.
// routeStatus is the only constructor. RouteReady rejects any other value.
type RouteStatus struct {
	// Accepted says whether the Gateway accepted the route, for example
	// False with reason NotAllowedByListeners.
	Accepted Condition
	// ResolvedRefs says whether every backendRef resolved, for example False
	// with reason RefNotPermitted or BackendNotFound.
	ResolvedRefs Condition
	fromWait     bool
}

// Condition is one status condition. Status is "True", "False", "Unknown",
// or "" when the controller did not report the condition at all.
type Condition struct{ Status, Reason, Message string }

// RouteReady accepts a route the Gateway accepted and whose backendRefs all
// resolved. Its error names each condition that is not True, with its reason
// and message.
func RouteReady(s RouteStatus) error {
	if !s.fromWait {
		return errors.New("RouteStatus was not observed by AwaitRoute")
	}
	var bad []string
	for _, c := range []struct {
		name string
		cond Condition
	}{
		{name: "Accepted", cond: s.Accepted},
		{name: "ResolvedRefs", cond: s.ResolvedRefs},
	} {
		if c.cond.Status == "True" {
			continue
		}
		if c.cond.Status == "" {
			bad = append(bad, c.name+" not reported")
			continue
		}
		bad = append(bad, fmt.Sprintf("%s=%s reason=%s: %s", c.name, c.cond.Status, c.cond.Reason, c.cond.Message))
	}
	if len(bad) == 0 {
		return nil
	}
	return errors.New(strings.Join(bad, "; "))
}

func routeStatus(cs gateway.Conditions) RouteStatus {
	pick := func(t string) Condition {
		c, _ := cs.Get(t)
		return Condition{Status: c.Status, Reason: c.Reason, Message: c.Message}
	}
	return RouteStatus{Accepted: pick("Accepted"), ResolvedRefs: pick("ResolvedRefs"), fromWait: true}
}

func controllerRefs(ds []profile.Deployment) []kube.Ref {
	out := make([]kube.Ref, len(ds))
	for i, d := range ds {
		out[i] = kube.Ref{Namespace: d.Namespace, Name: d.Name}
	}
	return out
}

// loadPinnedImages docker-pulls each ref and copies it into the Kind nodes.
// Kind's containerd cannot always resolve multi-arch index digests on
// cr.agentgateway.dev; loading from the local daemon avoids that pull path.
// Pulls retry: that registry intermittently returns 5xx mid-blob (CI saw 522).
func (h *Harness) loadPinnedImages(images []string) {
	h.t.Helper()
	for _, img := range images {
		if err := pullImage(img); err != nil {
			h.t.Fatalf("kubeharness: pull image %s: %v", img, err)
		}
		h.LoadImage(img)
	}
}

const pullAttempts = 5

// pullImage runs docker pull, retrying transient registry failures. A digest-
// pinned ref already present locally skips the network.
func pullImage(img string) error {
	if exec.Command("docker", "image", "inspect", img).Run() == nil {
		return nil
	}
	var last error
	var lastOut []byte
	for i := 1; i <= pullAttempts; i++ {
		out, err := exec.Command("docker", "pull", img).CombinedOutput()
		if err == nil {
			return nil
		}
		last, lastOut = err, out
		if i == pullAttempts {
			break
		}
		time.Sleep(time.Duration(1<<uint(i-1)) * time.Second)
	}
	return fmt.Errorf("%v\n%s", last, bytes.TrimSpace(lastOut))
}
