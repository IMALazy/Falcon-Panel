export interface Entry {
  name: string;
  dir: boolean;
  size: number;
  mtime: number;
}
export type By = "name" | "size" | "mtime";
export interface Sort {
  by: By;
  down: boolean;
}

const names = new Intl.Collator(undefined, { numeric: true });

// sorted puts folders first in every order. They have no size, so there they
// go by name.
export function sorted(list: Entry[], { by, down }: Sort): Entry[] {
  const way = down ? -1 : 1;
  return list.toSorted((a, b) => {
    if (a.dir !== b.dir) return a.dir ? -1 : 1;
    if (by === "name") return way * names.compare(a.name, b.name);
    if (by === "size" && a.dir) return names.compare(a.name, b.name);
    return way * (a[by] - b[by]) || names.compare(a.name, b.name);
  });
}

// turn is what a click on a column asks for: the other way round, or that
// column with what people look for first, the newest or the biggest.
export const turn = (s: Sort, by: By): Sort => ({ by, down: s.by === by ? !s.down : by !== "name" });

export const asText = (s: Sort) => `${s.by}${s.down ? "-down" : ""}`;
export function fromText(text: string | null): Sort {
  const m = /^(name|size|mtime)(-down)?$/.exec(text ?? "");
  return m ? { by: m[1] as By, down: !!m[2] } : { by: "name", down: false };
}
