import i18n, { type LanguageCode, languages } from '../i18n';

/** The language in use, which a report asked for on this page is written in. */
export function reportLanguage(): LanguageCode {
  return languages.find(({ code }) => code === i18n.resolvedLanguage)?.code ?? 'en';
}
