<script lang="ts" module>
  export interface Shot {
    small: string;
    full: string;
    title?: string;
    about?: string;
  }
</script>

<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { picture } from "../lib/links";
  import Dialog from "./Dialog.svelte";
  import Icon from "./Icon.svelte";

  // Pictures of a mod. One that is pressed opens large, and the arrows go on to
  // the next.
  let { shots, page }: { shots: Shot[]; page: string } = $props();
  let at = $state(-1);
  const shot = $derived(shots[at]);
  const step = (by: number) => (at = (at + by + shots.length) % shots.length);
  const name = (s: Shot, i: number) => s.title || t("mod.shot", { n: i + 1 });
</script>

<ul>
  {#each shots as s, i (i)}
    <li>
      <button type="button" aria-haspopup="dialog" onclick={() => (at = i)}>
        <img src={picture(s.small, page)} alt={name(s, i)} loading="lazy" decoding="async" />
        {#if s.title}<span class="small">{s.title}</span>{/if}
      </button>
    </li>
  {/each}
</ul>

{#if shot}
  <Dialog titled="shot-title" large onclose={() => (at = -1)}>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="viewer"
      onkeydown={(e) => {
        if (shots.length < 2 || (e.key !== "ArrowLeft" && e.key !== "ArrowRight")) return;
        e.preventDefault();
        step(e.key === "ArrowLeft" ? -1 : 1);
      }}
    >
      <div class="stage">{#key at}<img src={picture(shot.full, page)} alt={name(shot, at)} />{/key}</div>
      <div class="foot">
        <div class="words">
          <h2 id="shot-title" tabindex="-1">{name(shot, at)}</h2>
          {#if shot.about}<p class="small soft">{shot.about}</p>{/if}
        </div>
        <div class="row">
          {#if shots.length > 1}
            <button type="button" class="icon" aria-label={t("mod.shot_back")} onclick={() => step(-1)}><Icon name="left" /></button>
            <span class="num small" role="status">{t("console.position", { at: at + 1, total: shots.length })}</span>
            <button type="button" class="icon" aria-label={t("mod.shot_next")} onclick={() => step(1)}><Icon name="right" /></button>
          {/if}
          <button type="button" class="icon" aria-label={t("app.close")} onclick={() => (at = -1)}><Icon name="close" /></button>
        </div>
      </div>
    </div>
  </Dialog>
{/if}

<style>
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 14rem), 1fr));
    gap: 1.25rem 1rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li button {
    display: grid;
    gap: 0.45rem;
    width: 100%;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 650;
    text-align: left;
    cursor: pointer;
  }
  li img {
    width: 100%;
    aspect-ratio: 16 / 9;
    border-radius: 6px;
    background: var(--raised);
    object-fit: cover;
    transition: opacity var(--quick);
  }
  li button:hover img {
    opacity: 0.8;
  }
  li button:hover span {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .viewer {
    display: grid;
    grid-template-rows: minmax(0, 1fr) auto;
    height: 100%;
  }
  .stage {
    display: grid;
    min-height: 0;
    place-items: center;
    background: #000;
  }
  .stage img {
    max-width: 100%;
    max-height: 100%;
    min-height: 0;
    object-fit: contain;
  }
  .foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.4rem 1rem;
    padding: 0.7rem 0.7rem 0.7rem 1.25rem;
  }
  .foot .row {
    flex: none;
    flex-wrap: nowrap;
    gap: 0.2rem;
  }
  .words {
    min-width: 0;
    max-height: 7rem;
    overflow-y: auto;
    overflow-wrap: anywhere;
  }
  h2 {
    outline: 0;
    font-size: 1rem;
  }
  @media (max-width: 600px) {
    .foot {
      flex-direction: column;
      align-items: stretch;
      padding: 0.8rem;
    }
    .foot .row {
      justify-content: space-between;
    }
  }
</style>
