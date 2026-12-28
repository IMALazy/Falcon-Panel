<script lang="ts">
  import { api, ApiError, explain, type Server } from "../lib/api";
  import { go, leaving, notify, route, session } from "../lib/app.svelte";
  import { ask } from "../lib/ask.svelte";
  import { bytes, t, when } from "../lib/i18n.svelte";
  import { track } from "../lib/loading";
  import { glide, pop } from "../lib/motion";
  import { asText, fromText, sorted, turn, type By, type Entry } from "../lib/sort";
  import { uploads } from "../lib/uploads.svelte";
  import { look, MOST, type Look } from "../lib/look";
  import { menu, openMenu, toggleMenu, type Item } from "../lib/menu.svelte";
  import Submit from "../ui/Submit.svelte";
  import Check from "../ui/Check.svelte";
  import Conflict from "../ui/Conflict.svelte";
  import Disclosure from "../ui/Disclosure.svelte";
  import Contents from "../ui/Contents.svelte";
  import Editor from "../ui/Editor.svelte";
  import Empty from "../ui/Empty.svelte";
  import Icon from "../ui/Icon.svelte";
  import Hits, { type Found } from "../ui/Hits.svelte";
  import Loading from "../ui/Loading.svelte";
  import Picture from "../ui/Picture.svelte";
  import Queue from "../ui/Queue.svelte";
  import Search from "../ui/Search.svelte";
  import Segments from "../ui/Segments.svelte";
  import Select from "../ui/Select.svelte";
  import DataFile from "./DataFile.svelte";

  let { server, running }: { server: Server; running: boolean } = $props();

  const MAX_EDIT = 2 * 2 ** 20;
  const MAX_READ = 8 * 2 ** 20;
  const base = $derived(`/servers/${server.id}`);
  const canWrite = $derived(server.perms.includes("files_write"));

  // The open folder and file are in the address, so Back works as expected.
  const query = $derived(new URLSearchParams(route.path.split("?")[1] ?? ""));
  const dir = $derived(query.get("path") ?? "");
  const file = $derived(query.get("file") ?? "");
  const line = $derived(Number(query.get("line")) || 0);
  const join = (name: string, folder = dir) => (folder ? `${folder}/${name}` : name);
  const link = (path: string, open = "") => `/server/${server.id}/files?${new URLSearchParams({ path, ...(open && { file: open }) })}`;
  const crumbs = $derived(dir ? dir.split("/").map((name, i, all) => ({ name, path: all.slice(0, i + 1).join("/") })) : []);

  let list = $state.raw<Entry[] | null>(null);
  let error = $state("");
  let picked = $state<string[]>([]);
  let busy = $state(false);
  let saving = $state(false);
  let unsaved = $state(false);
  let over = $state(false);
  let chooser = $state.raw<HTMLInputElement>();

  interface Text {
    text: string;
    mtime: string;
  }
  let doc = $state.raw<(Text & { path: string }) | null>(null);
  let opened = $state(0); // counts loads, as the editor only reads its text once
  // The server's version, while someone decides between it and their own.
  let conflict = $state.raw<(Text & { again: boolean }) | null>(null);
  let draft = $state("");
  // Everything that is not plain text to edit. doc also holds text that can only
  // be read, which locked explains.
  let seen = $state.raw<{ path: string; mtime: string; look: Exclude<Look, { kind: "text" }>; url: string } | null>(null);
  let locked = $state<"" | "packed" | "big">("");
  let dataDirty = $state(false);
  const dirty = $derived(dataDirty || (doc !== null && draft !== doc.text));

  // The chosen order is kept on this device, for every server.
  const ORDER = "falcon.files.order";
  let order = $state(asText(fromText(localStorage.getItem(ORDER))));
  const sort = $derived(fromText(order));
  const rows = $derived(list && sorted(list, sort));
  $effect(() => localStorage.setItem(ORDER, order));

  // A search goes through the open folder and all below it. It stays while one
  // of its files is open, so that going back finds it again.
  let sought = $state("");
  let inside = $state(false); // in the text of files, not their names
  let from = $state(""); // the folder it began in
  let hits = $state.raw<(Found & { query: string }) | null>(null);
  let searchError = $state("");
  $effect(() => {
    if (!file && dir !== from) {
      from = dir;
      sought = "";
    }
  });
  $effect(() => {
    const q = sought.trim();
    const params = new URLSearchParams({ path: from, q, in: inside ? "text" : "name" });
    searchError = "";
    if (!q) {
      hits = null;
      return;
    }
    const stop = new AbortController();
    const wait = setTimeout(async () => {
      try {
        const res = await track(fetch(`/api${base}/search?${params}`, { signal: stop.signal }));
        const got = await res.json().catch(() => null);
        if (!res.ok) throw new ApiError(got?.error ?? "internal", got?.detail);
        hits = { ...(got as Found), query: q };
      } catch (e) {
        if (stop.signal.aborted) return;
        hits = null;
        searchError = explain(e instanceof ApiError ? e : new ApiError("network"));
      }
    }, 300);
    return () => {
      clearTimeout(wait);
      stop.abort();
    };
  });
  const hitLink = (path: string, isDir: boolean, line?: number) => {
    const at = path.lastIndexOf("/");
    return "#" + (isDir ? link(path) : link(at < 0 ? "" : path.slice(0, at), path.slice(at + 1)) + (line ? `&line=${line}` : ""));
  };

  async function load(folder: string) {
    try {
      const got = await api<Entry[]>("GET", `${base}/files?${new URLSearchParams({ path: folder })}`);
      if (folder !== dir) return;
      list = got;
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
    doc = seen = null;
    conflict = null;
    dataDirty = false;
    if (path) track(openFile(path));
  });

  async function read(path: string): Promise<Text> {
    const res = await fetch(`/api${base}/file?${new URLSearchParams({ path })}`);
    if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error ?? "internal");
    if (Number(res.headers.get("Content-Length")) > MAX_EDIT) throw new Error("size");
    const raw = new Uint8Array(await res.arrayBuffer());
    if (raw.includes(0)) throw new Error("binary");
    // Refuse rather than damage a file in another encoding.
    const text = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(raw);
    return { text, mtime: res.headers.get("X-Modified") ?? "" };
  }

  function use(path: string, now: Text) {
    doc = { path, text: now.text, mtime: now.mtime };
    draft = now.text;
    opened++;
  }

  async function openFile(path: string) {
    try {
      const res = await fetch(`/api${base}/file?${new URLSearchParams({ path })}`);
      if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error ?? "internal");
      const mtime = res.headers.get("X-Modified") ?? "";
      let found: Look = { kind: "other" };
      let raw = new Uint8Array(0);
      if (Number(res.headers.get("Content-Length")) > MOST) await res.body?.cancel();
      else {
        raw = new Uint8Array(await res.arrayBuffer());
        found = await look(file, raw);
      }
      if (path !== join(file)) return;
      if (found.kind === "text" && found.text.length <= MAX_READ) {
        locked = found.packed ? "packed" : raw.length > MAX_EDIT ? "big" : "";
        use(path, { text: found.text, mtime });
        return;
      }
      if (found.kind === "text") found = { kind: "other" };
      const url = found.kind === "image" ? await address(new Blob([raw], { type: found.type })) : "";
      if (path === join(file)) seen = { path, mtime, look: found, url };
    } catch (e) {
      if (path !== join(file)) return;
      notify(e instanceof ApiError ? explain(e) : explain(new ApiError("network")), true);
      go(link(dir));
    }
  }

  const address = (b: Blob) =>
    new Promise<string>((done) => {
      const r = new FileReader();
      r.onload = () => done(String(r.result));
      r.readAsDataURL(b);
    });

  async function putData(path: string, body: Blob, mtime: string) {
    const f = await put(path, body, { mtime });
    load(dir);
    return String(f.mtime);
  }

  async function put(path: string, body: string | Blob, how: Record<string, string>) {
    const res = await fetch(`/api${base}/file?${new URLSearchParams({ path, ...how })}`, { method: "PUT", body }).catch(() => null);
    if (!res) throw new ApiError("network");
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new ApiError(data?.error ?? "internal", data?.detail);
    return data as Entry;
  }

  // save only ever replaces the version the person has seen: the one they
  // opened, or the one they compared theirs with.
  async function save(how?: Record<string, string>) {
    if (!doc || !canWrite || locked || busy) return;
    const { path } = doc;
    const text = draft;
    const again = conflict !== null;
    busy = saving = true;
    unsaved = false;
    try {
      const f = await put(path, text, how ?? { mtime: doc.mtime });
      if (doc?.path === path) doc = { path, text, mtime: String(f.mtime) };
      conflict = null;
      if (running) notify(t("files.running_hint"));
      load(dir);
    } catch (e) {
      unsaved = true;
      if (e instanceof ApiError && e.code === "file_changed") await review(path, text, again);
      else notify(explain(e), true);
    }
    busy = saving = false;
  }

  // review fetches what is on the server now and shows it beside the draft.
  async function review(path: string, text: string, again: boolean) {
    try {
      const now = await read(path);
      if (doc?.path !== path) return;
      // Someone may have made the very same change.
      if (now.text === text) {
        doc = { path, ...now };
        conflict = null;
        notify(t("files.saved"));
      } else conflict = { ...now, again };
    } catch (e) {
      if (doc?.path !== path) return;
      conflict = null;
      if (!(e instanceof ApiError)) notify(t("files.changed_unreadable"), true);
      else if (e.code !== "file_not_found") notify(explain(e), true);
      else if ((await ask({ title: t("files.gone_title"), body: t("files.gone_body"), action: t("files.gone_save") })) !== null) {
        busy = false;
        await save({}); // refused if the name is in use again
      }
    }
  }

  async function loadTheirs() {
    if (!conflict || (await ask({ title: t("files.load_title"), body: t("files.load_body"), action: t("files.load_theirs"), danger: true })) === null) return;
    if (doc && conflict) use(doc.path, conflict);
    conflict = null;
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

  // unzip asks before it replaces anything: the server lists what is in the
  // way and changes nothing until told to go on.
  async function unzip(name: string, overwrite = false) {
    const folder = dir;
    let taken: string[] | null = null;
    busy = true;
    try {
      await api("POST", `${base}/files`, { op: "unzip", path: folder, names: [name], ...(overwrite && { overwrite }) });
      notify(t("files.done"));
      picked = [];
    } catch (e) {
      if (e instanceof ApiError && e.code === "archive_overlaps") taken = e.detail.split("\n");
      else notify(explain(e), true);
    }
    busy = false;
    if (!taken) return load(dir);
    const [count, ...names] = taken;
    const rest = Number(count) - names.length;
    const links = [...names, ...(rest > 0 ? [t("files.overlaps_more", { n: rest })] : [])].map((label) => ({ label, href: "" }));
    if ((await ask({ title: t("files.overlaps_title", { n: count }), body: t("files.overlaps_body"), links, action: t("files.overlaps_yes"), danger: true })) !== null && folder === dir) await unzip(name, true);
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

  async function move(names: string[]) {
    const to = await ask({ title: t("files.move"), action: t("files.move"), input: { label: t("files.move_to"), value: dir, hint: t("files.move_hint"), optional: true } });
    if (to !== null) await change("move", { names, to });
  }

  async function zip(names: string[]) {
    const to = await ask({ title: t("files.zip"), action: t("files.zip"), input: { label: t("files.zip_name"), value: `${names.length === 1 ? names[0] : crumbs.at(-1)?.name || server.name}.zip` } });
    if (to) await change("zip", { names, to: to.trim() });
  }

  async function remove(names: string[]) {
    const title = names.length === 1 ? t("files.delete_one", { name: names[0] }) : t("files.delete_title", { n: names.length });
    if ((await ask({ title, body: t("files.delete_body"), action: t("files.delete"), danger: true })) !== null) await change("delete", { names });
  }

  // The queue outlives this page, and so does its answer to a single archive.
  const queue = $derived(uploads(server.id));
  let landed: string[] = [];
  let soon = 0;
  $effect(() => {
    const q = queue;
    q.onland = (u) => {
      landed.push(u.path);
      // Many small files arrive faster than the list needs to follow.
      if (u.folder === dir) soon ||= window.setTimeout(refresh, 700);
    };
    q.onend = async () => {
      const [only, ...rest] = landed;
      landed = [];
      const name = only?.split("/").at(-1) ?? "";
      if (!only || rest.length || only !== join(name) || !isArchive(name)) return;
      if ((await ask({ title: t("files.unzip_title", { name }), body: t("files.unzip_body"), action: t("files.unzip"), cancel: t("files.unzip_later") })) !== null && only === join(name)) await unzip(name);
    };
    return () => {
      q.onland = q.onend = undefined;
      clearTimeout(soon);
      soon = 0;
    };
  });
  function refresh() {
    soon = 0;
    load(dir);
  }

  const send = (files: File[]) => files.length && queue.add(files, dir, list?.map((e) => e.name) ?? []);

  // Only files from outside count, not a piece of text or a link of this page.
  const brings = (e: DragEvent) => !!e.dataTransfer?.types.includes("Files");

  function drop(e: DragEvent) {
    over = false;
    if (!canWrite || !e.dataTransfer || !brings(e)) return;
    e.preventDefault();
    // A folder cannot be read as a file.
    const all = [...e.dataTransfer.items].filter((i) => i.kind === "file");
    const files = all.filter((i) => !i.webkitGetAsEntry()?.isDirectory).flatMap((i) => i.getAsFile() ?? []);
    if (files.length < all.length) notify(t("upload.no_folder"), true);
    send(files);
  }

  const isArchive = (name: string) => /\.(zip|tar|tar\.gz|tgz|tar\.xz|txz)$/i.test(name);
  const href = (e: Entry) => `/api${base}/${e.dir ? "zip" : "file"}?${new URLSearchParams({ path: join(e.name) })}`;

  // What can be done with some items; the buttons and the menu share it.
  function actionsFor(names: string[]): Item[] {
    const all: Item[] = [];
    const only = names.length === 1 ? list?.find((e) => e.name === names[0]) : undefined;
    if (only) all.push({ label: t("files.download"), href: href(only), download: true });
    if (!canWrite) return all;
    if (only && !only.dir && isArchive(only.name)) all.push({ label: t("files.unzip"), run: () => unzip(only.name) });
    if (only) all.push({ label: t("files.rename"), run: () => rename(only.name) });
    all.push({ label: t("files.move"), run: () => move(names) }, { label: t("files.zip"), run: () => zip(names) }, { label: t("files.delete"), run: () => remove(names), danger: true });
    return all;
  }
  const adding = $derived<Item[]>(
    canWrite
      ? [
          { label: t("files.upload"), run: () => chooser?.click() },
          { label: t("files.new_folder"), run: newFolder },
          { label: t("files.new_file"), run: newFile },
        ]
      : [],
  );

  // The menu of a row is about that row, or about everything ticked when the
  // row is ticked too. It never ticks a row itself: a forgotten tick would make
  // the next action reach further than intended.
  function rowMenu(e: Entry): [string, Item[]] {
    const names = picked.includes(e.name) ? [...picked] : [e.name];
    if (names.length > 1) return [t("files.selected", { n: names.length }), actionsFor(names)];
    return [t("files.actions", { name: e.name }), [{ label: t("files.open"), href: `#${e.dir ? link(join(e.name)) : link(dir, e.name)}` }, ...actionsFor(names)]];
  }
  const pointed = $derived(menu.now?.from?.closest<HTMLElement>("tr[data-name]")?.dataset.name);

  // A right click, a long press or the menu key. With Shift the browser's own
  // menu still opens.
  function context(ev: MouseEvent) {
    if (ev.shiftKey || busy || !(ev.target instanceof Element)) return;
    const at = { x: ev.clientX, y: ev.clientY };
    const line = ev.target.closest<HTMLElement>("tr[data-name]");
    const e = line && list?.find((x) => x.name === line.dataset.name);
    if (e) openMenu(...rowMenu(e), line.querySelector<HTMLElement>(".more"), at);
    else if (canWrite && !ev.target.closest("a, button, thead")) openMenu(t("files.menu"), adding, null, at);
    else return;
    ev.preventDefault();
  }
</script>

<svelte:window
  onbeforeunload={(e) => {
    if (dirty) e.preventDefault();
  }}
  ondragover={(e) => {
    // Beside the list, the browser would leave the page to show the file.
    if (brings(e)) e.preventDefault();
  }}
  ondrop={(e) => {
    if (brings(e)) e.preventDefault();
  }}
/>

<nav class="crumbs" aria-label={t("tab.files")}>
  <a href="#{link('')}">{t("files.root")}</a>
  {#each crumbs as c (c.path)}<span aria-hidden="true">/</span><a href="#{link(c.path)}">{c.name}</a>{/each}
  {#if file}<span aria-hidden="true">/</span><strong>{file}</strong>{/if}
</nav>

{#if file}
  <div class="stack">
    {#snippet around()}
      <button class="button" onclick={() => go(link(sought ? from : dir))}>{t(sought ? "files.back_found" : "files.back")}</button>
      <a class="button" href="/api{base}/file?{new URLSearchParams({ path: join(file) })}" download>{t("files.download")}</a>
    {/snippet}
    {#if seen?.look.kind === "nbt"}
      {#key seen}<DataFile nbt={seen.look.nbt} packed={seen.look.packed} exact={seen.look.exact} mtime={seen.mtime} {canWrite} {running} bind:dirty={dataDirty} put={(body, mtime) => putData(join(file), body, mtime)} reload={() => ((seen = null), openFile(join(file)))}>{@render around()}</DataFile>{/key}
    {:else}
      <div class="row">
        {#if canWrite && !locked && !seen}<Submit type="button" busy={saving} failed={unsaved} told={t("files.saved")} disabled={!dirty || busy} onclick={() => save()}>{t("files.save")}</Submit>{/if}
        {@render around()}
      </div>
      {#if doc && locked && canWrite}<p class="soft">{t(locked === "packed" ? "files.read_packed" : "files.read_big")}</p>{/if}
      {#if seen?.look.kind === "image"}
        <Picture src={seen.url} name={file} />
      {:else if seen?.look.kind === "zip"}
        <Contents entries={seen.look.entries} />
      {:else if seen}
        <Empty title={t("files.no_view")} about={t("files.no_view_about")} />
      {:else if doc}
        {#key opened}<Editor name={file.replace(/\.gz$/i, "")} text={doc.text} readonly={!canWrite || !!locked} {line} onchange={(v) => (draft = v)} onsave={() => save()} />{/key}
      {:else}
        <Loading />
      {/if}
    {/if}
  </div>
  {#if conflict}
    <Conflict name={file} theirs={conflict.text} mine={draft} again={conflict.again} {busy} onsave={() => conflict && save({ mtime: conflict.mtime })} onload={loadTheirs} onclose={() => (conflict = null)} />
  {/if}
{:else}
  {#snippet column(by: By, label: string)}
    <th class={by === "mtime" ? "date" : by} aria-sort={sort.by === by ? (sort.down ? "descending" : "ascending") : undefined}>
      <button type="button" class={{ on: sort.by === by }} onclick={() => (order = asText(turn(sort, by)))}>{label}<svg class={{ down: sort.down }} viewBox="0 0 12 12" width="11" aria-hidden="true"><path fill="currentColor" d="M6 2l5 8H1z" /></svg></button>
    </th>
  {/snippet}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class={["drop", { over }]}
    ondragover={(e) => {
      if (!brings(e)) return;
      e.preventDefault();
      over = canWrite;
    }}
    ondragleave={(e) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node | null)) over = false;
    }}
    ondrop={drop}
    oncontextmenu={context}
  >
    <div class="tools row">
      {#if picked.length}
        <strong class="num">{t("files.selected", { n: picked.length })}</strong>
        {#each actionsFor(picked) as a (a.label)}
          {#if a.href}<a class="button small-button" href={a.href} download>{a.label}</a>{:else}<button class={["button small-button", { danger: a.danger }]} disabled={busy} onclick={a.run}>{a.label}</button>{/if}
        {/each}
      {:else if canWrite}
        {#each adding as a, i (a.label)}<button class={["button small-button", { main: i === 0 }]} onclick={a.run}>{a.label}</button>{/each}
      {/if}
      {#if busy}<span role="status">{t("files.working")}</span>{/if}
    </div>
    <input type="file" multiple hidden bind:this={chooser} onchange={(e) => (send([...(e.currentTarget.files ?? [])]), (e.currentTarget.value = ""))} />

    <Queue {queue} {dir} />
    {#if over}<p class="here" transition:pop><Icon name="up" />{t("files.drop")}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if list?.length || sought}
      <div class="seek">
        <div class="field"><Search label={t(dir ? "files.search_here" : "files.search")} bind:value={sought} /></div>
        {#if sought}<Segments label={t("files.search_in")} bind:value={inside} options={[{ value: false, label: t("files.in_names") }, { value: true, label: t("files.in_text") }]} />{/if}
      </div>
    {/if}

    {#if sought.trim()}
      {#if searchError}<p class="error" role="alert">{searchError}</p>{:else if hits}<Hits found={hits} query={hits.query} link={hitLink} />{:else}<Loading />{/if}
    {:else if list?.length === 0}
      <Empty title={t("files.empty")} about={canWrite ? t("files.empty_about") : ""} />
    {:else if rows && list}
      <div class="order">
        <Select
          label={t("files.order")}
          bind:value={order}
          options={(["name", "name-down", "mtime-down", "mtime", "size-down", "size"] as const).map((value) => ({ value: value as string, label: t(`files.order_${value}`) }))}
        />
      </div>
      <table class={{ dated: sort.by === "mtime" }}>
        <thead>
          <tr>
            <th><Check label={t("files.select_all")} checked={picked.length === list.length} some={picked.length > 0 && picked.length < list.length} onchange={(on) => (picked = on ? list!.map((x) => x.name) : [])} /></th>
            {@render column("name", t("files.name"))}
            {@render column("size", t("files.size"))}
            {@render column("mtime", t("files.modified"))}
            <td></td>
          </tr>
        </thead>
        <tbody>
          {#each rows as e (e.name)}
            <tr animate:glide={{ count: rows.length }} class={{ on: picked.includes(e.name) || e.name === pointed }} data-name={e.name}>
              <td><Check label={t("files.select", { name: e.name })} checked={picked.includes(e.name)} onchange={(on) => (picked = on ? [...picked, e.name] : picked.filter((x) => x !== e.name))} /></td>
              <td class="name">
                <svg viewBox="0 0 20 20" width="20" aria-hidden="true">
                  {#if e.dir}<path fill="currentColor" d="M1 4h6l2 2h10v11H1z" />{:else}<path fill="none" stroke="currentColor" stroke-width="1.5" d="M4 1.8h8l4 4v12.4H4z M12 1.8v4h4" />{/if}
                </svg>
                <a href="#{e.dir ? link(join(e.name)) : link(dir, e.name)}">{e.name}</a>
              </td>
              <td class="size num">{e.dir ? "" : bytes(e.size)}</td>
              <td class="date num">{when(e.mtime)}</td>
              <td class="act">
                <button class="icon more" type="button" aria-label={t("files.actions", { name: e.name })} aria-haspopup="menu" aria-expanded={e.name === pointed} disabled={busy} onclick={(ev) => toggleMenu(...rowMenu(e), ev.currentTarget)}><Icon name="more" /></button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else if !error}
      <Loading />
    {/if}
  </div>
  {#if session.sftp}
    <div class="sftp"><Disclosure title={t("sftp.title")}>
      <p class="soft">{t("sftp.lead")} {t("sftp.key")}</p>
      <dl>
        <dt>{t("sftp.host")}</dt>
        <dd class="mono">{location.hostname}</dd>
        <dt>{t("sftp.port")}</dt>
        <dd class="mono">{session.sftp}</dd>
        <dt>{t("field.username")}</dt>
        <dd class="mono">{session.user?.username}.{server.id}</dd>
      </dl>
    </Disclosure></div>
  {/if}
{/if}

<style>
  .sftp {
    margin-top: 1.75rem;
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
  @media (pointer: coarse), (max-width: 820px) {
    .crumbs {
      margin: -0.6rem 0 0.4rem;
    }
    .crumbs > :global(*) {
      padding: 0.6rem 0;
    }
  }
  .drop {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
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
  .seek {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem 0.8rem;
  }
  .field {
    flex: 1 1 14rem;
    max-width: 28rem;
  }
  /* Over the page, so the list under the pointer stays where it is. */
  .here {
    position: fixed;
    bottom: 1.5rem;
    left: 50%;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    max-width: calc(100% - 2rem);
    padding: 0.8rem 1.6rem 0.8rem 1.2rem;
    translate: -50%;
    background: var(--ink);
    color: var(--on-ink);
    font-weight: 650;
    clip-path: polygon(0 0, 100% 0, calc(100% - 12px) 100%, 0 100%);
    pointer-events: none;
  }
  .order {
    display: none;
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
  th button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: 32px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  th button:hover,
  th .on {
    color: var(--ink);
  }
  /* Its room is always there, so the words do not move. */
  th svg {
    opacity: 0;
    transition:
      transform var(--smooth) var(--ease),
      opacity var(--quick);
  }
  th .on svg {
    opacity: 1;
  }
  .down {
    transform: rotate(180deg);
  }
  .size button,
  .date button {
    flex-direction: row-reverse;
  }
  th:first-child,
  td:first-child {
    width: 34px;
  }
  tr {
    transition: background var(--quick);
  }
  tbody tr:hover,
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
  .act {
    width: 44px;
    padding: 0;
  }
  /* There is room for one column more: the one the list is ordered by. The
     order is chosen from a list, as a column that is not there has no head. */
  @media (max-width: 640px) {
    .date,
    .dated .size {
      display: none;
    }
    .dated .date {
      display: table-cell;
      width: 6.8rem;
      white-space: normal; /* the day above the time leaves room for names */
    }
    .order {
      display: block;
    }
    th button {
      min-height: 44px;
    }
  }
</style>
