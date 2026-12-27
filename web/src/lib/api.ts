import { has, t, type Key } from "./i18n.svelte";

export type State = "installing" | "install_failed" | "offline" | "starting" | "running" | "stopping" | "crashed" | "restoring";

export interface Progress {
  step: "java" | "server" | "loader" | "pack" | "addons" | "save" | "backup" | "restore";
  done: number;
  total: number;
}

export interface Status {
  id: string;
  state: State;
  kind?: string;
  version?: string;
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
  restart_needed: boolean;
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
  status: Status | null;
}

export const perms = ["console_view", "console_send", "power", "files_read", "files_write", "addons", "backups", "schedules", "databases", "settings"] as const;
export type Perm = (typeof perms)[number] | "admin";

export interface Version {
  id: string;
  stable: boolean;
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

export interface NodeInfo {
  mem_total: number;
  mem_used: number;
  disk_total: number;
  disk_free: number;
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

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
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

export const kindName = (kind: string) => (has("kind." + kind) ? t(("kind." + kind) as Key) : kind);

// address is what a player types. Bedrock has separate boxes for the two parts.
export function address(s: Server): string {
  const host = s.host || location.hostname;
  if (s.kind === "bedrock") return host;
  return s.port === 25565 ? host : `${host.includes(":") ? `[${host}]` : host}:${s.port}`;
}
