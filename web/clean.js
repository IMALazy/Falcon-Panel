// Clears old build output but keeps .gitkeep.
import { readdirSync, rmSync } from "node:fs";
const dist = new URL("./dist/", import.meta.url);
for (const f of readdirSync(dist)) if (f !== ".gitkeep") rmSync(new URL(f, dist), { recursive: true });
