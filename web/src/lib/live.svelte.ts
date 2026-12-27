import type { Status } from "./api";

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

// Live follows one server's console and state, and reconnects by itself.
export class Live {
  status = $state.raw<Status | null>(null);
  lines = $state.raw<Line[]>([]);
  stats = $state.raw<Sample[]>([]);
  connected = $state(true);

  private ws?: WebSocket;
  private timer = 0;
  private tries = 0;
  private closed = false;

  constructor(private id: string) {
    this.open();
  }

  private open() {
    const ws = new WebSocket(`${location.origin.replace(/^http/, "ws")}/api/servers/${this.id}/ws`);
    this.ws = ws;
    let first = true;
    ws.onmessage = (m) => {
      const e = JSON.parse(m.data) as { status?: Status; lines?: Line[]; stats?: Sample[] };
      this.connected = true;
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
    ws.onclose = () => {
      if (this.closed) return;
      if (++this.tries > 1) this.connected = false;
      this.timer = window.setTimeout(() => this.open(), Math.min(10000, 500 * 2 ** this.tries));
    };
  }

  close() {
    this.closed = true;
    clearTimeout(this.timer);
    this.ws?.close();
  }
}
