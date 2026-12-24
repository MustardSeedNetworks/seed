import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { ApiActionError } from '../ui/ApiActionError';
import { Info } from '../ui/Icons';

/**
 * InsecurePortScanCard — the on-demand insecure-port audit (#347).
 *
 * A technician points this at a host and gets back the legacy, cleartext and
 * remote-administration services it is exposing, each with the reason it
 * matters. Finding port 23 open is only useful if the tool also says that
 * Telnet carries credentials in the clear.
 *
 * The port list is the backend's: `profile: "insecure"` runs
 * `config.PortsInsecureTCP`, the same set the discovery preset uses, so this
 * card and a discovery sweep agree about what "insecure" means. The card owns
 * only the explanations.
 *
 * The route is `minRole: op` and rate-limited, so the control is role-gated —
 * a viewer's scan could only 403.
 */

import { Card } from '@mustardseednetworks/ui-shared/Card';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import type { JSX } from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useRole } from '../../contexts/RoleContext';
import { type CardStatus, useCardStatusLabel } from '../../hooks/useCardStatusLabel';
import { useInsecurePortScan } from '../../hooks/useInsecurePortScan';
import { cn, radius, spacing, status as statusColor } from '../../styles/theme';
import type { ServiceInfo } from '../../types/generated/port-scan-response';
import { AlertTriangle, CheckCircle, ShieldAlert } from '../ui/Icons';

/**
 * Ports that carry their own explanation. A port the scanner reports without
 * an entry here still shows, named by whatever service the banner grab
 * identified — the list is a courtesy, not a filter, and a port with no copy
 * is not evidence that it is safe.
 */
const RISK_KEYS: Record<number, string> = {
  21: 'ftp',
  23: 'telnet',
  25: 'smtp',
  69: 'tftp',
  80: 'http',
  110: 'pop3',
  111: 'rpcbind',
  135: 'msrpc',
  139: 'netbios',
  143: 'imap',
  445: 'smb',
  512: 'rexec',
  513: 'rlogin',
  514: 'rsh',
  1099: 'rmi',
  2049: 'nfs',
  3389: 'rdp',
  5800: 'vncHttp',
  5900: 'vnc',
};

/**
 * Every explanation, resolved through a literal t() call.
 *
 * A template key -- t(`insecurePorts.risks.${name}`) -- reads better and is
 * invisible to scripts/i18n/check-keys.py, which cross-references locale keys
 * against the t() calls that use them. It reported all twenty as unreferenced.
 * Spelling them out is what keeps a renamed or deleted key a build failure.
 */
function riskTexts(t: (key: string) => string): Record<string, string> {
  return {
    ftp: t('insecurePorts.risks.ftp'),
    telnet: t('insecurePorts.risks.telnet'),
    smtp: t('insecurePorts.risks.smtp'),
    tftp: t('insecurePorts.risks.tftp'),
    http: t('insecurePorts.risks.http'),
    pop3: t('insecurePorts.risks.pop3'),
    rpcbind: t('insecurePorts.risks.rpcbind'),
    msrpc: t('insecurePorts.risks.msrpc'),
    netbios: t('insecurePorts.risks.netbios'),
    imap: t('insecurePorts.risks.imap'),
    smb: t('insecurePorts.risks.smb'),
    rexec: t('insecurePorts.risks.rexec'),
    rlogin: t('insecurePorts.risks.rlogin'),
    rsh: t('insecurePorts.risks.rsh'),
    rmi: t('insecurePorts.risks.rmi'),
    nfs: t('insecurePorts.risks.nfs'),
    rdp: t('insecurePorts.risks.rdp'),
    vncHttp: t('insecurePorts.risks.vncHttp'),
    vnc: t('insecurePorts.risks.vnc'),
    x11: t('insecurePorts.risks.x11'),
  };
}

/** X11 listens across 6000-6009; one explanation covers the range. */
const X11_FIRST = 6000;
const X11_LAST = 6009;

function riskKeyFor(port: number): string | null {
  if (port >= X11_FIRST && port <= X11_LAST) {
    return 'x11';
  }

  return RISK_KEYS[port] ?? null;
}

function isOpen(service: ServiceInfo): boolean {
  return service.state === 'open';
}

export function InsecurePortScanCard(): JSX.Element {
  const { t } = useTranslation('cards');
  const { canWrite } = useRole();
  const { result, scanning, error, scan } = useInsecurePortScan();
  const [target, setTarget] = useState('');
  const statusLabel = useCardStatusLabel();

  const run = (): void => {
    const trimmed = target.trim();
    if (!trimmed) {
      return;
    }
    void scan(trimmed);
  };

  const risks = riskTexts(t as unknown as (key: string) => string);
  const openPorts = result?.services.filter(isOpen) ?? [];
  const scanned = result !== null;
  const readOnlyReason = canWrite ? undefined : t('insecurePorts.readOnly');

  let cardStatus: CardStatus = 'unknown';
  if (scanned) {
    cardStatus = openPorts.length > 0 ? 'error' : 'success';
  }

  return (
    <Card
      data-testid="card"
      title={t('insecurePorts.title')}
      icon={<ShieldAlert className="w-4 h-4" />}
      status={cardStatus}
      statusLabel={statusLabel(cardStatus)}
      aria-label={t('insecurePorts.title')}
    >
      <div className="stack-sm">
        <p className="caption text-text-muted">{t('insecurePorts.description')}</p>

        <FormField id="insecure-scan-target" label={t('insecurePorts.target')}>
          {(control) => (
            <Tooltip text={readOnlyReason}>
              {(description) => (
                <span className="flex items-center gap-2">
                  <Input
                    {...control}
                    aria-describedby={
                      [control['aria-describedby'], description['aria-describedby']]
                        .filter(Boolean)
                        .join(' ') || undefined
                    }
                    onClick={description.onClick}
                    type="text"
                    value={target}
                    disabled={!canWrite || scanning}
                    onChange={(e): void => setTarget(e.target.value)}
                    placeholder={t('insecurePorts.targetPlaceholder')}
                  />
                  {(!canWrite || scanning) && readOnlyReason ? (
                    // raw-control: shares the Tooltip's description props with the Input beside it; the text is a read-only reason, not help copy
                    <button
                      type="button"
                      {...description}
                      aria-label={readOnlyReason}
                      onClick={(event) => event.preventDefault()}
                      className="inline-flex text-text-muted rounded focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand-primary"
                    >
                      <Info className="h-4 w-4" aria-hidden="true" />
                    </button>
                  ) : null}
                </span>
              )}
            </Tooltip>
          )}
        </FormField>
        <Button
          variant="primary"
          onClick={run}
          disabled={!canWrite || target.trim() === ''}
          disabledReason={canWrite ? undefined : readOnlyReason}
          loading={scanning}
          className="w-full"
          data-testid="insecure-ports-scan"
        >
          {scanning ? t('insecurePorts.scanning') : t('insecurePorts.scan')}
        </Button>

        <ApiActionError error={error} onRetry={run} data-testid="insecure-ports-action-error" />
        {result?.error ? <p className="caption text-status-error">{result.error}</p> : null}

        {scanned && openPorts.length === 0 && !result?.error ? (
          <p className={cn('body-small', statusColor.text.success)}>
            <CheckCircle className="w-4 h-4 inline mr-1" />
            {t('insecurePorts.none', { target: result?.ip ?? target })}
          </p>
        ) : null}

        {openPorts.length > 0 ? (
          <div className="stack-sm" data-testid="insecure-port-findings">
            <p className={cn('body-small font-medium', statusColor.text.error)}>
              <AlertTriangle className="w-4 h-4 inline mr-1" />
              {t('insecurePorts.found', { count: openPorts.length })}
            </p>
            {openPorts.map((service) => {
              const key = riskKeyFor(service.port);

              return (
                <div
                  key={`${service.port}-${service.protocol ?? 'tcp'}`}
                  className={cn(
                    spacing.pad.xs,
                    'bg-surface-base',
                    radius.default,
                    'border border-status-error/30',
                  )}
                >
                  <div className="body-small font-medium text-text-primary">
                    {t('insecurePorts.portLabel', {
                      port: service.port,
                      service: service.service || t('insecurePorts.unknownService'),
                    })}
                  </div>
                  <div className="caption text-text-secondary">
                    {(key === null ? undefined : risks[key]) ?? t('insecurePorts.risks.generic')}
                  </div>
                  {service.banner ? (
                    <div className="caption text-text-muted font-mono truncate">
                      {service.banner}
                    </div>
                  ) : null}
                </div>
              );
            })}
          </div>
        ) : null}
      </div>
    </Card>
  );
}
