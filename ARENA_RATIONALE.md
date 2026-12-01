# Arena rationale, candidate 1

## What I built

- `README.md` is now a how-to titled "Split agent gateway traffic across three models by weight". A short project paragraph stays at the top, and the old README moved unchanged to `docs/overview.md`, with its relative links fixed. The figure's provenance comments, one figure caption string, and the `CONCEPT.md` companion line now point at `docs/overview.md`.
- `examples/inference/testdata/k02/route.yaml` is one HTTPRoute rule with the K01 backends `qwen`, `smol`, and `gemma` at weights 50, 30, and 20.
- `examples/inference/k02_test.go` (`TestK02WeightedSplit`, e2e tag) reuses the K01 setup and sends 100 chats. It attributes each chat with the K01 oracle, which needs the reply's `model` id and kronk's `chat_requests_total` counter for that model, and no other, to agree. Then it checks each count against a band.
- `examples/inference/split_test.go` holds the band math and its unit tests. `TestSplitFalseFailureRate` simulates 20,000 runs and logs the pass rates that the README quotes.

## Evidence

- Measured, e2e on Docker Desktop: `TestK02WeightedSplit` passed with qwen 47, smol 34, and gemma 19 of 100, in 101 s.
- Measured, negative control: with the route weights swapped to 20, 30, and 50, the same test failed with qwen 23 and gemma 43, both outside their bands. I restored the fixture afterwards.
- Measured, simulation: a correct 50, 30, and 20 gateway passes 99.37% of runs. A 60, 30, and 10 gateway passes 71.68%. A reversed 20, 30, and 50 gateway passes at most 0.1%.

## Tolerance

agentgateway v1.4.1 picks each request's backend with `choose_weighted` (`select_backend` in `crates/agentgateway/src/proxy/httpproxy.rs`), so 100 requests rarely land on exactly 50, 30, and 20. The band is the expected count plus or minus three binomial standard deviations, which gives 35 to 65, 17 to 43, and 8 to 32. I compared three rules by simulation:

| Rule | Correct gateway passes | Equal split passes | Reversed weights pass |
| --- | --- | --- | --- |
| Plus or minus 10 requests | 94.5% | 6.2% | 0% |
| Three standard deviations | 99.4% | 25.1% | 0% |
| Chi-square at p = 0.001 | 99.9% | 39.6% | 0% |

Plus or minus 10 fails a correct gateway in 1 run of 18, which is too flaky for CI. Chi-square misses more wrong splits and gives the reader one number instead of a range per model. Three standard deviations sits between them, and an engineer can read each band directly.

## Alternatives rejected

- **`AgentgatewayModel` with `virtualModel.weighted`.** This is the API that the agentgateway docs recommend, and the CRD is embedded. The v1.4.1 chart gates it behind `agentgatewayModels.enabled`, default `false`, which sets `AGW_ENABLE_AGENTGATEWAY_MODELS`. The profile renders defaults, so using this API would mean changing the pinned profile and re-rendering `controller.yaml` to turn on an experimental controller feature for every agentgateway test. The README names it as a fork and says why kubeharness does not support it. I did not run it, so whether the controller ignores the resources without the flag is inferred from the chart.
- **A deterministic split.** No v1.4.1 setting makes weighted selection deterministic, so an exact 50, 30, and 20 assertion would test something the gateway does not promise.
- **Keeping the old README and appending a section.** The task asks for a how-to. Mixing that how-to with the status, reference, and roadmap content breaks the one-mode rule, so the old content moved to `docs/overview.md` instead of being deleted.
- **A new fixture directory with its own Gateway and kronk copies.** `testdata/k01` already holds the Gateway, kronk, and the three backends. K02 adds only the route.

## Base problems noted, not fixed

- The `agentgateway.go` comment says the CRD chart ships only Backend, Parameters, and Policy, but the embedded CRDs include `AgentgatewayModel`.
- In `gateway.go`, the `AwaitResponse` doc comment runs into the `AwaitProbe` doc comment.
- `docs/overview.md` still calls G03 "the next Gateway experiment", although G03 exists.
