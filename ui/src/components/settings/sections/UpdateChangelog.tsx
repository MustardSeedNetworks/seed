/**
 * The notes of every release between the running Seed and the newer one the
 * last check found, newest first. A body is the release source's unsigned
 * text, so it renders as preformatted text and never as markup.
 */

import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useUpdateChangelog } from '../../../hooks/useUpdate';
import { cn, radius, spacing } from '../../../styles/theme';

interface UpdateChangelogProps {
  /** The newer release the last check found. */
  target: string;
  /** The release page, linked when the source publishes no notes. */
  notesUrl: string | undefined;
}

export function UpdateChangelog({ target, notesUrl }: UpdateChangelogProps): JSX.Element {
  const { t } = useTranslation('settings');
  const locale = useLocale();
  const query = useUpdateChangelog(target, true);

  const notesLink = (url: string | undefined): JSX.Element | null =>
    url ? (
      <a
        data-testid="update-changelog-link"
        href={url}
        target="_blank"
        rel="noopener noreferrer"
        className="caption underline"
      >
        {t('update.changelog.readOnline')}
      </a>
    ) : null;

  let body: JSX.Element;
  if (query.isPending) {
    body = (
      <p role="status" className="caption text-text-muted">
        {t('update.changelog.loading')}
      </p>
    );
  } else if (query.isError) {
    body = (
      <>
        <p role="alert" data-testid="update-changelog-error" className="caption text-status-error">
          {t('update.changelog.loadFailed', { reason: query.error.message })}
        </p>
        {notesLink(notesUrl)}
      </>
    );
  } else if (query.data.releases.length === 0) {
    body = (
      <>
        <p data-testid="update-changelog-empty" className="caption text-text-muted">
          {t('update.changelog.none')}
        </p>
        {notesLink(query.data.notesUrl ?? notesUrl)}
      </>
    );
  } else {
    body = (
      <ol className="stack-sm">
        {query.data.releases.map((release) => (
          <li key={release.tag} data-testid="update-changelog-release" className="stack-xs">
            <p className="body-small font-medium text-text-primary">
              {release.publishedAt
                ? t('update.changelog.releaseOn', {
                    tag: release.tag,
                    date: new Date(release.publishedAt).toLocaleDateString(locale),
                  })
                : release.tag}
            </p>
            <pre
              data-testid="update-changelog-body"
              className={cn(
                spacing.pad.sm,
                radius.md,
                'caption whitespace-pre-wrap break-words bg-surface-sunken font-mono text-text-secondary',
              )}
            >
              {release.body}
            </pre>
            {release.truncated ? (
              <p className="caption text-text-muted">{t('update.changelog.truncated')}</p>
            ) : null}
          </li>
        ))}
      </ol>
    );
  }

  return (
    <section data-testid="update-changelog" className="stack-sm">
      <h3 className="body-small font-medium">{t('update.changelog.title', { target })}</h3>
      {body}
    </section>
  );
}
