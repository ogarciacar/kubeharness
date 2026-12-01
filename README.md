# KubeHarness

KubeHarness is a Go library for testing real Kubernetes platform behavior from `go test`. `kubeharness.New(t)` creates a Kind cluster that belongs to one test and deletes it in `t.Cleanup`. Your test then installs a pinned gateway profile, applies manifests, and sends real HTTP through the Gateway. For the status, the full API, and the roadmap, read the [project overview](docs/overview.md). For design decisions, read [CONCEPT.md](CONCEPT.md).

## Split chat traffic across three models with a virtual model

Use this guide to publish one model name and send 50% of chats to model 1, 30% to model 2, and 20% to model 3 through agentgateway's `AgentgatewayModel` API. You need no `HTTPRoute` and no `AgentgatewayBackend`. The last step proves the split with 100 requests.

The figure plays a recorded `TestK03VirtualModelSplit` run. Each chat lights the lamp of the model named in the response. The GIF below is that replay at 4× speed. The [full-resolution MP4](https://github.com/ogarciacar/kubeharness/releases/download/figure-videos/K03-gateway-agentgateway-models-replay.mp4) is 138.1 seconds.

![K03 virtual model weighted split replay](docs/figure/videos/K03-gateway-agentgateway-models-replay.gif)

The guide uses the three models that the [`examples/inference`](examples/inference) module serves from one kronk Pod:

| Model | Resource name | Model id | Weight |
| --- | --- | --- | --- |
| Model 1 | `qwen` | `unsloth/Qwen3-0.6B-Q8_0` | 50 |
| Model 2 | `smol` | `bartowski/SmolLM2-135M-Instruct-Q8_0` | 30 |
| Model 3 | `gemma` | `ggml-org/gemma-3-270m-it-Q8_0` | 20 |

### Before you begin

You need the following:

- Go 1.27 and a running Docker daemon. You do not need a `kind` binary or a cloud account.
- Enough Docker memory for the kronk Pod and the Kind node. The kronk Pod requests 1 CPU and 2 GiB of memory, and its limit is 4 GiB.
- Network access on the first run. The test builds the `kubeharness.local/kronk-k01:test` image from [`examples/inference/kronk`](examples/inference/kronk). The build downloads three GGUF files and checks each one against its sha256.

agentgateway v1.7.0 defaults the `AgentgatewayModel` API on. Install `kubeharness.AgentGatewayModels()` instead of `kubeharness.AgentGateway()` when a test needs that API. That profile keeps the same agentgateway v1.7.0 pin on Gateway API v1.6.1 and sets `agentgatewayModels.enabled=true`, so the controller runs with `AGW_ENABLE_AGENTGATEWAY_MODELS=true`. `AgentGateway()` pins the flag false so gateway examples stay on the models-off profile; under it, a listener that allows `AgentgatewayModel` stays `ResolvedRefs=False` with reason `InvalidRouteKinds`.

### Allow AgentgatewayModel on the listener

List `HTTPRoute` and `AgentgatewayModel` under the listener `allowedRoutes.kinds`. The listener then accepts both kinds. The fixture is [`examples/inference/testdata/k03/gateway.yaml`](examples/inference/testdata/k03/gateway.yaml). The [serve a model guide](https://agentgateway.dev/docs/kubernetes/1.7.x/documentation/llm/models/serve/) shows this listener.

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: edge
spec:
  gatewayClassName: kubeharness
  listeners:
    - name: http
      protocol: HTTP
      port: 80
      allowedRoutes:
        kinds:
          - {group: gateway.networking.k8s.io, kind: HTTPRoute}
          - {group: agentgateway.dev, kind: AgentgatewayModel}
```

### Create three Internal models and one Public virtual

Create three `Internal` `AgentgatewayModel` resources and one public virtual model named `split`. Each internal model uses the Custom provider. Its `backendRef` is Service `kronk` on port 11435, and its format is `Completions`. A transformation sets `model` to that model's GGUF id. `split` weights `qwen`, `smol`, and `gemma` at 50, 30, and 20 in `virtualModel.weighted.targets`. The fixture is [`examples/inference/testdata/k03/models.yaml`](examples/inference/testdata/k03/models.yaml). The [virtual models guide](https://agentgateway.dev/docs/kubernetes/1.7.x/documentation/llm/models/virtual/) shows these weighted targets.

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

`kronk.yaml` in the same directory is a symlink to the K01 kronk Deployment and Service.

### Apply the manifests in a test

Install the models profile, apply `testdata/k03`, and wait for kronk. [`examples/inference/k03_test.go`](examples/inference/k03_test.go) does the setup in this order:

```go
h := kubeharness.New(t)
gc := h.InstallGateway(kubeharness.AgentGatewayModels())
loadKronk(t, h)
h.Apply("testdata/k03")
h.WaitReady("kronk")
gw := gc.Gateway("edge")
```

The fixtures have no `HTTPRoute`, so the test does not call `AwaitRoute`. Its first chat to `split` retries until one of the three models answers.

### Prove the split with 100 requests

Run the test from the repository root:

```sh
go -C examples/inference test -tags e2e -count=1 -timeout 30m -run '^TestK03VirtualModelSplit$' -v .
```

The test sends 100 chats to `POST http://llm.example/v1/chat/completions` with `"model":"split"`. It counts a chat for a model only when both of these checks pass:

- The reply's `model` field names the id of that model.
- kronk's `chat_requests_total` counter grew for that model and for no other model.

If a chat fails either check or returns a status other than 200, the test stops with the reply and the counters it saw.

The test passes when the count for each model falls inside its band:

| Model | Resource name | Expected count | Passing band |
| --- | --- | --- | --- |
| Model 1 | `qwen` | 50 | 35 to 65 |
| Model 2 | `smol` | 30 | 17 to 43 |
| Model 3 | `gemma` | 20 | 8 to 32 |

A passing run takes about 100 seconds. It logs one line per chat, then the split and the cluster report:

```text
    k03_test.go:32: split: qwen 50 (35 to 65), smol 33 (17 to 43), gemma 17 (8 to 32) of 100
    harness.go:117: kubeharness cluster=kh-159338ca3450-1 phase=ready cause=ok cleanup=succeeded remaining=0 create=9.1s ready=17.3s delete=730ms profile=gateway-agentgateway-models install=6.2s
--- PASS: TestK03VirtualModelSplit (103.54s)
```

`parseVirtualSplit` in [`examples/inference/split_test.go`](examples/inference/split_test.go) reads the weights from the virtual model. It maps each target to the model that the target's transformation names, because that model answers the chat.

### Why the test checks a band

agentgateway picks the target for each request at random, in proportion to the weights. For this reason, a correct gateway rarely sends exactly 50, 30, and 20 of 100 requests.

Each band is the expected count plus or minus three binomial standard deviations. The `band` function in [`examples/inference/split_test.go`](examples/inference/split_test.go) computes the band from the weights and the request count. `TestSplitFalseFailureRate` simulates 20,000 runs of 100 requests and asserts two facts:

- A gateway that splits 50, 30, and 20 passes at least 99% of runs. The measured rate is 99.37%, so a correct gateway fails about 1 run in 160.
- A gateway with the weights reversed to 20, 30, and 50 passes at most 0.1% of runs.

Run the simulation without Docker. It logs the measured rates:

```sh
go -C examples/inference test -count=1 -run '^TestSplit' -v .
```

100 requests cannot tell 50, 30, and 20 apart from a near miss such as 60, 30, and 10. That split passes about 72% of runs. For a tighter check, raise `k03Requests` in `k03_test.go`. The bands narrow with the square root of the request count.

### Rebuild the figure video

Rebuild the GIF and MP4 from the trace in the repository. Run the commands from the repository root. [Verify the kubeharness figure](.cursor/skills/verify-kubeharness-figure/SKILL.md) describes the page and `record.sh`.

1. Build the replay page.

```sh
(cd docs/figure && node build.mjs --traces traces)
```

2. Record the agentgateway models K03 replay.

```sh
.cursor/skills/verify-kubeharness-figure/scripts/record.sh gateway-agentgateway-models K03 --replay
```

3. Copy the mp4 into `docs/figure/videos/`, then rebuild the README GIF.

```sh
mkdir -p docs/figure/videos
cp .cursor/skills/verify-kubeharness-figure/artifacts/<run>/gateway-agentgateway-models-K03-replay.mp4 docs/figure/videos/K03-gateway-agentgateway-models-replay.mp4
ffmpeg -y -i docs/figure/videos/K03-gateway-agentgateway-models-replay.mp4 \
  -vf "setpts=0.25*PTS,fps=8,scale=720:-2:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=128:stats_mode=diff[p];[s1][p]paletteuse=dither=bayer:bayer_scale=3" \
  -loop 0 docs/figure/videos/K03-gateway-agentgateway-models-replay.gif
```

`record.sh` prints the `<run>` directory. Check the recording against the trace:

```sh
node docs/figure/tools/phases-check.mjs docs/figure/traces/K03-gateway-agentgateway-models.jsonl K03 .cursor/skills/verify-kubeharness-figure/artifacts/<run>/gateway-agentgateway-models-K03-replay.phases.txt
```

### Weight backends in an HTTPRoute instead

If you want the same 50/30/20 split with `AgentgatewayBackend` weights on one `HTTPRoute`, use `kubeharness.AgentGateway()` and the K02 fixtures. That path keeps model serving off.

- Backends: [`examples/inference/testdata/k01/backends.yaml`](examples/inference/testdata/k01/backends.yaml)
- Weighted route: [`examples/inference/testdata/k02/route.yaml`](examples/inference/testdata/k02/route.yaml)
- Test: [`examples/inference/k02_test.go`](examples/inference/k02_test.go)

```sh
go -C examples/inference test -tags e2e -count=1 -timeout 30m -run '^TestK02WeightedSplit$' -v .
```

The [K02 replay MP4](docs/figure/videos/K02-gateway-agentgateway-replay.mp4) films that run under `gateway-agentgateway`.

## Other examples

- [`examples/orders`](examples/orders) deploys an Orders service and PostgreSQL, runs a migration Job, and checks the stored order.
- [`examples/gateway`](examples/gateway) covers host and path routing, a cross-namespace `ReferenceGrant`, and a live HTTPRoute weight flip.
- [`examples/mcp`](examples/mcp) calls an MCP tool through an `AgentgatewayBackend`.
- [`examples/inference`](examples/inference) routes chats to three models by path in K01, by HTTPRoute weight in K02, and through a weighted virtual model in K03.

## License

[Apache License 2.0](LICENSE).
