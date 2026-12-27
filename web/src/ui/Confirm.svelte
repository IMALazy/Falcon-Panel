<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  // With mustType, the button unlocks once the person has typed that text.
  let { title, body, action, mustType = "", onconfirm }: { title: string; body: string; action: string; mustType?: string; onconfirm: () => void } = $props();
  let box: HTMLDialogElement;
  let typed = $state("");
  export function open() {
    typed = "";
    box.showModal();
  }
</script>

<dialog bind:this={box} aria-labelledby="confirm-title">
  <form
    method="dialog"
    onsubmit={(e) => {
      if ((e.submitter as HTMLButtonElement | null)?.value === "yes") onconfirm();
    }}
  >
    <h2 id="confirm-title">{title}</h2>
    <p>{body}</p>
    {#if mustType}
      <div class="field">
        <label for="confirm-name">{t("settings.delete_confirm", { name: mustType })}</label>
        <input id="confirm-name" bind:value={typed} autocomplete="off" />
      </div>
    {/if}
    <div class="row">
      <button class="button danger" value="yes" disabled={mustType !== "" && typed.trim() !== mustType}>{action}</button>
      <button class="button" type="button" onclick={() => box.close()}>{t("app.cancel")}</button>
    </div>
  </form>
</dialog>

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
  }
</style>
