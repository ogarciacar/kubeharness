package profile

import "slices"

// Digests are those of each image's multi-arch index, so kubelet resolves the
// node's platform. They were read with docker buildx imagetools inspect.
//
// v1.4.1 was the first release that watches TCPRoute as
// gateway.networking.k8s.io/v1, which the Gateway API v1.6.1 standard channel
// serves. The pin tracks the current 1.7.x line (v1.7.0). From 1.7 the chart
// defaults agentgatewayModels.enabled to true; AgentGateway pins it false so
// the gateway examples stay on the models-off profile, and AgentGatewayModels
// pins it true.
const (
	agentgatewayVersion   = "v1.7.0"
	agentgatewayNamespace = "agentgateway-system"
	agentgatewayRegistry  = "cr.agentgateway.dev"

	agentgatewayControllerDigest = "sha256:87c1363bf0cbc7fdb375866e592294114c8763097d2d0c9fc45fcb1fe00a4ab8"
	agentgatewayProxyDigest      = "sha256:60216aafb03d37f94e952ff3d51d2f630a65b10ecaebdc0a864882f92610c45b"

	// agentgatewayControllerImage is the image line the chart renders when
	// controller.image.tag carries the digest. The chart's imageTag helper
	// passes a "v"-prefixed tag through unchanged.
	agentgatewayControllerImage = agentgatewayRegistry + "/controller:" + agentgatewayVersion + "@" + agentgatewayControllerDigest

	// agentgatewayProxyImage is the data-plane image. The chart passes it to
	// the controller only as AGW_PROXY_IMAGE_* environment variables, so no
	// rendered image line names it. Instead the class layer sets it on the
	// kubeharness GatewayClass's AgentgatewayParameters as spec.image
	// {registry, repository, tag, digest}. The recipe tests compose that
	// object back into this string, so the class layer and this constant
	// cannot drift apart silently.
	agentgatewayProxyImage = agentgatewayRegistry + "/agentgateway:" + agentgatewayVersion + "@" + agentgatewayProxyDigest
)

var agentgatewayControllerSet = []string{
	"controller.image.registry=" + agentgatewayRegistry,
	"controller.image.repository=controller",
	"controller.image.tag=" + agentgatewayVersion + "@" + agentgatewayControllerDigest,
}

var agentgatewayPins = Pins{
	GatewayAPI: gatewayAPI,
	// The CRD chart ships only agentgateway.dev CRDs (AgentgatewayBackend,
	// AgentgatewayParameters, AgentgatewayPolicy) and has no values, so D24
	// needs no switch here.
	ControllerCRDs: Chart{
		Ref:                 "oci://cr.agentgateway.dev/charts/agentgateway-crds",
		Version:             agentgatewayVersion,
		Digest:              "sha256:946b739c0fcda4d47a72d1589d184b6fd507772e733cbedf02789bafd0468064",
		Release:             "agentgateway-crds",
		Path:                "agentgateway/crds.yaml",
		StripCELValidations: true,
	},
	Controller: Chart{
		Ref:       "oci://cr.agentgateway.dev/charts/agentgateway",
		Version:   agentgatewayVersion,
		Digest:    "sha256:40340d639e35206317c934e9af3e29575cf7c5377b2940679732baac6e108c15",
		Release:   "agentgateway",
		Namespace: agentgatewayNamespace,
		Set: append(slices.Clone(agentgatewayControllerSet),
			"agentgatewayModels.enabled=false"),
		Path: "agentgateway/controller.yaml",
	},
	Class:      "agentgateway/class.yaml",
	Images:     []string{agentgatewayControllerImage, agentgatewayProxyImage},
	LoadImages: true,
}

// agentgatewayModelsPins differ from agentgatewayPins only in the controller
// layer, which turns on the AgentgatewayModel API. The chart defaults that
// flag to true from v1.7; both profiles set it explicitly.
var agentgatewayModelsPins = func() Pins {
	p := agentgatewayPins
	p.Controller.Set = append(slices.Clone(agentgatewayControllerSet),
		"agentgatewayModels.enabled=true")
	p.Controller.Path = "agentgateway/controller-models.yaml"
	return p
}()

// AgentGateway is the gateway-agentgateway profile: agentgateway's own
// controller (D07, D26) on the shared Gateway API CRDs. It is a variable so
// tests in this module can install a broken variant through the public API.
var AgentGateway = recipe("gateway-agentgateway", "agentgateway.dev/agentgateway",
	[]Deployment{{Namespace: agentgatewayNamespace, Name: "agentgateway"}}, agentgatewayPins)

// AgentGatewayModels is the gateway-agentgateway-models profile:
// AgentGateway with AgentgatewayModel serving enabled.
var AgentGatewayModels = recipe("gateway-agentgateway-models", "agentgateway.dev/agentgateway",
	[]Deployment{{Namespace: agentgatewayNamespace, Name: "agentgateway"}}, agentgatewayModelsPins)
