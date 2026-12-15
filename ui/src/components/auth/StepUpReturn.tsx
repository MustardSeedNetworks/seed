import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * The sign-in window's last page after the identity provider re-confirmed the
 * user for a host action (stepup_sso.go). The window that opened it learns
 * the outcome from the server, so this page only says so and closes itself.
 */
export function StepUpReturn({ confirmed }: { confirmed: boolean }) {
  const { t } = useTranslation('common');
  useEffect(() => {
    window.close();
  }, []);
  return (
    <main className="flex min-h-screen items-center justify-center p-6">
      <p role="status" className="text-sm text-text-secondary" data-testid="step-up-return">
        {confirmed ? t('stepUp.ssoDone') : t('stepUp.ssoDoneFailed')}
      </p>
    </main>
  );
}
