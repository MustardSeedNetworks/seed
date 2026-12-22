import { Button } from '@mustardseednetworks/ui-shared/Button';
import type React from 'react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

interface CopyButtonProps {
  text: string;
  variant?: 'secondary' | 'ghost';
  testId: string;
}

/** How long the outcome stands in for the label. */
const OUTCOME_MS = 2000;

/**
 * Copies text and says in its label whether it worked. The clipboard is missing
 * on a page the browser does not trust, and can refuse on any.
 */
export function CopyButton({
  text,
  variant = 'secondary',
  testId,
}: CopyButtonProps): React.ReactElement {
  const { t } = useTranslation('common');
  const [outcome, setOutcome] = useState<'copied' | 'failed' | null>(null);

  useEffect(() => {
    if (outcome === null) {
      return;
    }
    const timer = setTimeout(() => setOutcome(null), OUTCOME_MS);
    return () => clearTimeout(timer);
  }, [outcome]);

  const copy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(text);
      setOutcome('copied');
    } catch {
      setOutcome('failed');
    }
  };

  return (
    <Button size="sm" variant={variant} data-testid={testId} onClick={() => void copy()}>
      <span aria-live="polite">{t(`copyButton.${outcome ?? 'copy'}`)}</span>
    </Button>
  );
}
