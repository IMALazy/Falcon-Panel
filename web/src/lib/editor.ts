import { HighlightStyle, StreamLanguage, syntaxHighlighting } from "@codemirror/language";
import { EditorState, type Extension } from "@codemirror/state";
import { EditorView, keymap } from "@codemirror/view";
import { tags } from "@lezer/highlight";
import { basicSetup } from "codemirror";

const look = EditorView.theme({
  "&": { height: "100%", fontSize: "14px", backgroundColor: "var(--bg)", color: "var(--ink)" },
  ".cm-scroller": { fontFamily: 'ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace', lineHeight: "1.55" },
  ".cm-content": { caretColor: "var(--ink)" },
  ".cm-cursor": { borderLeftColor: "var(--ink)" },
  ".cm-gutters": { backgroundColor: "var(--raised)", color: "var(--soft)", border: "0" },
  ".cm-activeLine, .cm-activeLineGutter": { backgroundColor: "color-mix(in srgb, var(--ink) 7%, transparent)" },
  "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": { backgroundColor: "color-mix(in srgb, var(--ink) 25%, transparent) !important" },
  ".cm-panels": { backgroundColor: "var(--raised)", color: "var(--ink)" },
  "&.cm-focused": { outline: "3px solid var(--ink)", outlineOffset: "-3px" },
});

const colours = HighlightStyle.define([
  { tag: tags.comment, color: "var(--soft)", fontStyle: "italic" },
  { tag: [tags.propertyName, tags.definition(tags.propertyName), tags.heading, tags.keyword], fontWeight: "700" },
  { tag: [tags.string, tags.special(tags.string)], color: "var(--run)" },
  { tag: [tags.number, tags.bool, tags.null, tags.atom], color: "var(--busy)" },
  { tag: tags.invalid, color: "var(--bad)" },
]);

async function language(name: string): Promise<Extension> {
  switch (name.toLowerCase().split(".").pop()) {
    case "yml":
    case "yaml":
      return (await import("@codemirror/lang-yaml")).yaml();
    case "json":
    case "json5":
    case "mcmeta":
      return (await import("@codemirror/lang-json")).json();
    case "properties":
    case "conf":
    case "cfg":
    case "ini":
      return StreamLanguage.define((await import("@codemirror/legacy-modes/mode/properties")).properties);
    case "toml":
      return StreamLanguage.define((await import("@codemirror/legacy-modes/mode/toml")).toml);
  }
  return [];
}

export async function open(parent: HTMLElement, o: { name: string; text: string; readonly: boolean; onchange: (text: string) => void; onsave: () => void }): Promise<EditorView> {
  return new EditorView({
    parent,
    state: EditorState.create({
      doc: o.text,
      extensions: [
        keymap.of([{ key: "Mod-s", preventDefault: true, run: () => (o.onsave(), true) }]),
        basicSetup,
        await language(o.name),
        look,
        syntaxHighlighting(colours),
        EditorState.readOnly.of(o.readonly),
        EditorView.contentAttributes.of({ "aria-label": o.name }),
        EditorView.updateListener.of((u) => u.docChanged && o.onchange(u.state.doc.toString())),
      ],
    }),
  });
}
