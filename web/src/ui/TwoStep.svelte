<script lang="ts">
  import { slide } from "svelte/transition";
  import { api, ApiError, explain, type Account } from "../lib/api";
  import { notify } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import { unfold } from "../lib/motion";
  import Copy from "./Copy.svelte";
  import Field from "./Field.svelte";
  import Password from "./Password.svelte";
  import Submit from "./Submit.svelte";

  let { account, reload }: { account: Account; reload: () => Promise<void> } = $props();

  let fresh = $state.raw<{ secret: string; url: string; path: string; size: number } | null>(null);
  let recovery = $state.raw<string[] | null>(null);
  let code = $state("");
  let password = $state("");
  let error = $state("");
  let wrong = $state("");
  let busy = $state(false);

  async function begin() {
    busy = true;
    try {
      const [s, { encode }] = await Promise.all([api<{ secret: string; url: string }>("POST", "/account/totp"), import("uqr")]);
      const { data, size } = encode(s.url, { border: 2 });
      fresh = { ...s, size, path: data.flatMap((line, y) => line.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : ""))).join("") };
      code = password = error = wrong = "";
      recovery = null;
    } catch (e) {
      notify(explain(e), true);
    }
    busy = false;
  }

  async function turnOn(e: SubmitEvent) {
    e.preventDefault();
    if (!fresh) return;
    busy = true;
    error = wrong = "";
    try {
      recovery = (await api<{ recovery: string[] }>("PUT", "/account/totp", { password, secret: fresh.secret, code: code.replaceAll(" ", "") })).recovery;
      fresh = null;
      await reload();
    } catch (e) {
      error = explain(e);
      wrong = e instanceof ApiError ? e.code : "";
    }
    busy = false;
  }

  async function turnOff() {
    const p = await ask({ title: t("two.off_title"), body: t("two.off_body"), action: t("two.off"), danger: true, input: { label: t("account.old"), type: "password", known: true } });
    if (p === null) return;
    try {
      await api("POST", "/account/totp/off", { password: p });
      recovery = null;
      notify(t("two.is_off"));
      await reload();
    } catch (e) {
      notify(explain(e), true);
    }
  }
</script>

<section class="stack">
  <div>
    <h2>{t("two.title")}</h2>
    <p class="soft">{t("two.lead")}</p>
  </div>
  {#if recovery}
    <div class="note stack">
      <p><strong>{t("two.recovery")}</strong><br />{t("two.recovery_lead")}</p>
      <ul class="mono">{#each recovery as c (c)}<li>{c}</li>{/each}</ul>
      <div class="row">
        <Copy text={recovery.join("\n")} class="button small-button" />
        <button class="button small-button" type="button" onclick={() => (recovery = null)}>{t("two.recovery_done")}</button>
      </div>
    </div>
  {/if}
  {#if account.two_step}
    <p>{t("two.on", { n: account.recovery_left })}</p>
    <button class="button" type="button" onclick={turnOff}>{t("two.off")}</button>
  {:else if fresh}
    <form onsubmit={turnOn} transition:slide={unfold()}>
      <p>{t("two.scan")}</p>
      <!-- Always black on white: some cameras cannot read it the other way. -->
      <svg class="code" viewBox="0 0 {fresh.size} {fresh.size}" role="img" aria-label={t("two.qr")} shape-rendering="crispEdges"><rect width="100%" height="100%" fill="#fff" /><path d={fresh.path} fill="#000" /></svg>
      <div>
        <p class="small soft">{t("two.by_hand")}</p>
        <p class="secret mono">{fresh.secret.match(/.{1,4}/g)?.join(" ")} <Copy picture text={fresh.secret} /></p>
      </div>
      <Field id="two-code" label={t("two.code")} hint={t("two.code_hint")} refused={wrong === "wrong_otp"}>
        <input id="two-code" bind:value={code} required inputmode="numeric" autocomplete="one-time-code" pattern="[0-9 ]{'{'}6,7{'}'}" maxlength="7" />
      </Field>
      <Field id="two-pass" label={t("account.old")} refused={wrong === "wrong_password"}>
        <Password id="two-pass" bind:value={password} required autocomplete="current-password" />
      </Field>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <Submit {busy}>{t("two.turn_on")}</Submit>
        <button class="button" type="button" onclick={() => (fresh = null)}>{t("app.cancel")}</button>
      </div>
    </form>
  {:else}
    <Submit type="button" class="" {busy} onclick={begin}>{t("two.turn_on")}</Submit>
  {/if}
</section>

<style>
  section > :global(.button) {
    justify-self: start;
  }
  .code {
    width: min(100%, 13rem);
    border-radius: 6px;
  }
  .secret {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    overflow-wrap: anywhere;
  }
  ul {
    columns: 2;
    margin: 0;
    padding: 0;
    list-style: none;
    line-height: 1.9;
  }
</style>
