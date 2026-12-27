import { t } from "./i18n.svelte";

// complain answers a field's "invalid" event with our own words, in place of
// the browser's bubble, and moves to the first field that needs attention.
export function complain(e: Event): string {
  e.preventDefault();
  const el = e.target as HTMLInputElement;
  if (el.form?.querySelector(":invalid:not(fieldset)") === el) el.focus();
  const v = el.validity;
  if (v.badInput || v.stepMismatch) return t("form.number");
  if (v.valueMissing) return t(el.type === "checkbox" ? "form.check" : "form.required");
  if (v.tooShort) return t("form.short", { n: el.minLength });
  if (v.rangeUnderflow) return t("form.low", { n: el.min });
  if (v.rangeOverflow) return t("form.high", { n: el.max });
  return t("form.wrong");
}
