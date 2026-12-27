<script lang="ts">
  import { flip } from "svelte/animate";
  import { api, explain, type Account } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { device } from "../lib/device";
  import { t, when } from "../lib/i18n.svelte";
  import { row, shift } from "../lib/motion";
  import { make, passkeys, refused, type NewPasskey } from "../lib/passkey";
  import Submit from "./Submit.svelte";

  let { account, reload }: { account: Account; reload: () => Promise<void> } = $props();
  let busy = $state(false);
  const can = passkeys();

  async function add() {
    const password = await ask({ title: t("passkey.add"), body: t("passkey.add_body"), action: t("passkey.next"), input: { label: t("account.old"), type: "password", known: true } });
    if (password === null) return;
    busy = true;
    try {
      const made = await make(await api<NewPasskey>("POST", "/account/passkeys", { password }));
      const name = await ask({ title: t("passkey.name_title"), action: t("app.save"), input: { label: t("passkey.name"), value: device(navigator.userAgent) } });
      await api("PUT", "/account/passkeys", { ...made, name: name || device(navigator.userAgent) });
      notify(t("passkey.added"));
      await reload();
    } catch (e) {
      if (e instanceof DOMException && e.name === "InvalidStateError") notify(t("passkey.have"), true);
      else if (!refused(e)) notify(e instanceof DOMException ? t("err.passkey_failed") : explain(e), true);
    }
    busy = false;
  }

  async function remove(k: Account["passkeys"][number]) {
    if ((await ask({ title: t("passkey.remove_title", { name: k.name }), body: t("passkey.remove_body"), action: t("app.delete"), danger: true })) === null) return;
    await api("DELETE", `/account/passkeys/${k.id}`).catch((e) => notify(explain(e), true));
    await reload();
  }
</script>

<section class="stack">
  <div>
    <h2>{t("passkey.title")}</h2>
    <p class="soft">{t("passkey.lead")}</p>
  </div>
  {#if account.passkeys.length}
    <ul class="rows">
      {#each account.passkeys as k (k.id)}
        <li transition:row animate:flip={shift}>
          <div>
            <strong>{k.name}</strong>
            <p class="small soft num">{t("passkey.for", { host: k.host })}, {k.used_at ? t("key.used", { time: when(k.used_at) }) : t("key.unused")}</p>
          </div>
          <button class="button small-button danger" type="button" onclick={() => remove(k)}>{t("app.delete")}</button>
        </li>
      {/each}
    </ul>
  {/if}
  {#if can}
    <Submit type="button" class="" {busy} onclick={add}>{t("passkey.add")}</Submit>
  {:else}
    <p class="note">{t("passkey.need_https")}</p>
  {/if}
</section>

<style>
  section > :global(.button) {
    justify-self: start;
  }
</style>
