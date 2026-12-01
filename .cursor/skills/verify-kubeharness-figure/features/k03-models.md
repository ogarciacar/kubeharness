# K03 virtual model

Under agentgateway models only, one public virtual `AgentgatewayModel` named `split` weights three internal models 50, 30, and 20. The fixtures have no `HTTPRoute` and no `AgentgatewayBackend`. The back post is the same kronk Pod as K01. The response body's `model` field picks the lamp for `/v1/chat/completions`. That model's lamp lights, its tag turns bold, and the display shows the tag. The lever stays on kronk. The bench has one backend, so the front post, its line, the diverter's `b` outlet, the gate valve, and the tray are not drawn. The scripted scene follows the setup in `examples/inference/k03_test.go` and then one chat per model. The recorded run is `TestK03VirtualModelSplit`, which sends 101 chats.

## Sub-features

- `apply` shows `h.Apply(testdata/k03) · virtual model split · weights qwen 50 / smol 30 / gemma 20` with no lamp lit and a blank display. The lever points at kronk.
- `tags` labels the lamps `QWEN3`, `SMOL2`, `GEMMA`, in the order of `model.mjs` `REPLAY.K03.models`, for the whole run. K03 uses the same model table as K01.
- `lamps` lights one lamp per answer. A chat answered by `unsloth/Qwen3-0.6B-Q8_0` lights lamp 0 with `QWEN3`, `bartowski/SmolLM2-135M-Instruct-Q8_0` lights lamp 1 with `SMOL2`, and `ggml-org/gemma-3-270m-it-Q8_0` lights lamp 2 with `GEMMA`. Each pulse reaches the back post.
- `one-backend` hides the front post, its line, the diverter's `b` outlet, the gate valve, and the tray.
- `recorded` plays the 101 chats from `docs/figure/traces/K03-gateway-agentgateway-models.jsonl`. The lamp order is the trace's. The report badge reads `PASS`. The name panel headings are `Gateway default/edge`, `AgentgatewayModel default/split`, and `Service default/kronk`.

## How to get to it (user POV)

- Click `agentgateway models`, then `K03`.
- Click `K03` under Envoy Gateway or agentgateway. The profile switches to agentgateway models.
- Press `→` from `K02` with the figure focused.
- Open the page with no parameters and wait. The tour plays K03 after K02.

## Driving it with drive.sh

Preconditions:

- Doctor exits 0.

- **Scripted scene.** Click `agentgateway models`, then `K03`. The scene is four steps in `model.mjs`: the `Apply` of `testdata/k03`, then one chat for each model. `scripts/record.sh gateway-agentgateway-models K03` films that page. Use it to check the drawing. The recorded run below is the proof of a real test.
- **Recorded run.** [Replay](./replay.md) plays `TestK03VirtualModelSplit`. `scripts/replay-journey.mjs` writes the K03 leg of `journeys/replay.json`. It waits for each model in the order that model first answers in the trace, with the say line `POST http://llm.example/v1/chat/completions` and `from <model id>`, the matching display tag, and lamp rows `100`, `010`, or `001`. In the committed trace that order is qwen, then smol, then gemma. It then waits until cleanup with no lamp lit. `scripts/drive.sh replay --replay journeys/replay.json` drives every recorded run, including this leg. `scripts/record.sh gateway-agentgateway-models K03 --replay` films the trace. With the committed trace, `runSeconds()` is 87.8 s (9.4 s setup, 76.4 s body, 1.9 s cleanup).

## Gotchas

- `REPLAY.K03.weights` is null, so the lever stays on kronk and the lamps show the split.
- The body plays at real time (`rate: 1`). Each body step holds at least 1.2 s, and a step draws at most 4 pulses a second (`cap: 4`). The 76.4 s body is the 61 body steps, most of them held at 1.2 s.
- The cartridge drawing is the agentgateway cartridge. `.kh-bench` `data-profile` is `gateway-agentgateway-models`.
- `p` on K03 restarts agentgateway models, since no other profile lists K03.
- `→` from `K02` selects `K03`. The next press selects `G01` and the profile becomes Envoy Gateway, the first profile that lists `G01`. The K01 journey presses `→` three times, and the A01 journey four times, so they still land on `G01`.
