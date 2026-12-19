/**
 * AppFooter — the quiet line under every page: copyright and how to reach us.
 *
 * It used to be a four-column panel 192px tall, carrying the product name,
 * the company and the version — all three of which the rail already shows a
 * few hundred pixels to the left — and it rendered on all twelve routes, not
 * only the dashboard its docstring claimed. On /wifi that made a contact
 * block taller than the page's own content (UI-SEED-20, seed#2709). What is
 * left is what only the footer can say.
 *
 * The contact links keep a group label rather than a visual heading: one line
 * reads as one line, and a screen reader still hears what the links are for.
 *
 * Terms of Service, Privacy and License links lived here and pointed at routes
 * that never existed, so each reloaded the app onto Not Found (#4144). They
 * come back when there are documents to link to.
 */

import { accessibleNameIncluding } from '@mustardseednetworks/ui-shared/accessibleName';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { cn, spacing } from '../../styles/theme';

const LINK = 'caption text-text-muted hover:text-text-primary link-target';

export function AppFooter(): JSX.Element {
  const { t } = useTranslation('common');
  const company = t('footer.company');

  return (
    <footer
      data-testid="app-footer"
      className={cn(
        spacing.margin.top.content,
        spacing.padding.top.section,
        'border-t border-surface-border',
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <p className="caption text-text-muted">
          {t('footer.copyright', { company, year: String(new Date().getFullYear()) })}
        </p>

        <nav
          aria-label={t('footer.contact')}
          className="flex flex-wrap items-center gap-x-4 gap-y-1"
        >
          <a
            href="mailto:support@mustardseednetworks.com"
            className={cn(LINK, 'text-brand-primary hover:underline break-words')}
          >
            support@mustardseednetworks.com
          </a>
          <a href="tel:+17194403079" className={LINK}>
            719.440.3079
          </a>
          <a
            href="https://www.mustardseednetworks.com"
            target="_blank"
            rel="noopener noreferrer"
            aria-label={accessibleNameIncluding(t('footer.website'), 'www.mustardseednetworks.com')}
            className={LINK}
          >
            www.mustardseednetworks.com
          </a>
        </nav>
      </div>
    </footer>
  );
}
