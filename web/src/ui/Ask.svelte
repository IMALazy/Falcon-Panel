<script lang="ts">
  import { untrack } from "svelte";
  import { dialog } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";
  import Dialog from "./Dialog.svelte";
  import Field from "./Field.svelte";
  import Password from "./Password.svelte";

  let text = $state("");
</script>

<!-- Keyed by question, so one that follows another starts afresh. -->
{#each dialog.q ? [dialog.q] : [] as q (q)}
  <Dialog titled="ask-title" danger={q.danger} onclose={() => dialog.done(null)}>
    <form
      {@attach () => {
        text = untrack(() => q.input?.value ?? "");
      }}
      onsubmit={(e) => {
        e.preventDefault();
        dialog.done(text);
      }}
    >
      <h2 id="ask-title">{q.title}</h2>
      {#if q.body}<p>{q.body}</p>{/if}
      {#if q.facts}
        <dl>
          {#each q.facts as f (f.label)}<dt>{f.label}</dt><dd>{f.value}</dd>{/each}
        </dl>
      {/if}
      {#if q.links}
        <ul class="links">
          {#each q.links as l (l.href + l.label)}<li>{#if l.href}<a href={l.href} target="_blank" rel="noreferrer">{l.label}</a>{:else}{l.label}{/if}</li>{/each}
        </ul>
      {/if}
      {#if q.input}
        <Field id="ask-text" label={q.input.label} hint={q.input.hint}>
          {#if q.input.type === "password"}
            <Password id="ask-text" bind:value={text} required={!q.input.optional} minlength={q.input.minlength} autocomplete="new-password" />
          {:else}
            <input id="ask-text" bind:value={text} required={!q.input.optional} autocomplete="off" spellcheck="false" />
          {/if}
        </Field>
      {:else if q.mustType}
        <Field id="ask-text" label={t("settings.delete_confirm", { name: q.mustType })}>
          <input id="ask-text" bind:value={text} autocomplete="off" />
        </Field>
      {/if}
      <div class="row">
        <button class={["button", q.danger ? "danger" : "main"]} disabled={q.mustType !== undefined && text.trim() !== q.mustType}>{q.action}</button>
        {#if q.other}<button class={["button", { danger: q.other.danger }]} type="button" onclick={() => dialog.done("other")}>{q.other.action}</button>{/if}
        <!-- Enter must not be enough to destroy something. -->
        <!-- svelte-ignore a11y_autofocus -->
        <button class="button" type="button" autofocus={q.danger && !q.input && !q.mustType} onclick={() => dialog.done(null)}>{q.cancel ?? t("app.cancel")}</button>
      </div>
    </form>
  </Dialog>
{/each}

<style>
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0.35rem 1.2rem;
    max-height: 14rem;
    margin: 0;
    overflow-y: auto;
    scrollbar-width: thin;
  }
  dt {
    color: var(--soft);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .links {
    max-height: 14rem;
    margin: 0;
    padding-left: 1.2rem;
    overflow: hidden auto;
    overflow-wrap: anywhere;
    scrollbar-width: thin;
  }
</style>
