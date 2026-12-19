/** The catch-all route: an unknown address says so instead of landing on Link. */

import { ButtonLink } from '@mustardseednetworks/ui-shared/Button';
import { documentTitle } from '@mustardseednetworks/ui-shared/documentTitle';
import { NotFound } from '@mustardseednetworks/ui-shared/NotFound';
import { PageHeader } from '@mustardseednetworks/ui-shared/PageHeader';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'wouter';
import { renderBreadcrumbLink } from '../ui/renderBreadcrumbLink';

export function NotFoundPage() {
  const { t } = useTranslation(['pages', 'common']);

  useEffect(() => {
    document.title = documentTitle(t('pages:notFound.label'), t('common:app.title'));
  }, [t]);

  return (
    <NotFound
      title={t('pages:notFound.emptyTitle')}
      hint={t('pages:notFound.emptyHint')}
      header={
        <PageHeader
          kicker={t('pages:notFound.kicker')}
          title={t('pages:notFound.label')}
          breadcrumbs={[
            { label: t('common:accessibility.home'), href: '/' },
            { label: t('pages:notFound.label') },
          ]}
          breadcrumbsLabel={t('common:accessibility.breadcrumb')}
          renderBreadcrumbLink={renderBreadcrumbLink}
        />
      }
      action={
        <ButtonLink variant="secondary" renderLink={(props) => <Link to="/link" {...props} />}>
          {t('pages:notFound.back')}
        </ButtonLink>
      }
    />
  );
}
