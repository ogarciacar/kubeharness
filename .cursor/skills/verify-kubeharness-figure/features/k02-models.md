# K02 weights

Under agentgateway only, one HTTPRoute sends every chat for `llm.example` to three AgentgatewayBackends with weights 50, 30, and 20. The back post is the same kronk Pod as K01. The response body's `model` field picks the lamp for `/v1/chat/completions`. That model's lamp lights, its tag turns bold, and the display shows the tag. The lever stays on kronk. The bench has one backend, so the front post, its line, the diverter's `b` outlet, the gate valve, and the tray are not drawn. The scripted scene follows the setup in `examples/inference/k02_test.go` and then one chat per model. The recorded run is `TestK02WeightedSplit`, which sends 100 chats.

## Sub-features

- `route` shows `AwaitRoute llm RouteReady · weights qwen 50 / smol 30 / gemma 20` with no lamp lit and a blank display. The lever points at kronk.
- `tags` labels the lamps `QWEN3`, `SMOL2`, `GEMMA`, in the order of `model.mjs` `REPLAY.K02.models`, for the whole run. K02 uses the same model table as K01.
- `lamps` lights one lamp per answer. A chat answered by `unsloth/Qwen3-0.6B-Q8_0` lights lamp 0 with `QWEN3`, `bartowski/SmolLM2-135M-Instruct-Q8_0` lights lamp 1 with `SMOL2`, and `ggml-org/gemma-3-270m-it-Q8_0` lights lamp 2 with `GEMMA`. Each pulse reaches the back post.
- `one-backend` hides the front post, its line, the diverter's `b` outlet, the gate valve, and the tray.
- `recorded` plays the 100 chats from `docs/figure/traces/K02-gateway-agentgateway.jsonl`. The lamp order is the trace's. The report badge reads `PASS`.

## How to get to it (user POV)

- Click `agentgateway`, then `K02`.
- Click `K02` under Envoy Gateway. The profile switches to agentgateway.
- Press `→` from `K01` with the figure focused.
- Open the page with no parameters and wait. The tour plays K02 after K01.

## Driving it with drive.sh

Preconditions:

- Doctor exits 0.

- **Scripted scene.** Click `agentgateway`, then `K02`. The scene is four steps in `model.mjs`: the weighted `AwaitRoute`, then one chat for each model. `scripts/record.sh gateway-agentgateway K02` films that page. Use it to check the drawing. The recorded run below is the proof of a real test.
- **Recorded run.** [Replay](./replay.md) plays `TestK02WeightedSplit`. `scripts/replay-journey.mjs` writes the K02 leg of `journeys/replay.json`. It waits for each model in the order that model first answers in the trace, with the say line `POST http://llm.example/v1/chat/completions` and `from <model id>`, the matching display tag, and lamp rows `100`, `010`, or `001`. It then waits until cleanup with no lamp lit. `scripts/drive.sh replay --replay journeys/replay.json` drives every recorded run, including this leg. `scripts/record.sh gateway-agentgateway K02 --replay` films the trace. With the committed trace, `runSeconds()` is 91.6 s (9.6 s setup, 80.1 s body, 1.9 s cleanup).

## Gotchas

- `REPLAY.K02.weights` is null, so the lever stays on kronk and the lamps show the split.
- The body plays at real time (`rate: 1`) because 100 chats slowed 20 times would run past 10 minutes. Each body step holds at least 1.2 s, and a step draws at most 4 pulses a second (`cap: 4`). The 80.1 s body is the 64 body steps, most of them held at 1.2 s rather than at the chat's real gap.
- The chat order in a recorded run is random. The journey reads that order from the trace. A renamed tag needs `REPLAY.K02.models` and this file updated. The tags are shared with K01.
- `→` from `K01` selects `K02`, which is still one backend. The next press selects `K03` and the profile becomes agentgateway models. The K01 journey presses `→` three times, and the A01 journey four times, so they still land on `G01`.
