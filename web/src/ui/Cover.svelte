<script lang="ts">
  // The picture of a mod, plugin or modpack. Many have none, or one that does
  // not load, and then the first letter of the name takes its place.
  let { src, name, off = false, size = 44 }: { src?: string; name: string; off?: boolean; size?: number } = $props();

  let broken = $state("");
  const letter = $derived((/\p{L}/u.exec(name) ?? /\p{N}/u.exec(name))?.[0].toUpperCase() ?? "?");
</script>

{#if src && src !== broken}
  <img class={{ off }} {src} alt="" width={size} height={size} style:--size="{size}px" loading="lazy" onerror={() => (broken = src)} />
{:else}
  <span class={{ off }} style:--size="{size}px" aria-hidden="true">{letter}</span>
{/if}

<style>
  img,
  span {
    flex: none;
    width: var(--size);
    height: var(--size);
    border-radius: 6px;
    background: var(--raised);
    object-fit: cover;
  }
  span {
    display: grid;
    place-items: center;
    background: linear-gradient(115deg, var(--line) 50%, var(--raised) calc(50% + 1px));
    font-size: calc(var(--size) * 0.45);
    font-weight: 800;
    user-select: none;
  }
  .off {
    filter: grayscale(1);
    opacity: 0.6;
  }
</style>
