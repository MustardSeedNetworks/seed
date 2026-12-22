/**
 * English help and glossary texts, kept out of the first page load: together
 * they are about 19 kB gzipped, and only the help drawer and the threshold
 * settings show them. Each of those imports this module for its effect, so the
 * texts arrive in the same lazy chunks and are in place before the first
 * render. Spanish needs nothing here: es.ts carries every namespace.
 */
import enGlossary from '@locales/en/glossary.json';
import enHelp from '@locales/en/help.json';
import i18n from './index';

i18n.addResourceBundle('en', 'help', enHelp);
i18n.addResourceBundle('en', 'glossary', enGlossary);
