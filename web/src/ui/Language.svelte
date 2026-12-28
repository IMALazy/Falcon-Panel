<script lang="ts">
  import { notify } from "../lib/app.svelte";
  import { lang, languages, speak, t, type Lang } from "../lib/i18n.svelte";
  import Select from "./Select.svelte";
  let { id }: { id?: string } = $props();

  async function choose(v: Lang) {
    try {
      await speak(v);
    } catch {
      notify(t("err.network"), true);
    }
  }
</script>

<Select {id} label={t("account.language")} bind:value={() => lang.value, choose} options={languages} />
