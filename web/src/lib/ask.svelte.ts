export interface Question {
  title: string;
  body?: string;
  links?: { label: string; href: string }[];
  // Facts to check before deciding.
  facts?: { label: string; value: string }[];
  action: string;
  // A second way to say yes, which resolves to "other".
  other?: { action: string; danger?: boolean };
  danger?: boolean;
  // Says no, where "Cancel" would be the wrong word.
  cancel?: string;
  // Asks for a line of text and returns it. known is for a password they have.
  input?: { label: string; value?: string; hint?: string; type?: "text" | "password"; optional?: boolean; minlength?: number; known?: boolean };
  // The button unlocks once this text has been typed.
  mustType?: string;
}

export const dialog = $state<{ q: Question | null; done: (v: string | null) => void }>({ q: null, done: () => {} });

// ask resolves to null when the person cancels, and otherwise to what they
// typed ("" for a plain yes).
export function ask(q: Question): Promise<string | null> {
  dialog.done(null);
  return new Promise((resolve) => {
    dialog.done = (v) => {
      dialog.done = () => {};
      dialog.q = null;
      resolve(v);
    };
    dialog.q = q;
  });
}
