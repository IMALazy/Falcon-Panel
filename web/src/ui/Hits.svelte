<script lang="ts" module>
  export interface Found {
    hits: { path: string; dir: boolean; lines?: { n: number; text: string }[] }[];
    more: boolean;
  }
</script>

<script lang="ts">
  import { t } from "../lib/i18n.svelte";
  import { pieces } from "../lib/logs";

  // What a search through a server's files found. Names and lines lead there.
  let { found, query, link }: { found: Found; query: string; link: (path: string, dir: boolean, line?: number) => string } = $props();
  const base = (p: string) => p.split("/").at(-1)!;
  const folder = (p: string) => p.split("/").slice(0, -1).join("/");
</script>

{#snippet marked(s: string)}{#each pieces(s, query) as w, i (i)}{#if i % 2}<mark>{w}</mark>{:else}{w}{/if}{/each}{/snippet}

<p class="small soft num" role="status">{t(found.hits.length ? (found.more ? "files.found_more" : "files.found") : found.more ? "files.found_late" : "files.found_none", { n: found.hits.length })}</p>
{#if found.hits.length}
  <ul>
    {#each found.hits as h (h.path)}
      <li>
        <svg viewBox="0 0 20 20" width="20" aria-hidden="true">
          {#if h.dir}<path fill="currentColor" d="M1 4h6l2 2h10v11H1z" />{:else}<path fill="none" stroke="currentColor" stroke-width="1.5" d="M4 1.8h8l4 4v12.4H4z M12 1.8v4h4" />{/if}
        </svg>
        <div>
          <a class="name" href={link(h.path, h.dir)}>{#if h.lines}{base(h.path)}{:else}{@render marked(base(h.path))}{/if}</a>
          {#if folder(h.path)}<span class="small soft">{folder(h.path)}</span>{/if}
          {#each h.lines ?? [] as l (l.n)}
            <a class="line mono" href={link(h.path, false, l.n)} aria-label={t("files.found_line", { n: l.n, text: l.text })}><span class="num">{l.n}</span><span>{@render marked(l.text)}</span></a>
          {/each}
        </div>
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul {
    margin: 0;
    padding: 0;
    border-top: 1px solid var(--line);
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr);
    gap: 0.6rem;
    padding: 0.7rem 0;
    border-bottom: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  svg {
    margin-top: 0.15rem;
  }
  .name {
    margin-right: 0.6rem;
    font-weight: 650;
    text-decoration: none;
  }
  .name:hover {
    text-decoration: underline;
  }
  .line {
    display: grid;
    grid-template-columns: minmax(1.4rem, auto) minmax(0, 1fr);
    gap: 0.7rem;
    padding: 0.2rem 0;
    font-size: 0.8125rem;
    line-height: 1.5;
    text-decoration: none;
  }
  .line:first-of-type {
    margin-top: 0.3rem;
  }
  .line:hover {
    background: var(--raised);
  }
  .line .num {
    color: var(--soft);
    text-align: right;
  }
  mark {
    background: none;
    color: inherit;
    font-weight: 750;
    text-decoration: underline;
    text-decoration-thickness: 2px;
    text-underline-offset: 3px;
  }
  @media (pointer: coarse), (max-width: 820px) {
    .name {
      display: inline-flex;
      align-items: center;
      min-height: 44px;
      margin-block: -0.6rem;
    }
    .line {
      min-height: 44px;
      align-items: center;
    }
  }
</style>
