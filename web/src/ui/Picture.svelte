<script lang="ts">
  import { t } from "../lib/i18n.svelte";

  let { src, name }: { src: string; name: string } = $props();
  let size = $state({ w: 0, h: 0 });
  function measure(e: Event) {
    const img = e.currentTarget as HTMLImageElement;
    size = { w: img.naturalWidth, h: img.naturalHeight };
  }
</script>

<figure>
  <!-- Icons and textures are tiny; enlarged, their pixels stay sharp. -->
  <img {src} alt={name} class={{ tiny: size.w > 0 && size.w <= 128 && size.h <= 128 }} onload={measure} />
  {#if size.w}<figcaption class="small soft num">{t("files.picture", size)}</figcaption>{/if}
</figure>

<style>
  figure {
    display: grid;
    gap: 0.6rem;
    justify-items: start;
    margin: 0;
  }
  img {
    max-width: 100%;
    max-height: max(16rem, calc(100dvh - 24rem));
    border: 1px solid var(--line);
    /* A pattern behind it, for what is see-through. */
    background: repeating-conic-gradient(var(--raised) 0 25%, var(--bg) 0 50%) 0 0 / 16px 16px;
  }
  .tiny {
    width: 16rem;
    image-rendering: pixelated;
  }
</style>
