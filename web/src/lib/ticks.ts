// pace says how players feel the speed of a server. 20 steps a second is all
// the game ever does, and a step has 50 milliseconds.
export function pace({ tps, mspt = 0 }: { tps: number; mspt?: number }): "good" | "slow" | "bad" {
  if (tps < 15) return "bad";
  return tps < 19 || mspt > 50 ? "slow" : "good";
}
