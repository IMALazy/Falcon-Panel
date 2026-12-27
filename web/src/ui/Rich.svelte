<script lang="ts">
  import Loading from "./Loading.svelte";

  // A description from a mod site, made safe by lib/rich. Reading Markdown is
  // only needed here, so it is loaded only here.
  let { body, html, page }: { body: string; html: boolean; page: string } = $props();
  const reader = import("../lib/rich");
</script>

{#await reader}
  <Loading />
{:then { rich }}
  <div class="rich" {@attach (el) => el.replaceChildren(rich(body, html, page))}></div>
{/await}

<style>
  .rich {
    max-width: 46rem;
    line-height: 1.65;
    overflow-wrap: anywhere;
  }
  .rich :global {
    :where(p, ul, ol, dl, blockquote, pre, details, .wide) {
      margin: 0 0 1rem;
    }
    > :last-child {
      margin-bottom: 0;
    }
    :is(h3, h4, h5, h6) {
      margin: 2rem 0 0.6rem;
      font-weight: 750;
      line-height: 1.3;
    }
    > :first-child {
      margin-top: 0;
    }
    h3 {
      font-size: 1.35rem;
    }
    h4 {
      font-size: 1.15rem;
    }
    :is(h5, h6) {
      font-size: 1rem;
    }
    :is(ul, ol) {
      padding-left: 1.4rem;
    }
    li > :is(ul, ol, p) {
      margin-bottom: 0.3rem;
    }
    blockquote > :last-child {
      margin-bottom: 0;
    }
    li + li {
      margin-top: 0.25rem;
    }
    li::marker {
      color: var(--soft);
    }
    dd {
      margin-left: 1.4rem;
    }
    img {
      max-width: 100%;
      height: auto;
      border-radius: 4px;
      vertical-align: middle;
    }
    hr {
      margin: 2rem 0;
      border: 0;
      border-top: 1px solid var(--line);
    }
    blockquote {
      padding: 0.2rem 0 0.2rem 1rem;
      border-left: 4px solid var(--line);
      color: var(--soft);
    }
    :is(code, kbd) {
      padding: 0.1em 0.35em;
      border-radius: 4px;
      background: var(--raised);
      font-family: ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace;
      font-size: 0.9em;
    }
    pre {
      padding: 0.9rem 1rem;
      border-radius: 6px;
      background: var(--raised);
      overflow-x: auto;
    }
    pre code {
      padding: 0;
      background: none;
      overflow-wrap: normal;
    }
    .wide {
      overflow-x: auto;
    }
    table {
      border-collapse: collapse;
      font-size: 0.9375rem;
      overflow-wrap: normal;
    }
    :is(th, td) {
      padding: 0.5rem 0.9rem 0.5rem 0;
      border-bottom: 1px solid var(--line);
      text-align: left;
      vertical-align: top;
    }
    summary {
      min-height: 44px;
      align-content: center;
      font-weight: 650;
      cursor: pointer;
    }
    .middle {
      text-align: center;
    }
  }
</style>
