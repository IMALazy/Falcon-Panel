import { has, t, type Key } from "./i18n.svelte";
import { track } from "./loading";

export type State = "installing" | "install_failed" | "offline" | "starting" | "running" | "stopping" | "crashed" | "restoring" | "asleep";

export interface Progress {
  step: "java" | "server" | "loader" | "pack" | "addons" | "save" | "backup" | "restore" | "upload" | "download" | "copy" | "move" | "unpack";
  done: number;
  total: number;
}

export interface Status {
  id: string;
  state: State;
  kind?: string;
  version?: string;
  loader?: string; // version of the mod loader
  java?: number;
  installed: boolean;
  reason?: string;
  detail?: string;
  progress?: Progress;
  backup?: Progress;
  task?: Progress;
  pack?: { provider: string; project: string; name: string; version: string };
  backup_error?: string;
  started_at?: number;
  players?: { online: number; max: number };
  cpu: number;
  mem: number;
  tick?: { tps: number; mspt?: number }; // only while somebody looks
  restart_needed: boolean;
  icon?: number; // changes with the picture
}

export interface Server {
  id: string;
  node: string;
  node_name: string;
  host: string;
  name: string;
  kind: string;
  version: string;
  memory_mb: number;
  port: number;
  auto_start: boolean;
  auto_restart: boolean;
  perms: Perm[];
  cpu_limit: number; // percent of one core; 0 for no limit
  disk_mb: number;
  mem_limit_mb: number;
  loader: string; // version of the mod loader that was asked for, or ""
  sleep_minutes: number;
  backup_skip: string[];
  move: { to: string; error?: string } | null;
  status: Status | null;
}

export const perms = ["console_view", "console_send", "power", "files_read", "files_write", "addons", "backups", "schedules", "databases", "settings"] as const;
export type Perm = (typeof perms)[number] | "admin";

export interface Version {
  id: string;
  stable: boolean;
}

export interface Loader {
  id: string;
  recommended: boolean;
}

export interface DatabaseHost {
  id: number;
  name: string;
  address?: string;
  public_address: string;
  username?: string;
}

export interface Machine {
  id: string;
  name: string;
  address: string;
  local: boolean;
  online: boolean;
  version: string;
  last_seen: number;
  servers: number;
  info: (NodeInfo & { bedrock: boolean }) | null;
}

export interface Update {
  latest: string;
  newer: boolean;
  page: string;
  command: string;
}

export interface NodeInfo {
  mem_total: number;
  mem_used: number;
  disk_total: number;
  disk_free: number;
  cpus?: number;
  cpu_limit?: boolean; // whether a limit is more than advice
  mem_limit?: boolean; // whether the system itself enforces one
}

export interface Account {
  two_step: boolean;
  recovery_left: number;
  sessions: { id: string; current: boolean; created_at: number; seen_at: number; address: string; agent: string }[];
  passkeys: { id: number; name: string; host: string; created_at: number; used_at: number }[];
  keys: { id: number; name: string; read_only: boolean; created_at: number; used_at: number; expires_at: number }[];
}

export interface User {
  username: string;
  admin: boolean;
}

export class ApiError extends Error {
  constructor(
    public code: string,
    public detail = "",
    public data: unknown = null,
  ) {
    super(code);
  }
}

let onSignedOut = () => {};
export const whenSignedOut = (f: () => void) => (onSignedOut = f);

export const api = <T = void>(method: string, path: string, body?: unknown): Promise<T> => track(call<T>(method, path, body));

async function call<T>(method: string, path: string, body: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch("/api" + path, { method, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError("network");
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    if (data?.error === "signed_out") onSignedOut();
    throw new ApiError(data?.error ?? "internal", data?.detail, data);
  }
  return data as T;
}

// why turns an error code into a sentence.
export const why = (code: string) => explain(new ApiError(code));

export function explain(e: unknown): string {
  if (!(e instanceof ApiError)) return t("err.internal");
  const key = "err." + e.code;
  const state = "state." + e.detail;
  return t(has(key) ? key : "err.internal", { detail: e.detail, state: has(state) ? t(state).toLowerCase() : e.detail });
}

// isIdle says that the server's program is not there, so its files hold still.
export const isIdle = (s?: Status | null) => !!s && ["offline", "crashed", "install_failed", "asleep"].includes(s.state);

export const kindName = (kind: string) => (has("kind." + kind) ? t(("kind." + kind) as Key) : kind);

// address is what a player types. Bedrock has separate boxes for the two parts.
export function address(s: Server): string {
  const host = s.host || location.hostname;
  if (s.kind === "bedrock") return host;
  return s.port === 25565 ? host : `${host.includes(":") ? `[${host}]` : host}:${s.port}`;
}
