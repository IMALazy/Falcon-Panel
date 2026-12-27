<script lang="ts">
  import type { Snippet } from "svelte";
  import { ApiError, explain } from "../lib/api";
  import { ask } from "../lib/ask.svelte";
  import { notify } from "../lib/app.svelte";
  import { t } from "../lib/i18n.svelte";
  import { pack } from "../lib/look";
  import { write, type Nbt } from "../lib/nbt";
  import NbtTree from "../ui/NbtTree.svelte";
  import Submit from "../ui/Submit.svelte";

  // A file of Minecraft's own data. put saves it, and reload fetches it again.
  let {
    nbt,
    packed,
    exact,
    mtime,
    canWrite,
    running,
    dirty = $bindable(false),
    put,
    reload,
    children,
  }: { nbt: Nbt; packed: boolean; exact: boolean; mtime: string; canWrite: boolean; running: boolean; dirty?: boolean; put: (body: Blob, mtime: string) => Promise<string>; reload: () => void; children: Snippet } = $props();

  // svelte-ignore state_referenced_locally
  let seen = mtime;
  let busy = $state(false);
  let failed = $state(false);
  let tree: ReturnType<typeof NbtTree>;

  async function save() {
    if (busy || !dirty || !canWrite) return;
    busy = true;
    failed = false;
    try {
      const raw = write(nbt);
      seen = await put(new Blob([packed ? await pack(raw) : raw]), seen);
      tree.settled();
    } catch (e) {
      failed = true;
      if (e instanceof ApiError && e.code === "file_changed") {
        if ((await ask({ title: t("files.changed_title"), body: t("nbt.changed"), action: t("files.load_theirs"), cancel: t("files.keep_editing"), danger: true })) !== null) {
          dirty = false;
          reload();
        }
      } else notify(explain(e), true);
    }
    busy = false;
  }
</script>

<div class="row">
  {#if canWrite && exact}<Submit type="button" {busy} {failed} told={t("files.saved")} disabled={!dirty} onclick={save}>{t("files.save")}</Submit>{/if}
  {@render children()}
</div>
{#if canWrite && exact && running}<p class="note">{t("nbt.running")}</p>{/if}
{#if canWrite && !exact}<p class="note">{t("nbt.locked")}</p>{/if}
<NbtTree {nbt} readonly={!canWrite || !exact || busy} bind:dirty bind:this={tree} onsave={save} />
