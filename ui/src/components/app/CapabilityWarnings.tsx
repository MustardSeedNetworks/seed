/**
 * CapabilityWarnings Component
 *
 * Displays a warning banner when network capabilities are missing.
 * Shows when running without elevated privileges (no ICMP, no packet capture, etc.)
 *
 * Issue #803: UI detect/warn missing network capabilities
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { AlertTriangle, ChevronDown, ChevronUp, X } from 'lucide-react';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type Capabilities, getMissingCapabilities } from '../../hooks/useCapabilities';
import { usePlatformCapabilities } from '../../hooks/usePlatformCapabilities';
import { cn, radius, spacing } from '../../styles/theme';

interface CapabilityWarningsProps {
  /** Current capability status from useCapabilities hook */
  capabilities: Capabilities | null;
  /** Optional callback when user dismisses the warning */
  onDismiss?: () => void;
}

/**
 * The banner covers both axes now (#750): what this process lacks the privilege
 * to do, and what this operating system cannot do at all. It was privileges
 * only — one capability, `icmpAvailable` — which is why a platform gap
 * previously surfaced as a silent failure or a cryptic error.
 *
 * Licence tier stays out. It has its own components and its own copy, and an
 * operator who cannot tell "buy something" from "run it elsewhere" is worse off
 * than one who was told nothing.
 */

/**
 * Displays a collapsible warning banner for missing network capabilities.
 * Only shows when there are actual missing capabilities.
 */
export function CapabilityWarnings({
  capabilities,
  onDismiss,
}: CapabilityWarningsProps): JSX.Element | null {
  const { t } = useTranslation('common');
  const { degraded } = usePlatformCapabilities();
  const [expanded, setExpanded] = useState(false);
  const [dismissed, setDismissed] = useState(false);

  const missingCapabilities = getMissingCapabilities(capabilities, degraded);

  const handleDismiss = () => {
    setDismissed(true);
    onDismiss?.();
  };

  // Don't render if no missing capabilities or dismissed
  if (missingCapabilities.length === 0 || dismissed) {
    return null;
  }

  return (
    <div
      role="alert"
      aria-live="polite"
      className={cn(
        'bg-status-warning/10 border border-status-warning/30',
        radius.lg,
        spacing.pad.default,
        spacing.margin.bottom.section,
      )}
    >
      <div className="flex items-start gap-default">
        {/* Warning icon */}
        <AlertTriangle
          className="h-5 w-5 text-status-warning flex-shrink-0 mt-0.5"
          aria-hidden="true"
        />

        {/* Content */}
        <div className="flex-1 min-w-0">
          {/* Header with expand/collapse toggle */}
          <h3 className="body font-medium">
            {/* raw-control: the notice's whole heading row toggles its details */}
            <button
              type="button"
              className="flex w-full items-center gap-compact text-left group"
              onClick={(): void => setExpanded(!expanded)}
              aria-expanded={expanded}
              aria-controls="capability-details"
              data-control-scale-exempt=""
            >
              <span>
                {t('capabilities.warning.title')}{' '}
                <span className="caption whitespace-nowrap">
                  ({missingCapabilities.length}{' '}
                  {missingCapabilities.length === 1
                    ? t('capabilities.warning.issue')
                    : t('capabilities.warning.issues')}
                  )
                </span>
              </span>
              {expanded ? (
                <ChevronUp className="h-4 w-4 text-text-muted group-hover:text-text-primary" />
              ) : (
                <ChevronDown className="h-4 w-4 text-text-muted group-hover:text-text-primary" />
              )}
            </button>
          </h3>

          {/* Summary when collapsed */}
          {!expanded && (
            <p className="body-small text-text-muted mt-tight">
              {t('capabilities.warning.summary')}
            </p>
          )}

          {/* Expanded details */}
          {expanded ? (
            <div id="capability-details" className="mt-heading stack-lg">
              {missingCapabilities.map((cap) => (
                <div key={cap.id} className="border-l-2 border-status-warning/50 pl-3">
                  <h4 className="body-small font-medium text-text-primary">{cap.title}</h4>
                  <p className="caption text-text-muted mt-tight">{cap.description}</p>
                  <div className="mt-inline bg-surface-base rounded pad-xs">
                    <p className="caption font-medium text-text-secondary">
                      {t('capabilities.warning.howToFix')}
                    </p>
                    <code className="caption text-brand-primary break-all">{cap.remediation}</code>
                  </div>
                </div>
              ))}
            </div>
          ) : null}
        </div>

        {/* Dismiss button */}
        <Button
          variant="ghost"
          size="sm"
          iconOnly
          icon={<X className="h-4 w-4" aria-hidden="true" />}
          onClick={handleDismiss}
          aria-label={t('capabilities.warning.dismiss')}
          className="-my-1"
        />
      </div>
    </div>
  );
}
