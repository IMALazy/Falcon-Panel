<script lang="ts">
  import { api, ApiError, explain, type Server } from "../lib/api";
  import { go, leaving, notify, route, session } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";
  import { openMenu, toggleMenu, type Item } from "../lib/menu.svelte";
  import Editor from "../ui/Editor.svelte";
  import Icon from "../ui/Icon.svelte";

  let { server, running }: { server: Server; running: boolean } = $props();

  interface Entry {
    name: string;
    dir: boolean;
    size: number;
    mtime: number;
  }

  const MAX_EDIT = 2 * 2 ** 20;
  const base = $derived(`/servers/${server.id}`);
  const canWrite = $derived(server.perms.includes("files_write"));

  // The open folder and file are in the address, so Back works as expected.
  const query = $derived(new URLSearchParams(route.path.split("?")[1] ?? ""));
  const dir = $derived(query.get("path") ?? "");
  const file = $derived(query.get("file") ?? "");
  const join = (name: string, folder = dir) => (folder ? `${folder}/${name}` : name);
  const link = (path: string, open = "") => `/server/${server.id}/files?${new URLSearchParams({ path, ...(open && { file: open }) })}`;
  const crumbs = $derived(dir ? dir.split("/").map((name, i, all) => ({ name, path: all.slice(0, i + 1).join("/") })) : []);

  let list = $state.raw<Entry[] | null>(null);
  let error = $state("");
  let picked = $state<string[]>([]);
  let busy = $state(false);
  let upload = $state<{ name: string; done: number; total: number } | null>(null);
  let over = $state(false);
  let chooser = $state.raw<HTMLInputElement>();

  let doc = $state.raw<{ path: string; text: string; mtime: string } | null>(null);
  let draft = $state("");
  const dirty = $derived(doc !== null && draft !== doc.text);

  async function load(folder: string) {
    try {
      const got = await api<Entry[]>("GET", `${base}/files?${new URLSearchParams({ path: folder })}`);
      if (folder !== dir) return;
      list = got.sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name, undefined, { numeric: true }));
      error = "";
    } catch (e) {
      list = null;
      error = explain(e);
    }
  }
  $effect(() => {
    picked = [];
    list = null;
    load(dir);
  });

  $effect(() => {
    const path = file ? join(file) : "";
    doc = null;
    if (path) openFile(path);
  });

  async function openFile(path: string) {
    try {
      const res = await fetch(`/api${base}/file?${new URLSearchParams({ path })}`);
      if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error ?? "internal");
      if (Number(res.headers.get("Content-Length")) > MAX_EDIT) throw new Error("size");
      const raw = new Uint8Array(await res.arrayBuffer());
      if (raw.includes(0)) throw new Error("binary");
      // Refuse rather than damage a file in another encoding.
      const text = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(raw);
      if (path !== join(file)) return;
      doc = { path, text, mtime: res.headers.get("X-Modified") ?? "" };
      draft = text;
    } catch (e) {
      notify(e instanceof ApiError ? explain(e) : t("files.not_text"), true);
      go(link(dir));
    }
  }

  async function put(path: string, body: string, how: Record<string, string>) {
    const res = await fetch(`/api${base}/file?${new URLSearchParams({ path, ...how })}`, { method: "PUT", body }).catch(() => null);
    if (!res) throw new ApiError("network");
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new ApiError(data?.error ?? "internal", data?.detail);
    return data as Entry;
  }

  async function save(force = false) {
    if (!doc || !canWrite || busy) return;
    const text = draft;
    busy = true;
    try {
      const f = await put(doc.path, text, force ? { overwrite: "1" } : { mtime: doc.mtime });
      doc = { ...doc, text, mtime: String(f.mtime) };
      notify(running ? `${t("files.saved")}. ${t("files.running_hint")}` : t("files.saved"));
      load(dir);
    } catch (e) {
      if (e instanceof ApiError && e.code === "file_changed") {
        busy = false;
        if ((await ask({ title: t("files.changed_title"), body: t("files.changed_body"), action: t("files.save_anyway"), danger: true })) !== null) await save(true);
        return;
      }
      notify(explain(e), true);
    }
    busy = false;
  }

  $effect(() => {
    if (!dirty) return;
    leaving.check = async () => (await ask({ title: t("files.unsaved"), action: t("files.discard"), danger: true })) !== null;
    return () => (leaving.check = null);
  });

  // change runs one operation and shows the result.
  async function change(op: string, more: { path?: string; names?: string[]; to?: string }) {
    busy = true;
    try {
      await api("POST", `${base}/files`, { op, path: dir, ...more });
      notify(t("files.done"));
      picked = [];
    } catch (e) {
      notify(explain(e), true);
    }
    busy = false;
    await load(dir);
  }

  async function newFolder() {
    const name = await ask({ title: t("files.new_folder"), action: t("files.new_folder"), input: { label: t("files.folder_name") } });
    if (name) await change("mkdir", { path: join(name.trim()) });
  }

  async function newFile() {
    const name = (await ask({ title: t("files.new_file"), action: t("files.new_file"), input: { label: t("files.file_name") } }))?.trim();
    if (!name) return;
    try {
      await put(join(name), "", {});
      await load(dir);
      go(link(dir, name));
    } catch (e) {
      notify(explain(e), true);
    }
  }

  async function rename(name: string) {
    const to = await ask({ title: t("files.rename"), action: t("files.rename"), input: { label: t("files.new_name"), value: name } });
    if (to && to !== name) await change("rename", { path: join(name), to: to.trim() });
  }

  async function move() {
    const to = await ask({ title: t("files.move"), action: t("files.move"), input: { label: t("files.move_to"), value: dir, hint: t("files.move_hint"), optional: true } });
    if (to !== null) await change("move", { names: picked, to });
  }

  async function zip() {
    const to = await ask({ title: t("files.zip"), action: t("files.zip"), input: { label: t("files.zip_name"), value: `${picked.length === 1 ? picked[0] : crumbs.at(-1)?.name || server.name}.zip` } });
    if (to) await change("zip", { names: picked, to: to.trim() });
  }

  async function remove() {
    const title = picked.length === 1 ? t("files.delete_one", { name: picked[0] }) : t("files.delete_title", { n: picked.length });
    if ((await ask({ title, body: t("files.delete_body"), action: t("files.delete"), danger: true })) !== null) await change("delete", { names: picked });
  }

  // XMLHttpRequest, because fetch cannot report upload progress.
  function send(f: File, how: Record<string, string>): Promise<void> {
    return new Promise((resolve, reject) => {
      const x = new XMLHttpRequest();
      x.open("PUT", `/api${base}/file?${new URLSearchParams({ path: join(f.name), ...how })}`);
      x.responseType = "json";
      x.upload.onprogress = (e) => (upload = { name: f.name, done: e.loaded, total: e.total });
      x.onload = () => (x.status < 300 ? resolve() : reject(new ApiError(x.response?.error ?? "internal", x.response?.detail)));
      x.onerror = () => reject(new ApiError("network"));
      x.send(f);
    });
  }

  async function uploadAll(files: Iterable<File>) {
    let n = 0;
    let packed = "";
    for (const f of files) {
      upload = { name: f.name, done: 0, total: f.size };
      try {
        // Ask first, instead of sending a big file only to have it refused.
        const exists = list?.some((e) => e.name === f.name);
        if (exists && (await ask({ title: t("files.overwrite_title", { name: f.name }), body: t("files.overwrite_body"), action: t("files.overwrite") })) === null) continue;
        const node = await api<{ disk_free: number }>("GET", `${base}/node`);
        if (f.size > node.disk_free) throw new ApiError("disk_full");
        await send(f, exists ? { overwrite: "1" } : {});
        n++;
        if (isArchive(f.name)) packed = f.name;
      } catch (e) {
        notify(`${f.name}: ${explain(e)}`, true);
        break;
      }
    }
    upload = null;
    if (n) notify(t("files.uploaded", { n }));
    const here = dir;
    await load(here);
    // Most people upload an archive to unpack it.
    if (n === 1 && packed && (await ask({ title: t("files.unzip_title", { name: packed }), body: t("files.unzip_body"), action: t("files.unzip"), cancel: t("files.unzip_later") })) !== null && dir === here) {
      await change("unzip", { names: [packed] });
    }
  }

  function drop(e: DragEvent) {
    e.preventDefault();
    over = false;
    if (canWrite && e.dataTransfer?.files.length) uploadAll([...e.dataTransfer.files]);
  }

  const one = $derived(picked.length === 1 ? list?.find((e) => e.name === picked[0]) : undefined);
  const isArchive = (name: string) => /\.(zip|tar\.gz|tgz|tar\.xz|txz)$/i.test(name);
  const href = (e: Entry) => `/api${base}/${e.dir ? "zip" : "file"}?${new URLSearchParams({ path: join(e.name) })}`;

  // What can be done with the picked items; the buttons and the menu share it.
  const actions = $derived.by(() => {
    const all: Item[] = [];
    if (one) all.push({ label: t("files.download"), href: href(one), download: true });
    if (!canWrite || !picked.length) return all;
    if (one && !one.dir && isArchive(one.name)) all.push({ label: t("files.unzip"), run: () => change("unzip", { names: picked }) });
    if (one) all.push({ label: t("files.rename"), run: () => rename(one.name) });
    all.push({ label: t("files.move"), run: move }, { label: t("files.zip"), run: zip }, { label: t("files.delete"), run: remove, danger: true });
    return all;
  });
  const adding = $derived<Item[]>(
    canWrite
      ? [
          { label: t("files.upload"), run: () => chooser?.click() },
          { label: t("files.new_folder"), run: newFolder },
          { label: t("files.new_file"), run: newFile },
        ]
      : [],
  );

  function pickFor(e: Entry): [string, Item[]] {
    if (!picked.includes(e.name)) picked = [e.name];
    const open: Item = { label: t("files.open"), href: "#" + (e.dir ? link(join(e.name)) : link(dir, e.name)) };
    return [t("files.actions", { name: one?.name ?? t("files.selected", { n: picked.length }) }), one && !isArchive(one.name) ? [open, ...actions] : actions];
  }

  function rightClick(ev: MouseEvent, e: Entry | null) {
    if (busy || upload) return;
    ev.preventDefault();
    ev.stopPropagation();
    const at = { x: ev.clientX, y: ev.clientY };
    if (e) openMenu(...pickFor(e), (ev.currentTarget as HTMLElement).querySelector("a"), at);
    else openMenu(t("tab.files"), adding, null, at);
  }
</script>

<svelte:window
  onbeforeunload={(e) => {
    if (dirty || upload) e.preventDefault();
  }}
/>

<nav class="crumbs" aria-label={t("tab.files")}>
  <a href="#{link('')}">{t("files.root")}</a>
  {#each crumbs as c (c.path)}<span aria-hidden="true">/</span><a href="#{link(c.path)}">{c.name}</a>{/each}
  {#if file}<span aria-hidden="true">/</span><strong>{file}</strong>{/if}
</nav>

{#if file}
  <div class="stack">
    <div class="row">
      {#if canWrite}<button class="button main" disabled={!dirty || busy} onclick={() => save()}>{t("files.save")}</button>{/if}
      <button class="button" onclick={() => go(link(dir))}>{t("files.back")}</button>
    </div>
    {#if doc}
      {#key doc.path}<Editor name={file} text={doc.text} readonly={!canWrite} onchange={(v) => (draft = v)} onsave={() => save()} />{/key}
    {:else}
      <p role="status">{t("app.loading")}</p>
    {/if}
  </div>
{:else}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class={["drop", { over }]}
    ondragover={(e) => {
      e.preventDefault();
      over = canWrite;
    }}
    ondragleave={(e) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node | null)) over = false;
    }}
    ondrop={drop}
    oncontextmenu={(e) => canWrite && !(e.target as HTMLElement).closest("input, button, .tools a") && rightClick(e, null)}
  >
    <div class="tools row">
      {#if picked.length}
        <strong class="num">{t("files.selected", { n: picked.length })}</strong>
        {#each actions as a (a.label)}
          {#if a.href}<a class="button small-button" href={a.href} download>{a.label}</a>{:else}<button class={["button small-button", { danger: a.danger }]} disabled={busy} onclick={a.run}>{a.label}</button>{/if}
        {/each}
      {:else if canWrite}
        {#each adding as a, i (a.label)}<button class={["button small-button", { main: i === 0 }]} disabled={!!upload} onclick={a.run}>{a.label}</button>{/each}
      {/if}
      {#if busy}<span role="status">{t("files.working")}</span>{/if}
    </div>
    <input type="file" multiple hidden bind:this={chooser} onchange={(e) => (uploadAll([...(e.currentTarget.files ?? [])]), (e.currentTarget.value = ""))} />

    {#if upload}
      <div class="note" role="status">
        <progress max={upload.total || 1} value={upload.done}></progress>
        <p class="small num">{t("files.uploading", { name: upload.name })} {bytes(upload.done)} / {bytes(upload.total)}</p>
      </div>
    {:else if over}
      <p class="note">{t("files.drop")}</p>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}

    {#if list?.length === 0}
      <p class="soft">{t("files.empty")}</p>
    {:else if list}
      <table>
        <thead>
          <tr>
            <th><input type="checkbox" aria-label={t("files.select_all")} checked={picked.length === list.length} onchange={(e) => (picked = e.currentTarget.checked ? list!.map((x) => x.name) : [])} /></th>
            <th>{t("files.name")}</th>
            <th class="size">{t("files.size")}</th>
            <th class="date">{t("files.modified")}</th>
            <th class="more"></th>
          </tr>
        </thead>
        <tbody>
          {#each list as e (e.name)}
            <tr class={{ on: picked.includes(e.name) }} oncontextmenu={(ev) => rightClick(ev, e)}>
              <td><input type="checkbox" value={e.name} bind:group={picked} aria-label={t("files.select", { name: e.name })} /></td>
              <td class="name">
                <svg viewBox="0 0 20 20" width="20" aria-hidden="true">
                  {#if e.dir}<path fill="currentColor" d="M1 4h6l2 2h10v11H1z" />{:else}<path fill="none" stroke="currentColor" stroke-width="1.5" d="M4 1.8h8l4 4v12.4H4z M12 1.8v4h4" />{/if}
                </svg>
                <a href="#{e.dir ? link(join(e.name)) : link(dir, e.name)}">{e.name}</a>
              </td>
              <td class="size num">{e.dir ? "" : bytes(e.size)}</td>
              <td class="date num">{when(e.mtime)}</td>
              <td class="more"><button class="icon" aria-label={t("files.actions", { name: e.name })} title={t("files.actions", { name: e.name })} aria-haspopup="menu" disabled={busy} onclick={(ev) => { const b = ev.currentTarget; toggleMenu(...pickFor(e), b); }}><Icon name="more" /></button></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else if !error}
      <p role="status">{t("app.loading")}</p>
    {/if}
  </div>
  {#if session.sftp}
    <details>
      <summary>{t("sftp.title")}</summary>
      <p class="soft">{t("sftp.lead")}</p>
      <dl>
        <dt>{t("sftp.host")}</dt>
        <dd class="mono">{location.hostname}</dd>
        <dt>{t("sftp.port")}</dt>
        <dd class="mono">{session.sftp}</dd>
        <dt>{t("field.username")}</dt>
        <dd class="mono">{session.user?.username}.{server.id}</dd>
      </dl>
    </details>
  {/if}
{/if}

<style>
  details {
    margin-top: 1.75rem;
  }
  summary {
    font-weight: 650;
    cursor: pointer;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.25rem 1.2rem;
    margin: 0.6rem 0 0;
  }
  dt {
    color: var(--soft);
  }
  dd {
    margin: 0;
  }
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    margin-bottom: 1rem;
    overflow-wrap: anywhere;
  }
  .drop {
    display: grid;
    gap: 1rem;
    align-content: start;
    min-height: 12rem;
  }
  .drop.over {
    outline: 3px dashed var(--ink);
    outline-offset: 10px;
  }
  .tools {
    min-height: 40px;
  }
  progress {
    width: 100%;
    accent-color: var(--busy-fill);
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th {
    text-align: left;
    font-weight: 600;
    color: var(--soft);
  }
  th,
  td {
    padding: 0.55rem 0.8rem 0.55rem 0;
    border-bottom: 1px solid var(--line);
  }
  th:first-child,
  td:first-child {
    width: 34px;
  }
  td input,
  th input {
    display: block;
    margin: 0;
  }
  tr.on {
    background: var(--raised);
  }
  .name a {
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  .name a:hover {
    text-decoration: underline;
  }
  .name svg {
    margin-right: 0.5rem;
    vertical-align: -4px;
  }
  .size,
  .date {
    text-align: right;
    white-space: nowrap;
    color: var(--soft);
  }
  .more {
    width: 40px;
    padding: 0;
  }
  @media (max-width: 640px) {
    .date {
      display: none;
    }
  }
</style>
