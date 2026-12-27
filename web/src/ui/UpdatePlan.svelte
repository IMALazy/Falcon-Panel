<script lang="ts" module>
  interface Row {
    name: string;
    title: string;
    from: string;
    to: string;
    page?: string;
    reason?: string;
    detail?: string;
  }
  export interface Plan {
    token: string;
    updates: Row[];
    added: { title: string; version: string }[];
    skipped: Row[];
  }
</script>

<script lang="ts">
  import { ApiError, explain } from "../lib/api";
  import { t } from "../lib/i18n.svelte";
  import Dialog from "./Dialog.svelte";

  // Shows what an update would do before it is done.
  let { plan, onyes, onclose }: { plan: Plan; onyes: () => void; onclose: () => void } = $props();
</script>

<Dialog titled="plan-title" {onclose}>
  <div class="stack">
    <h2 id="plan-title">{t("addon.plan_title")}</h2>
    <p>{t(plan.updates.length ? "addon.update_all_body" : "addon.plan_none")}</p>
    <div class="lists">
      {#if plan.updates.length}
        <h3>{t("addon.plan_updates", { n: plan.updates.length })}</h3>
        <ul>
          {#each plan.updates as r (r.name)}<li>{r.title}<p class="small soft num">{t("addon.to", { old: r.from, new: r.to })}</p></li>{/each}
        </ul>
      {/if}
      {#if plan.added.length}
        <h3>{t("addon.plan_added", { n: plan.added.length })}</h3>
        <ul>
          {#each plan.added as r, i (i)}<li>{r.title}<p class="small soft num">{r.version}</p></li>{/each}
        </ul>
      {/if}
      {#if plan.skipped.length}
        <h3>{t("addon.plan_skipped", { n: plan.skipped.length })}</h3>
        <ul>
          {#each plan.skipped as r (r.name)}
            <li>
              {#if r.page}<a href={r.page} target="_blank" rel="noreferrer">{r.title}</a>{:else}{r.title}{/if}
              <p class="small num">{t("addon.to", { old: r.from, new: r.to })}</p>
              <p class="small">{explain(new ApiError(r.reason ?? "internal", r.detail))}</p>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
    <div class="row">
      {#if plan.updates.length}<button class="button main" onclick={onyes}>{t("addon.plan_go", { n: plan.updates.length })}</button>{/if}
      <button class="button" onclick={onclose}>{t(plan.updates.length ? "app.cancel" : "app.close")}</button>
    </div>
  </div>
</Dialog>

<style>
  .lists {
    max-height: 50dvh;
    overflow-y: auto;
    scrollbar-width: thin;
  }
  h3 {
    font-size: 1rem;
    font-weight: 700;
  }
  ul {
    margin: 0.25rem 0 1.25rem;
    padding: 0;
    list-style: none;
  }
  li {
    padding: 0.5rem 0;
    border-bottom: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
</style>
