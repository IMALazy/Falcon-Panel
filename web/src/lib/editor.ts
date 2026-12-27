import { redo, redoDepth, undo, undoDepth } from "@codemirror/commands";
import { HighlightStyle, StreamLanguage, syntaxHighlighting } from "@codemirror/language";
import { Compartment, EditorState, type Extension } from "@codemirror/state";
import { openSearchPanel } from "@codemirror/search";
import { EditorView, keymap } from "@codemirror/view";
import { tags } from "@lezer/highlight";
import { basicSetup } from "codemirror";
import { t } from "./i18n.svelte";

const look = EditorView.theme({
  "&": { height: "100%", fontSize: "14px", backgroundColor: "var(--bg)", color: "var(--ink)" },
  ".cm-scroller": { fontFamily: 'ui-monospace, "Cascadia Mono", Consolas, "DejaVu Sans Mono", monospace', lineHeight: "1.55" },
  ".cm-content": { caretColor: "var(--ink)" },
  ".cm-cursor": { borderLeftColor: "var(--ink)" },
  ".cm-gutters": { backgroundColor: "var(--raised)", color: "var(--soft)", border: "0" },
  ".cm-activeLine, .cm-activeLineGutter": { backgroundColor: "color-mix(in srgb, var(--ink) 7%, transparent)" },
  "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": { backgroundColor: "color-mix(in srgb, var(--ink) 25%, transparent) !important" },
  ".cm-panels": { backgroundColor: "var(--raised)", color: "var(--ink)", borderColor: "var(--line) !important" },
  ".cm-panel.cm-search, .cm-panel.cm-gotoLine": { display: "flex", flexWrap: "wrap", alignItems: "center", gap: "6px", padding: "8px 48px 8px 8px", font: "inherit" },
  ".cm-panel.cm-search br": { display: "none" },
  ".cm-panel label": { display: "inline-flex", alignItems: "center", gap: "6px", minHeight: "36px", margin: "0 6px 0 0", fontSize: "14px", cursor: "pointer" },
  ".cm-panel input[type=checkbox]": { appearance: "none", width: "18px", height: "18px", margin: "0", border: "2px solid var(--field)", borderRadius: "4px", background: "var(--bg)", cursor: "pointer" },
  ".cm-panel input[type=checkbox]:checked": { borderColor: "var(--ink)", background: "var(--ink)", boxShadow: "inset 0 0 0 3px var(--bg)" },
  ".cm-textfield": { width: "14rem", minHeight: "36px", margin: "0", padding: "0 10px", border: "1px solid var(--field)", borderRadius: "6px", background: "var(--bg)", fontSize: "14px" },
  ".cm-button": { minHeight: "36px", margin: "0", padding: "0 12px", border: "1px solid var(--ink)", borderRadius: "6px", background: "none", color: "var(--ink)", font: "inherit", fontSize: "14px", fontWeight: "650", cursor: "pointer" },
  ".cm-button:hover": { background: "var(--bg)" },
  ".cm-button:active": { background: "var(--ink)", color: "var(--on-ink)" },
  ".cm-panel button[name=close], .cm-dialog-close": { top: "4px", right: "4px", width: "44px", height: "44px", color: "var(--ink)", fontSize: "22px", cursor: "pointer" },
  // As tall as every other control where fingers are used.
  "@media (pointer: coarse), (max-width: 820px)": {
    ".cm-textfield, .cm-button, .cm-panel label": { minHeight: "44px" },
  },
  ".cm-searchMatch": { backgroundColor: "color-mix(in srgb, var(--ink) 18%, transparent)" },
  ".cm-searchMatch-selected": { backgroundColor: "var(--ink)", color: "var(--on-ink)" },
  ".cm-tooltip": { border: "2px solid var(--ink)", borderRadius: "6px", background: "var(--bg)", color: "var(--ink)", overflow: "hidden" },
  ".cm-tooltip-autocomplete ul li[aria-selected]": { background: "var(--ink) !important", color: "var(--on-ink) !important" },
  ".cm-foldPlaceholder": { border: "0", background: "var(--raised)", color: "var(--ink)" },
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

// The editor's own words, in the language of the panel.
const words = () => ({
  Find: t("editor.find"),
  Replace: t("editor.replace"),
  next: t("editor.next"),
  previous: t("editor.previous"),
  all: t("editor.all"),
  "match case": t("editor.case"),
  regexp: t("editor.regexp"),
  "by word": t("editor.word"),
  replace: t("editor.replace_one"),
  "replace all": t("editor.replace_all"),
  close: t("app.close"),
  "Go to line": t("editor.go_to"),
  go: t("editor.go"),
});

export interface Place {
  line: number;
  column: number;
  lines: number;
  picked: number;
  undo: boolean;
  redo: boolean;
}

// What the buttons above the text can do.
export interface Handle {
  undo: () => void;
  redo: () => void;
  find: () => void;
  wrap: (on: boolean) => void;
  go: (line: number) => void;
  close: () => void;
}

function place(s: EditorState): Place {
  const { head } = s.selection.main;
  const line = s.doc.lineAt(head);
  return { line: line.number, column: head - line.from + 1, lines: s.doc.lines, picked: s.selection.ranges.reduce((n, r) => n + r.to - r.from, 0), undo: undoDepth(s) > 0, redo: redoDepth(s) > 0 };
}

export async function open(parent: HTMLElement, o: { name: string; text: string; readonly: boolean; wrap: boolean; onchange: (text: string) => void; onsave: () => void; onmove: (now: Place) => void }): Promise<Handle> {
  const wrapping = new Compartment();
  const wrap = (on: boolean) => (on ? EditorView.lineWrapping : []);
  const view = new EditorView({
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
        EditorState.phrases.of(words()),
        EditorView.contentAttributes.of({ "aria-label": o.name }),
        wrapping.of(wrap(o.wrap)),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) o.onchange(u.state.doc.toString());
          if (u.docChanged || u.selectionSet) o.onmove(place(u.state));
        }),
      ],
    }),
  });
  o.onmove(place(view.state));
  const then = (run: (v: EditorView) => unknown) => () => {
    run(view);
    view.focus();
  };
  return {
    undo: then(undo),
    redo: then(redo),
    find: () => void openSearchPanel(view),
    wrap: (on) => view.dispatch({ effects: wrapping.reconfigure(wrap(on)) }),
    go: (n) => {
      const line = view.state.doc.line(Math.max(1, Math.min(view.state.doc.lines, n)));
      view.dispatch({ selection: { anchor: line.from }, effects: EditorView.scrollIntoView(line.from, { y: "center" }) });
      view.focus();
    },
    close: () => view.destroy(),
  };
}
