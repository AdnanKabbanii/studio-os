import type { Locale } from "../i18n";

export function localName(d: { name: string; name_ar?: string | undefined }, locale: Locale) {
  return locale === "ar" && d.name_ar ? d.name_ar : d.name;
}

export function localDescription(
  d: { description: string; description_ar?: string | undefined },
  locale: Locale,
) {
  return locale === "ar" && d.description_ar ? d.description_ar : d.description;
}
