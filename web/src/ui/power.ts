import { api, explain, type State } from "../lib/api";
import { notify } from "../lib/app.svelte";

export type Tone = "run" | "busy" | "bad" | "off";

export function tone(s: State | undefined): Tone {
  switch (s) {
    case "running":
      return "run";
    case "installing":
    case "starting":
    case "stopping":
    case "restoring":
      return "busy";
    case "crashed":
    case "install_failed":
      return "bad";
    default:
      return "off";
  }
}

export async function power(id: string, action: "start" | "stop" | "restart" | "kill") {
  try {
    await api("POST", `/servers/${id}/power`, { action });
  } catch (e) {
    notify(explain(e), true);
  }
}
