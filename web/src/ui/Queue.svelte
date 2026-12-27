<script lang="ts">
  import { slide } from "svelte/transition";
  import { flip } from "svelte/animate";
  import { tick } from "svelte";
  import { bytes, t } from "../lib/i18n.svelte";
  import { row, shift, swap, unfold } from "../lib/motion";
  import type { Upload, Uploads } from "../lib/uploads.svelte";
  import Icon from "./Icon.svelte";
  import Progress from "./Progress.svelte";

  // What is being uploaded, file by file. dir is the open folder: files that go
  // elsewhere say where.
  let { queue, dir }: { queue: Uploads; dir: string } = $props();
  let title = $state<HTMLElement>();

  const of = (state: Upload["state"]) => queue.items.filter((u) => u.state === state);
  const done = $derived(of("done"));
  const taken = $derived(of("taken"));
  const failed = $derived(of("failed"));
  const open = $derived(queue.items.filter((u) => u.state === "waiting" || u.state === "sending"));

  const says = $derived.by(() => {
    if (queue.active) return t("upload.running", { at: done.length + failed.length + 1, n: queue.items.length - taken.length });
    const parts = [];
    if (done.length) parts.push(t("files.uploaded", { n: done.length }));
    if (failed.length) parts.push(t("upload.failed", { n: failed.length }));
    if (taken.length) parts.push(t("upload.taken", { n: taken.length }));
    return parts.join(", ");
  });

  // The button that was pressed goes away with its row.
  async function act(run: () => void) {
    run();
    await tick();
    if (!document.activeElement || document.activeElement === document.body) title?.focus();
  }

  const share = (u: Upload) => (u.file.size ? Math.min(100, Math.floor((u.sent / u.file.size) * 100)) : 0);

  // Once everything went well there is nothing left to decide.
  $effect(() => {
    if (!queue.items.length || done.length < queue.items.length) return;
    const timer = setTimeout(() => queue.drop(queue.items), 5000);
    return () => clearTimeout(timer);
  });
</script>

{#if queue.items.length}
  <section transition:slide={unfold()} aria-label={t("upload.label")}>
    <div class="head">
      <strong class="num" role="status" tabindex="-1" bind:this={title}>{says}</strong>
      <div class="row">
        {#if taken.length > 1}<button class="button small-button" onclick={() => act(() => queue.again(taken))}>{t("upload.replace_all")}</button>{/if}
        {#if failed.length > 1}<button class="button small-button" onclick={() => act(() => queue.again(failed))}>{t("upload.again_all")}</button>{/if}
        {#if open.length > 1}<button class="button small-button" onclick={() => act(() => queue.drop(open))}>{t("upload.cancel_all")}</button>
        {:else if !queue.active}<button class="button small-button" onclick={() => act(() => queue.drop(queue.items))}>{t("app.close")}</button>{/if}
      </div>
    </div>
    <ul>
      {#each queue.items as u (u)}
        <li class={u.state} transition:row animate:flip={shift}>
          <div class="line">
            <div class="what">
              <span class="name">{u.name}</span>
              <span class="small soft">{#if u.state === "failed"}<span class="error">{u.error}</span>{:else if u.state === "taken"}{t("upload.exists")}{:else}{bytes(u.file.size)}{#if u.folder !== dir}, {t("upload.to", { folder: u.folder || t("files.root") })}{/if}{/if}</span>
            </div>
            {#if u.state === "taken"}
              <button class="button small-button" aria-label={t("upload.replace_one", { name: u.name })} onclick={() => act(() => queue.again([u]))}>{t("files.overwrite")}</button>
            {:else if u.state === "failed"}
              <button class="button small-button" aria-label={t("upload.again_one", { name: u.name })} onclick={() => act(() => queue.again([u]))}>{t("upload.again")}</button>
            {:else}
              <span class="state num small">
                {#key u.state}<span in:swap>{#if u.state === "done"}<Icon name="check" /><span class="unseen">{t("upload.done")}</span>{:else if u.state === "sending"}{share(u)}%{:else}{t("upload.waiting")}{/if}</span>{/key}
              </span>
            {/if}
            {#if u.state === "done"}<span class="place"></span>{:else}
              <button class="icon" type="button" aria-label={t(u.state === "taken" ? "upload.skip" : u.state === "failed" ? "upload.forget" : "upload.cancel", { name: u.name })} onclick={() => act(() => queue.drop([u]))}><Icon name="close" size={16} /></button>
            {/if}
          </div>
          {#if u.state === "sending"}<div transition:slide={unfold()}><Progress plain value={{ done: u.sent, total: u.file.size }} label={t("files.uploading", { name: u.name })} /></div>{/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  section {
    padding: 0.8rem 1rem;
    background: var(--raised);
  }
  .head,
  .line {
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }
  .head {
    flex-wrap: wrap;
    justify-content: space-between;
    min-height: 44px;
  }
  .head strong:focus {
    outline: none;
  }
  /* Ten files are followed at a glance, a hundred are scrolled. */
  ul {
    max-height: 18rem;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  li {
    border-top: 1px solid var(--line);
  }
  .line {
    min-height: 52px;
  }
  .what {
    flex: 1;
    min-width: 0;
    line-height: 1.35;
  }
  .what > * {
    display: block;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .waiting .name {
    color: var(--soft);
  }
  .state {
    display: grid;
    justify-items: end;
    min-width: 3.5rem;
  }
  .place {
    width: 44px;
  }
  .button {
    background: var(--bg);
  }
</style>
