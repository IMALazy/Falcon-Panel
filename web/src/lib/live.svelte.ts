import { api, type Server, type Status } from "./api";
import { quietly } from "./loading";

export interface Line {
  n: number;
  t: number;
  s: string;
  k?: "sys" | "cmd";
}
export interface Sample {
  t: number;
  cpu: number;
  mem: number;
}

const KEEP_LINES = 1000;
const KEEP_SAMPLES = 200;
// The machine says something every 30 seconds, even when nothing happens.
const SILENT = 75_000;

// Live follows one server's console and state, and reconnects by itself.
export class Live {
  status = $state.raw<Status | null>(null);
  lines = $state.raw<Line[]>([]);
  stats = $state.raw<Sample[]>([]);
  connected = $state(true);
  // What is out of reach: the panel itself, or only the server's machine.
  away = $state<"panel" | "node">("panel");
  // When the last message came, or 0 before the first.
  seen = $state(0);

  private ws?: WebSocket;
  private timer = 0;
  private watch = 0;
  private tries = 0;
  private closed = false;

  constructor(private id: string) {
    this.open();
    // A connection can die without either side being told.
    this.watch = window.setInterval(() => {
      if (this.connected && this.seen && this.ws?.readyState === WebSocket.OPEN && Date.now() - this.seen > SILENT) this.lost(this.ws);
    }, 10_000);
  }

  private open() {
    const ws = new WebSocket(`${location.origin.replace(/^http/, "ws")}/api/servers/${this.id}/ws`);
    this.ws = ws;
    let first = true;
    ws.onmessage = (m) => {
      const e = JSON.parse(m.data) as { status?: Status; lines?: Line[]; stats?: Sample[] };
      this.connected = true;
      this.seen = Date.now();
      this.tries = 0;
      if (e.status) this.status = e.status;
      // The first message holds the recent past, so it replaces what we had.
      if (first) {
        this.lines = e.lines ?? [];
        this.stats = e.stats ?? [];
        first = false;
        return;
      }
      if (e.lines) this.lines = [...this.lines, ...e.lines].slice(-KEEP_LINES);
      if (e.stats) this.stats = [...this.stats, ...e.stats].slice(-KEEP_SAMPLES);
    };
    ws.onclose = () => this.lost(ws);
  }

  private lost(ws: WebSocket) {
    ws.onmessage = ws.onclose = null;
    ws.close();
    if (this.closed) return;
    if (++this.tries > 1) {
      this.connected = false;
      quietly(() => this.ask());
    }
    this.timer = window.setTimeout(() => this.open(), Math.min(10000, 500 * 2 ** this.tries));
  }

  // A refused WebSocket does not say why, so ask the panel.
  private async ask() {
    const s = await api<Server>("GET", `/servers/${this.id}`).catch(() => null);
    if (!this.connected) this.away = s && !s.status ? "node" : "panel";
  }

  close() {
    this.closed = true;
    clearTimeout(this.timer);
    clearInterval(this.watch);
    this.ws?.close();
  }
}
