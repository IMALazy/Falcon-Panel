<script lang="ts">
  import type { Snippet } from "svelte";
  import { lang, t } from "../lib/i18n.svelte";
  import Falcon from "./Falcon.svelte";
  let { children }: { children: Snippet } = $props();
  const insecure = location.protocol === "http:" && !["localhost", "127.0.0.1", "[::1]"].includes(location.hostname);
</script>

<div class="gate">
  <div class="mark"><Falcon width={220} /></div>
  <main>
    {@render children()}
    {#if insecure}<p class="small soft">{t("app.insecure")}</p>{/if}
    <p class="small langs">
      <button class="link" lang="id" aria-pressed={lang.value === "id"} onclick={() => (lang.value = "id")}>Bahasa Indonesia</button>
      <button class="link" lang="en" aria-pressed={lang.value === "en"} onclick={() => (lang.value = "en")}>English</button>
    </p>
  </main>
</div>

<style>
  .gate {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
    min-height: 100dvh;
  }
  .mark {
    display: grid;
    place-items: center;
    padding: 2rem;
    background: var(--ink);
    color: var(--on-ink);
    clip-path: polygon(0 0, 100% 0, calc(100% - 70px) 100%, 0 100%);
  }
  .mark :global(svg) {
    max-width: 60%;
  }
  main {
    align-self: center;
    display: grid;
    gap: 1.5rem;
    width: min(100% - 3rem, 26rem);
    margin: 0 auto;
    padding: 2rem 0;
  }
  .langs {
    display: flex;
    gap: 1.2rem;
  }
  .langs [aria-pressed="true"] {
    font-weight: 700;
    text-decoration: none;
  }
  @media (max-width: 720px) {
    .gate {
      grid-template-columns: 1fr;
      grid-template-rows: auto 1fr;
    }
    .mark {
      clip-path: polygon(0 0, 100% 0, 100% calc(100% - 28px), 0 100%);
      padding: 1.5rem 1.5rem 2.5rem;
    }
    .mark :global(svg) {
      width: 96px;
    }
    main {
      align-self: start;
    }
  }
</style>
