# KubeHarness

KubeHarness is a Go library for testing real Kubernetes platform behavior from `go test`. `kubeharness.New(t)` creates a Kind cluster that belongs to one test and deletes it in `t.Cleanup`. Your test then installs a pinned gateway profile, applies manifests, and sends real HTTP through the Gateway. For the status, the full API, and the roadmap, read the [project overview](docs/overview.md). For design decisions, read [CONCEPT.md](CONCEPT.md).

## Split agent gateway traffic across three models by weight

Use this guide to send 50% of chat requests to model 1, 30% to model 2, and 20% to model 3 through agentgateway. The last step proves the split with 100 requests.

The guide uses the three models that the [`examples/inference`](examples/inference) module serves from one kronk Pod:

| Model | Backend name | Model id | Weight |
| --- | --- | --- | --- |
| Model 1 | `qwen` | `unsloth/Qwen3-0.6B-Q8_0` | 50 |
| Model 2 | `smol` | `bartowski/SmolLM2-135M-Instruct-Q8_0` | 30 |
| Model 3 | `gemma` | `ggml-org/gemma-3-270m-it-Q8_0` | 20 |

### Before you begin

You need the following:

- Go 1.27 and a running Docker daemon. You do not need a `kind` binary or a cloud account.
- Enough Docker memory for the kronk Pod and the Kind node. The kronk Pod requests 1 CPU and 2 GiB of memory, and its limit is 4 GiB.
- Network access on the first run. The test builds the `kubeharness.local/kronk-k01:test` image from [`examples/inference/kronk`](examples/inference/kronk). The build downloads three GGUF files and checks each one against its sha256.

`kubeharness.AgentGateway()` installs agentgateway v1.4.1 on Gateway API v1.6.1 and creates the GatewayClass `kubeharness`.

### Create one backend per model

Create an `AgentgatewayBackend` for each model, and set `model` on each one. agentgateway replaces the `model` field in the request body with that value. The route weight alone then decides which model answers.

The fixture is [`examples/inference/testdata/k01/backends.yaml`](examples/inference/testdata/k01/backends.yaml):

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: qwen
spec:
  ai:
    provider:
      custom:
        backendRef: {name: kronk, port: 11435}
        formats: [{type: Completions}]
        model: unsloth/Qwen3-0.6B-Q8_0
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: smol
spec:
  ai:
    provider:
      custom:
        backendRef: {name: kronk, port: 11435}
        formats: [{type: Completions}]
        model: bartowski/SmolLM2-135M-Instruct-Q8_0
---
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayBackend
metadata:
  name: gemma
spec:
  ai:
    provider:
      custom:
        backendRef: {name: kronk, port: 11435}
        formats: [{type: Completions}]
        model: ggml-org/gemma-3-270m-it-Q8_0
```

To use your own server, point `backendRef` at its Service and port. Set `model` to the id that the server expects.

The same directory holds the Gateway `edge`, with one HTTP listener on port 80, and the kronk Deployment and Service.

### Weight the backends in one HTTPRoute

Put all three backends in one rule of one HTTPRoute, and give each backend a `weight`. The fixture is [`examples/inference/testdata/k02/route.yaml`](examples/inference/testdata/k02/route.yaml):

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: llm
spec:
  parentRefs: [{name: edge}]
  hostnames: [llm.example]
  rules:
    - backendRefs:
        - {group: agentgateway.dev, kind: AgentgatewayBackend, name: qwen, weight: 50}
        - {group: agentgateway.dev, kind: AgentgatewayBackend, name: smol, weight: 30}
        - {group: agentgateway.dev, kind: AgentgatewayBackend, name: gemma, weight: 20}
```

Each weight is relative to the sum of the weights in its rule, so weights of 5, 3, and 2 give the same split. A backend with weight 0 gets no requests. A backend without `weight` gets weight 1.

Clients send every chat to one URL, such as `POST http://llm.example/v1/chat/completions`. The rule has no `matches`, so it takes every path on the `llm.example` host.

### Apply the manifests in a test

Install the agentgateway profile, apply both fixture directories, and wait for the route. [`examples/inference/k02_test.go`](examples/inference/k02_test.go) does the setup in this order:

```go
h := kubeharness.New(t)
gc := h.InstallGateway(kubeharness.AgentGateway())
loadKronk(t, h)
h.Apply("testdata/k01")
h.Apply("testdata/k02")
h.WaitReady("kronk")
gw := gc.Gateway("edge")
gw.AwaitRoute("llm", kubeharness.RouteReady)
```

`loadKronk` builds the kronk image and calls `h.LoadImage`. `RouteReady` passes when the Gateway accepted the route and resolved all three `backendRefs`.

### Prove the split with 100 requests

Run the test from the repository root:

```sh
go -C examples/inference test -tags e2e -count=1 -timeout 30m -run '^TestK02WeightedSplit$' -v .
```

The test sends 100 chats through `gw.Client()`, one at a time. It counts a chat for a model only when both of these checks pass:

- The reply's `model` field names the id of that model.
- kronk's `chat_requests_total` counter grew for that model and for no other model.

If a chat fails either check or returns a status other than 200, the test stops with the reply and the counters it saw.

The test passes when the count for each model falls inside its band:

| Model | Backend name | Expected count | Passing band |
| --- | --- | --- | --- |
| Model 1 | `qwen` | 50 | 35 to 65 |
| Model 2 | `smol` | 30 | 17 to 43 |
| Model 3 | `gemma` | 20 | 8 to 32 |

A passing run takes about 100 seconds. It logs one line per chat, then the split and the cluster report:

```text
    k02_test.go:29: request 99 of 100 answered by gemma
    k02_test.go:29: request 100 of 100 answered by qwen
    k02_test.go:30: split: qwen 45 (35 to 65), smol 29 (17 to 43), gemma 26 (8 to 32) of 100
    harness.go:117: kubeharness cluster=kh-ba6b16d55bd1-1 phase=ready cause=ok cleanup=succeeded remaining=0 create=8.7s ready=18.2s delete=750ms profile=gateway-agentgateway install=6.8s
--- PASS: TestK02WeightedSplit (105.52s)
```

### Film the split

The figure plays a recorded `TestK02WeightedSplit` trace. Each chat lights the lamp of the model named in the response. The lever stays on the kronk post. The video runs for 91.6 seconds.

[Play the K02 replay](docs/figure/videos/K02-gateway-agentgateway-replay.mp4)

<video src="docs/figure/videos/K02-gateway-agentgateway-replay.mp4" controls width="720"></video>

Rebuild the video from the trace in the repository. Run the commands from the repository root. [Verify the kubeharness figure](.cursor/skills/verify-kubeharness-figure/SKILL.md) describes the page and `record.sh`.

1. Build the replay page.

```sh
(cd docs/figure && node build.mjs --traces traces)
```

2. Record the agentgateway K02 replay.

```sh
.cursor/skills/verify-kubeharness-figure/scripts/record.sh gateway-agentgateway K02 --replay
```

3. Copy the mp4 into `docs/figure/videos/`.

```sh
mkdir -p docs/figure/videos
cp .cursor/skills/verify-kubeharness-figure/artifacts/<run>/gateway-agentgateway-K02-replay.mp4 docs/figure/videos/K02-gateway-agentgateway-replay.mp4
```

`record.sh` prints the `<run>` directory.

Replace the trace when you want the video to show a new run.

1. Run the test and keep its artifacts.

```sh
go -C examples/inference test -tags e2e -count=1 -timeout 30m -run '^TestK02WeightedSplit$' -v -artifacts -outputdir /tmp/k02-artifacts
```

2. Copy the trace to `docs/figure/traces/K02-gateway-agentgateway.jsonl`.

```sh
cp "$(find /tmp/k02-artifacts -name 'kubeharness-trace-*.jsonl' -print -quit)" docs/figure/traces/K02-gateway-agentgateway.jsonl
```

3. Build the replay page, record it, and copy the mp4, using the three commands above.

Check the recording against the trace. `record.sh` writes a `.phases.txt` file beside the mp4.

```sh
node docs/figure/tools/phases-check.mjs docs/figure/traces/K02-gateway-agentgateway.jsonl K02 .cursor/skills/verify-kubeharness-figure/artifacts/<run>/gateway-agentgateway-K02-replay.phases.txt
```

The command prints `phases check passed` when the frame counts match the figure.

### Why the test checks a band

agentgateway v1.4.1 picks the backend for each request at random, in proportion to the weights. The `select_backend` function in `crates/agentgateway/src/proxy/httpproxy.rs` calls `choose_weighted` once per request. For this reason, a correct gateway rarely sends exactly 50, 30, and 20 of 100 requests.

Each band is the expected count plus or minus three binomial standard deviations. The `band` function in [`examples/inference/split_test.go`](examples/inference/split_test.go) computes the band from the weights and the request count. `TestSplitFalseFailureRate` simulates 20,000 runs of 100 requests and asserts two facts:

- A gateway that splits 50, 30, and 20 passes at least 99% of runs. The measured rate is 99.37%, so a correct gateway fails about 1 run in 160.
- A gateway with the weights reversed to 20, 30, and 50 passes at most 0.1% of runs.

Run the simulation without Docker. It logs the measured rates:

```sh
go -C examples/inference test -count=1 -run '^TestSplit' -v .
```

100 requests cannot tell 50, 30, and 20 apart from a near miss such as 60, 30, and 10. That split passes about 72% of runs. For a tighter check, raise `k02Requests` in `k02_test.go`. The bands narrow with the square root of the request count.

### Publish one model name with a virtual model instead

agentgateway also has an `AgentgatewayModel` resource. A virtual model lists `spec.virtualModel.weighted.targets`, and each target has a `modelRef` and a `weight`. Clients request one model name, and the gateway picks a target. You need no `HTTPRoute` and no `AgentgatewayBackend`.

agentgateway v1.4.1 turns the `AgentgatewayModel` API off by default. To use it, install `kubeharness.AgentGatewayModels()` instead of `kubeharness.AgentGateway()`. The `gateway-agentgateway-models` profile has the same pins as `gateway-agentgateway` and adds the Helm value `agentgatewayModels.enabled=true`, so the controller runs with `AGW_ENABLE_AGENTGATEWAY_MODELS=true`. Under `AgentGateway()`, a listener that allows `AgentgatewayModel` stays `ResolvedRefs=False` with reason `InvalidRouteKinds`.

[`examples/inference/k03_test.go`](examples/inference/k03_test.go) proves the same 50, 30, and 20 split with a virtual model. Its fixtures in [`examples/inference/testdata/k03`](examples/inference/testdata/k03) follow the agentgateway guides:

- `gateway.yaml` allows `HTTPRoute` and `AgentgatewayModel` on the `http` listener, as the [serve a model guide](https://agentgateway.dev/docs/kubernetes/1.4.x/documentation/llm/models/serve/) shows.
- `models.yaml` has three `Internal` models with provider `Custom` that send chats to the kronk Service. Each model rewrites the `model` field to its GGUF id with a transformation. A public virtual model named `split` weights them, as the [virtual models guide](https://agentgateway.dev/docs/kubernetes/1.4.x/documentation/llm/models/virtual/) shows.
- `kronk.yaml` is a symlink to the K01 kronk Deployment and Service.

The virtual model in `models.yaml`:

```yaml
apiVersion: agentgateway.dev/v1alpha1
kind: AgentgatewayModel
metadata:
  name: split
spec:
  parentRefs:
    - {group: gateway.networking.k8s.io, kind: Gateway, name: edge, sectionName: http}
  visibility: Public
  virtualModel:
    weighted:
      targets:
        - {modelRef: {name: qwen}, weight: 50}
        - {modelRef: {name: smol}, weight: 30}
        - {modelRef: {name: gemma}, weight: 20}
```

The setup applies one directory:

```go
h := kubeharness.New(t)
gc := h.InstallGateway(kubeharness.AgentGatewayModels())
loadKronk(t, h)
h.Apply("testdata/k03")
h.WaitReady("kronk")
gw := gc.Gateway("edge")
```

The fixtures have no `HTTPRoute`, so the test does not call `AwaitRoute`. Its first chat to `split` retries until one of the three models answers. Then the test sends 100 chats to `split` and checks the K02 bands. `parseVirtualSplit` in [`examples/inference/split_test.go`](examples/inference/split_test.go) reads the weights from the virtual model. It maps each target to the model that the target's transformation names, because that model answers the chat.

```sh
go -C examples/inference test -tags e2e -count=1 -timeout 30m -run '^TestK03VirtualModelSplit$' -v .
```

### Film the virtual model

The figure plays a recorded `TestK03VirtualModelSplit` trace under `gateway-agentgateway-models`. Each chat lights the lamp of the model named in the response. The lever stays on the kronk post. The video runs for 87.8 seconds.

[Play the K03 replay](docs/figure/videos/K03-gateway-agentgateway-models-replay.mp4)

<video src="docs/figure/videos/K03-gateway-agentgateway-models-replay.mp4" controls width="720"></video>

Rebuild the video from the trace in the repository. Run the commands from the repository root. [Verify the kubeharness figure](.cursor/skills/verify-kubeharness-figure/SKILL.md) describes the page and `record.sh`.

1. Build the replay page.

```sh
(cd docs/figure && node build.mjs --traces traces)
```

2. Record the agentgateway models K03 replay.

```sh
.cursor/skills/verify-kubeharness-figure/scripts/record.sh gateway-agentgateway-models K03 --replay
```

3. Copy the mp4 into `docs/figure/videos/`.

```sh
mkdir -p docs/figure/videos
cp .cursor/skills/verify-kubeharness-figure/artifacts/<run>/gateway-agentgateway-models-K03-replay.mp4 docs/figure/videos/K03-gateway-agentgateway-models-replay.mp4
```

`record.sh` prints the `<run>` directory.

Replace the trace when you want the video to show a new run.

1. Run the test and keep its artifacts.

```sh
go -C examples/inference test -tags e2e -count=1 -timeout 30m -run '^TestK03VirtualModelSplit$' -v -artifacts -outputdir /tmp/k03-artifacts
```

2. Copy the trace to `docs/figure/traces/K03-gateway-agentgateway-models.jsonl`.

```sh
cp "$(find /tmp/k03-artifacts -name 'kubeharness-trace-*.jsonl' -print -quit)" docs/figure/traces/K03-gateway-agentgateway-models.jsonl
```

3. Build the replay page, record it, and copy the mp4, using the three commands above.

Check the recording against the trace. `record.sh` writes a `.phases.txt` file beside the mp4.

```sh
node docs/figure/tools/phases-check.mjs docs/figure/traces/K03-gateway-agentgateway-models.jsonl K03 .cursor/skills/verify-kubeharness-figure/artifacts/<run>/gateway-agentgateway-models-K03-replay.phases.txt
```

The command prints `phases check passed` when the frame counts match the figure.

## Other examples

- [`examples/orders`](examples/orders) deploys an Orders service and PostgreSQL, runs a migration Job, and checks the stored order.
- [`examples/gateway`](examples/gateway) covers host and path routing, a cross-namespace `ReferenceGrant`, and a live HTTPRoute weight flip.
- [`examples/mcp`](examples/mcp) calls an MCP tool through an `AgentgatewayBackend`.
- [`examples/inference`](examples/inference) routes chats to three models by path in K01, by weight in K02, and through a weighted virtual model in K03.

## License

[Apache License 2.0](LICENSE).
