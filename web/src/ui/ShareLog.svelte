<script lang="ts">
  import { untrack } from "svelte";
  import { api, ApiError, explain } from "../lib/api";
  import { date, t } from "../lib/i18n.svelte";
  import { keep, last, MOST, ready, type Shared } from "../lib/share";
  import Copy from "./Copy.svelte";
  import Loading from "./Loading.svelte";
  import Popup from "./Popup.svelte";
  import Segments from "./Segments.svelte";

  // Puts a log on mclo.gs, after showing what will be sent. file says whether
  // the whole log can be read, seen is what the console holds.
  let { id, file, seen, onclose }: { id: string; file: boolean; seen: string; onclose: () => void } = $props();

  const SHOWN = 300;
  let whole = $state(untrack(() => file));
  let log = $state.raw<string | null>(null); // the whole log, once read
  let error = $state("");
  let busy = $state(false);
  let shared = $state.raw<Shared | null>(untrack(() => last(id)));
  let fresh = $state(false); // shared just now

  // Taken once, so that it does not change while someone reads it.
  const held = untrack(() => seen);
  const text = $derived(whole ? log : held);
  const out = $derived(text === null ? null : ready(text));
  const end = $derived(out?.text.split("\n").slice(-SHOWN).join("\n") ?? "");

  async function read() {
    const res = await fetch(`/api/servers/${id}/file?${new URLSearchParams({ path: "logs/latest.log" })}`, { headers: { Range: `bytes=-${MOST}` } }).catch(() => null);
    if (!res) throw new ApiError("network");
    if (res.status === 416) return ""; // empty
    if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error ?? "internal");
    const all = await res.text();
    // Only the end of a long file: it may begin in the middle of a line.
    return /^bytes [1-9]/.test(res.headers.get("Content-Range") ?? "") ? all.slice(all.indexOf("\n") + 1) : all;
  }
  if (untrack(() => file))
    read().then(
      (l) => (log = l),
      (e) => {
        error = explain(e);
        whole = false;
        log = "";
      },
    );

  async function share() {
    if (!out?.text) return;
    busy = true;
    error = "";
    try {
      const res = await fetch(`/api/servers/${id}/share`, { method: "POST", body: out.text }).catch(() => null);
      if (!res) throw new ApiError("network");
      const got = await res.json().catch(() => null);
      if (!res.ok) throw new ApiError(got?.error ?? "internal", got?.detail);
      shared = got as Shared;
      keep(id, shared);
      fresh = true;
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }

  async function remove() {
    if (!shared) return;
    busy = true;
    error = "";
    try {
      await api("DELETE", `/servers/${id}/share`, { id: shared.id, token: shared.token });
      shared = null;
      fresh = false;
      keep(id, null);
    } catch (e) {
      error = explain(e);
    }
    busy = false;
  }
</script>

<Popup title={t("share.title")} wide {onclose}>
  <div class="stack">
    {#if shared}
      <section>
        <p class="small">{t(fresh ? "share.done" : "share.before")}</p>
        <p class="row"><a href={shared.url} target="_blank" rel="noreferrer">{shared.url.replace("https://", "")}</a><Copy picture text={shared.url} /></p>
        <p class="small soft">{t("share.expires", { date: date(shared.expires * 1000) })}</p>
        <button type="button" class="link small" disabled={busy} onclick={remove}>{t("share.delete")}</button>
      </section>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if !fresh}
      <p>{t("share.about")}</p>
      {#if file}<Segments label={t("share.what")} bind:value={whole} options={[{ value: true, label: t("share.whole") }, { value: false, label: t("share.console") }]} />{/if}
      {#if !out}
        <Loading />
      {:else if !out.text}
        <p class="soft">{t("share.empty")}</p>
      {:else}
        <div class="see">
          <p class="small soft num">{t(out.lines > SHOWN ? "share.lines_end" : "share.lines", { n: out.lines, shown: SHOWN })}{" "}{t(out.hidden ? "share.hidden" : "share.hidden_none", { n: out.hidden })}{#if out.cut}{" "}{t("share.cut")}{/if}</p>
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <pre class="mono" role="region" aria-label={t("share.preview")} tabindex="0" {@attach (el) => el.scrollTo(0, (void end, el.scrollHeight))}>{end}</pre>
        </div>
      {/if}
      <div class="row">
        <button type="button" class="button main" disabled={busy || !out?.text} onclick={share}>{t(busy ? "share.sending" : "share.send")}</button>
        <button type="button" class="button" onclick={onclose}>{t("app.cancel")}</button>
      </div>
    {/if}
  </div>
</Popup>

<style>
  .stack {
    grid-template-columns: minmax(0, 1fr);
    gap: 1.1rem;
  }
  section {
    display: grid;
    justify-items: start;
    gap: 0.15rem;
    padding: 0.9rem 1.1rem;
    background: var(--raised);
    clip-path: polygon(0 0, 100% 0, calc(100% - 14px) 100%, 0 100%);
  }
  section .row {
    gap: 0.3rem;
    font-size: 1.15rem;
    font-weight: 700;
  }
  section button {
    margin-top: 0.4rem;
  }
  .see {
    display: grid;
    gap: 0.4rem;
  }
  pre {
    height: min(18rem, 38dvh);
    margin: 0;
    padding: 0.8rem 1rem;
    background: var(--log);
    color: #d2d2ce;
    color-scheme: dark;
    border: 1px solid var(--line);
    border-radius: 6px;
    font-size: 0.75rem;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    overflow-y: auto;
  }
</style>
