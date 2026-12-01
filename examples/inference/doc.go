// Package inference holds the kronk image and the routing oracle for K01,
// whose goal is for AgentGateway to route inference to one kronk Pod that
// serves three open-weight models. The oracle counts a request as routed only
// when the reply names the pinned model id and kronk's own request counter for
// that model, and no other, moved, so a crossed route fails.
//
// ./kronk builds kubeharness.local/kronk-k01:test with the weights, the
// libraries and the model config inside, so the Pod fetches nothing. The
// first build downloads the base image and three GGUF files, each checked
// against its sha256.
//
//	docker build -t kubeharness.local/kronk-k01:test kronk
//
// The oracle tests need no image.
//
//	go test -count=1 -v .
//
// TestK01Routing builds the image itself, routes /m/qwen/, /m/smol/ and
// /m/gemma/ through AgentGateway to the one kronk Pod, and proves a crossed
// route fails the oracle.
//
//	go test -tags e2e -count=1 -timeout 30m -run '^TestK01Routing$' -v .
//
// TestK02WeightedSplit weights one HTTPRoute 50, 30 and 20 across the qwen,
// smol and gemma backends, sends 100 chats, and attributes each one with the
// same oracle. It passes when each model's count lies within three binomial
// standard deviations of its share, because agentgateway picks each request's
// backend at random by weight.
//
//	go test -tags e2e -count=1 -timeout 30m -run '^TestK02WeightedSplit$' -v .
//
// TestK03VirtualModelSplit installs AgentGatewayModels and publishes one
// public virtual model named split. Three internal AgentgatewayModels point
// at the kronk Service, and the virtual model weights them 50, 30 and 20.
// The test sends 100 chats to that name and uses the K02 oracle and band.
//
//	go test -tags e2e -count=1 -timeout 30m -run '^TestK03VirtualModelSplit$' -v .
package inference
