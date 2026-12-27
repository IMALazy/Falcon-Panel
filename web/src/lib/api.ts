import { has, t, type Key } from "./i18n.svelte";

export type State = "installing" | "install_failed" | "offline" | "starting" | "running" | "stopping" | "crashed";

export interface Status {
  id: string;
  state: State;
  kind?: string;
  version?: string;
  java?: number;
  installed: boolean;
  reason?: string;
  detail?: string;
  progress?: { step: "java" | "server"; done: number; total: number };
  started_at?: number;
  players?: { online: number; max: number };
  cpu: number;
  mem: number;
  restart_needed: boolean;
}

export interface Server {
  id: string;
  name: string;
  kind: string;
  version: string;
  memory_mb: number;
  port: number;
  auto_start: boolean;
  auto_restart: boolean;
  status: Status | null;
}

export interface Version {
  id: string;
  stable: boolean;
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
    throw new ApiError(data?.error ?? "internal", data?.detail);
  }
  return data as T;
}

export function explain(e: unknown): string {
  if (!(e instanceof ApiError)) return t("err.internal");
  const key = "err." + e.code;
  const state = "state." + e.detail;
  return t(has(key) ? key : "err.internal", { detail: e.detail, state: has(state) ? t(state).toLowerCase() : e.detail });
}

export const kindName = (kind: string) => (has("kind." + kind) ? t(("kind." + kind) as Key) : kind);

export function address(port: number): string {
  return port === 25565 ? location.hostname : `${location.hostname}:${port}`;
}
