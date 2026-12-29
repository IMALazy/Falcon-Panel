import { api, ApiError, explain } from "./api";

// upload sends a file, and says how much of it is on its way. It needs an
// XMLHttpRequest, because fetch cannot tell.
export function upload<T = void>(x: XMLHttpRequest, method: string, path: string, file: File, sent: (bytes: number) => void): Promise<T> {
  return new Promise((resolve, reject) => {
    x.open(method, "/api" + path);
    x.responseType = "json";
    x.upload.onprogress = (e) => sent(e.loaded);
    x.onload = () => (x.status < 300 ? resolve(x.response as T) : reject(new ApiError(x.response?.error ?? "internal", x.response?.detail)));
    x.onerror = x.onabort = () => reject(new ApiError("network"));
    x.send(file);
  });
}

// One file on its way to a server. "taken" means that a file with this name is
// already there, and the person has to say whether it may be replaced.
export class Upload {
  state = $state<"waiting" | "sending" | "done" | "failed" | "taken">("waiting");
  sent = $state(0);
  error = $state("");
  replace = false;
  request?: XMLHttpRequest;

  constructor(
    readonly file: File,
    readonly folder: string,
  ) {}

  get name() {
    return this.file.name;
  }
  get path() {
    return this.folder ? `${this.folder}/${this.name}` : this.name;
  }
}

// The files going to one server, one after the other. A file that fails does
// not hold up the others, and the queue goes on while another page is open.
export class Uploads {
  items = $state.raw<Upload[]>([]);
  // Told about every file that arrived, and about the end of the queue.
  onland?: (u: Upload) => void;
  onend?: () => void;

  constructor(private base: string) {}

  // Not a derived value: that would end with the page that first asked for it.
  get active() {
    return this.items.some((u) => u.state === "waiting" || u.state === "sending");
  }

  // names are the files already in that folder: asking first saves sending a
  // big file only to have it refused.
  add(files: File[], folder: string, names: string[]) {
    const fresh = files.map((f) => new Upload(f, folder));
    for (const u of fresh) if (names.includes(u.name)) u.state = "taken";
    // Finished ones make room for the new.
    this.items = [...this.items.filter((u) => u.state !== "done"), ...fresh];
    this.run();
  }

  again(list: Upload[]) {
    for (const u of list) {
      if (u.state === "taken") u.replace = true;
      u.state = "waiting";
      u.error = "";
      u.sent = 0;
    }
    this.run();
  }

  drop(list: Upload[]) {
    this.items = this.items.filter((u) => !list.includes(u));
    for (const u of list) u.request?.abort();
  }

  private running = false;
  private async run() {
    if (this.running) return;
    this.running = true;
    for (let u; (u = this.items.find((x) => x.state === "waiting")); ) {
      u.state = "sending";
      try {
        const node = await api<{ disk_free: number }>("GET", `${this.base}/node`);
        if (!this.items.includes(u)) continue; // cancelled meanwhile
        if (u.file.size > node.disk_free) throw new ApiError("disk_full");
        await this.send(u);
        u.state = "done";
        this.onland?.(u);
      } catch (e) {
        const taken = e instanceof ApiError && e.code === "file_exists" && !u.replace;
        u.state = taken ? "taken" : "failed";
        u.error = taken ? "" : explain(e);
      }
    }
    this.running = false;
    this.onend?.();
  }

  private send(u: Upload): Promise<void> {
    u.request = new XMLHttpRequest();
    return upload(u.request, "PUT", `${this.base}/file?${new URLSearchParams({ path: u.path, ...(u.replace && { overwrite: "1" }) })}`, u.file, (n) => (u.sent = n));
  }
}

const all = new Map<string, Uploads>();

export function uploads(id: string): Uploads {
  let q = all.get(id);
  if (!q) all.set(id, (q = new Uploads(`/servers/${id}`)));
  return q;
}

addEventListener("beforeunload", (e) => {
  if ([...all.values()].some((q) => q.active)) e.preventDefault();
});
