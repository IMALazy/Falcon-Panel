import { ApiError } from "./api";
import { ask } from "./ask.svelte";
import { t } from "./i18n.svelte";

// withPack runs a request that installs a modpack. If some mods can only be
// downloaded by hand, it shows them and offers to go on without.
export async function withPack<T>(send: (skipMissing: boolean) => Promise<T>): Promise<T | null> {
  try {
    return await send(false);
  } catch (e) {
    if (!(e instanceof ApiError) || e.code !== "pack_missing") throw e;
    const missing = (e.data as { missing: { title: string; page: string }[] }).missing;
    const yes = await ask({
      title: t("pack.missing_title", { n: missing.length }),
      body: t("pack.missing_body"),
      links: missing.map((m) => ({ label: m.title, href: m.page })),
      action: t("pack.go_on"),
      danger: true,
    });
    return yes === null ? null : await send(true);
  }
}
