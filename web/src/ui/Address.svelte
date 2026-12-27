<script lang="ts">
  // An address on one line. When it does not fit, the name is cut and the port
  // stays; the whole address shows when the mouse rests on it.
  let { text }: { text: string } = $props();
  const parts = $derived(/^(.*?)(:\d+)?$/.exec(text)!);
</script>

<span class="address" data-tip={text}><span class="host">{parts[1]}</span>{#if parts[2]}<span>{parts[2]}</span>{/if}</span>

<style>
  .address {
    display: inline-flex;
    min-width: 0;
    max-width: 100%;
    vertical-align: bottom;
    white-space: nowrap;
  }
  .host {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
