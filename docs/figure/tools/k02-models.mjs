import { modelIn } from "../replay.mjs";

/** Model ids named by response bodies, in trace order. */
export function answeredIds(events) {
  return events.flatMap((e) => (e.ev === "body" ? [modelIn(e.head)].filter(Boolean) : []));
}
