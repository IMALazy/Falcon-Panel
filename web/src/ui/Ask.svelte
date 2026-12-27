<script lang="ts">
  import { dialog, type Question } from "../lib/ask.svelte";
  import { t } from "../lib/i18n.svelte";

  let text = $state("");

  function show(q: Question) {
    text = q.input?.value ?? "";
    return (el: HTMLDialogElement) => el.showModal();
  }
</script>

{#if dialog.q}
  {const q = $derived(dialog.q)}
  <dialog {@attach show(q)} aria-labelledby="ask-title" onclose={() => dialog.done(null)}>
    <form
      onsubmit={(e) => {
        e.preventDefault();
        dialog.done(text);
      }}
    >
      <h2 id="ask-title">{q.title}</h2>
      {#if q.body}<p>{q.body}</p>{/if}
      {#if q.links}
        <ul class="links">
          {#each q.links as l (l.href + l.label)}<li>{#if l.href}<a href={l.href} target="_blank" rel="noreferrer">{l.label}</a>{:else}{l.label}{/if}</li>{/each}
        </ul>
      {/if}
      {#if q.input}
        <div class="field">
          <label for="ask-text">{q.input.label}</label>
          <input id="ask-text" type={q.input.type ?? "text"} bind:value={text} required={!q.input.optional} minlength={q.input.minlength} autocomplete={q.input.type === "password" ? "new-password" : "off"} spellcheck="false" />
          {#if q.input.hint}<p class="hint">{q.input.hint}</p>{/if}
        </div>
      {:else if q.mustType}
        <div class="field">
          <label for="ask-text">{t("settings.delete_confirm", { name: q.mustType })}</label>
          <input id="ask-text" bind:value={text} autocomplete="off" />
        </div>
      {/if}
      <div class="row">
        <button class={["button", q.danger ? "danger" : "main"]} disabled={q.mustType !== undefined && text.trim() !== q.mustType}>{q.action}</button>
        <button class="button" type="button" onclick={() => dialog.done(null)}>{q.cancel ?? t("app.cancel")}</button>
      </div>
    </form>
  </dialog>
{/if}

<style>
  .links {
    max-height: 14rem;
    margin: 0;
    padding-left: 1.2rem;
    overflow-y: auto;
  }
</style>
