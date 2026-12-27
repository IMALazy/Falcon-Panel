import { api, explain } from "./api";
import { notify } from "./app.svelte";
import { ask } from "./ask.svelte";
import { t } from "./i18n.svelte";
import type { Item } from "./menu.svelte";
import { typed } from "./commands";

async function send(id: string, command: string, done: string) {
  try {
    await api("POST", `/servers/${id}/command`, { command });
    notify(done);
  } catch (e) {
    notify(explain(e), true);
  }
}

// playerItems is what can be done about a player, each through a command.
export function playerItems(id: string, name: string, bedrock: boolean): Item[] {
  const who = typed(name, bedrock);
  if (!who) return [];
  const list = bedrock ? "allowlist" : "whitelist";
  // What someone types must stay on the one line that is sent.
  const words = async (title: string, label: string, action: string, danger: boolean) =>
    (await ask({ title, input: { label, optional: danger }, action, danger }))?.replace(/\s+/g, " ").trim().slice(0, 200);

  const items: Item[] = [
    {
      label: t("player.message"),
      run: async () => {
        const text = await words(t("player.message_title", { name }), t("player.message_label"), t("player.send"), false);
        if (text) await send(id, `tell ${who} ${text}`, t("player.messaged", { name }));
      },
    },
    { label: t("player.op"), run: () => send(id, `op ${who}`, t("player.opped", { name })) },
    { label: t("player.deop"), run: () => send(id, `deop ${who}`, t("player.deopped", { name })) },
    { label: t(bedrock ? "player.allow" : "player.whitelist"), run: () => send(id, `${list} add ${who}`, t("player.whitelisted", { name })) },
    {
      label: t("player.kick"),
      danger: true,
      run: async () => {
        const why = await words(t("player.kick_title", { name }), t("player.reason"), t("player.kick"), true);
        if (why !== undefined) await send(id, `kick ${who} ${why}`.trim(), t("player.kicked", { name }));
      },
    },
  ];
  // Bedrock has no list of banned players.
  if (!bedrock)
    items.push({
      label: t("player.ban"),
      danger: true,
      run: async () => {
        const why = await words(t("player.ban_title", { name }), t("player.reason"), t("player.ban"), true);
        if (why !== undefined) await send(id, `ban ${who} ${why}`.trim(), t("player.banned", { name }));
      },
    });
  return items;
}
