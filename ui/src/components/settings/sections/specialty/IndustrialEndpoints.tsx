import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';

/**
 * OPC-UA / Modbus TCP industrial endpoint editors.
 *
 * Split out of HealthChecksSettingsSpecialty, which composes it with the
 * other specialty-protocol editors. Owns its own useArrayItem CRUD helpers
 * so the parent only forwards testsSettings + setter.
 */

import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import type React from 'react';
import type { JSX } from 'react';
import { useTranslation } from 'react-i18next';
import { useArrayItem } from '../../../../hooks/useArrayItem';
import { cn, layout, spacing } from '../../../../styles/theme';
import type { TestsSettings } from '../../../../types/settings';

interface IndustrialEndpointsProps {
  testsSettings: TestsSettings;
  setTestsSettings: React.Dispatch<React.SetStateAction<TestsSettings>>;
}

export function IndustrialEndpoints({
  testsSettings,
  setTestsSettings,
}: IndustrialEndpointsProps): JSX.Element {
  const { t } = useTranslation('settings');

  const {
    add: addOpcuaEndpoint,
    remove: removeOpcuaEndpoint,
    update: updateOpcuaEndpoint,
  } = useArrayItem(setTestsSettings, 'opcuaEndpoints', () => ({
    name: '',
    endpointUrl: 'opc.tcp://',
    securityMode: 'None' as const,
    enabled: true,
  }));

  const {
    add: addModbusEndpoint,
    remove: removeModbusEndpoint,
    update: updateModbusEndpoint,
  } = useArrayItem(setTestsSettings, 'modbusEndpoints', () => ({
    name: '',
    host: '',
    port: 502,
    unitId: 1,
    testRegister: 0,
    enabled: true,
  }));

  return (
    <>
      {/* OPC-UA Industrial Endpoints */}
      <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
        <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
          <span className="caption text-text-muted font-medium">{t('health.opcuaEndpoints')}</span>
          <button
            type="button"
            onClick={addOpcuaEndpoint}
            className="caption text-brand-primary hover:text-brand-accent"
          >
            {t('common.add')}
          </button>
        </div>
        <p className={cn('caption text-text-muted', spacing.margin.bottom.inline)}>
          {t('health.opcuaDescription')}
        </p>
        {(testsSettings.opcuaEndpoints ?? []).map((endpoint) => (
          <div
            key={endpoint.id}
            className={cn('flex', spacing.gap.compact, spacing.margin.bottom.inline)}
          >
            <div className="w-24 shrink-0">
              <Input
                type="text"
                aria-label={t('common.name')}
                value={endpoint.name}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateOpcuaEndpoint(endpoint.id ?? '', 'name', e.target.value)
                }
                placeholder={t('common.name')}
              />
            </div>
            <div className="min-w-0 flex-1">
              <Input
                type="text"
                aria-label={t('health.opcuaEndpointUrl')}
                value={endpoint.endpointUrl}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateOpcuaEndpoint(endpoint.id ?? '', 'endpointUrl', e.target.value)
                }
                placeholder="opc.tcp://host:4840"
              />
            </div>
            <div className="w-36 shrink-0">
              <Select
                aria-label={t('health.opcuaSecurityMode')}
                value={endpoint.securityMode}
                onValueChange={(value): void =>
                  updateOpcuaEndpoint(
                    endpoint.id ?? '',
                    'securityMode',
                    value as 'None' | 'Sign' | 'SignAndEncrypt',
                  )
                }
                options={[
                  { value: 'None', label: t('health.opcuaSecurityNone') },
                  { value: 'Sign', label: t('health.opcuaSecuritySign') },
                  { value: 'SignAndEncrypt', label: t('health.opcuaSecuritySignAndEncrypt') },
                ]}
              />
            </div>
            <button
              type="button"
              onClick={(): void => removeOpcuaEndpoint(endpoint.id ?? '')}
              className={cn('text-status-error hover:text-status-error/80', spacing.actionBtn)}
            >
              {t('common.remove')}
            </button>
          </div>
        ))}
      </div>
      {/* Modbus TCP Industrial Endpoints */}
      <div className={cn('border-t border-surface-border', spacing.padding.top.heading)}>
        <div className={cn(layout.flex.between, spacing.margin.bottom.inline)}>
          <span className="caption text-text-muted font-medium">{t('health.modbusEndpoints')}</span>
          <button
            type="button"
            onClick={addModbusEndpoint}
            className="caption text-brand-primary hover:text-brand-accent"
          >
            {t('common.add')}
          </button>
        </div>
        <p className={cn('caption text-text-muted', spacing.margin.bottom.inline)}>
          {t('health.modbusDescription')}
        </p>
        {(testsSettings.modbusEndpoints ?? []).map((endpoint) => (
          <div
            key={endpoint.id}
            className={cn('flex', spacing.gap.compact, spacing.margin.bottom.inline)}
          >
            <div className="w-24 shrink-0">
              <Input
                type="text"
                aria-label={t('common.name')}
                value={endpoint.name}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateModbusEndpoint(endpoint.id ?? '', 'name', e.target.value)
                }
                placeholder={t('common.name')}
              />
            </div>
            <div className="min-w-0 flex-1">
              <Input
                type="text"
                aria-label={t('common.host')}
                value={endpoint.host}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateModbusEndpoint(endpoint.id ?? '', 'host', e.target.value)
                }
                placeholder={t('common.host')}
              />
            </div>
            <div className="w-20 shrink-0">
              <Input
                type="number"
                aria-label={t('common.port')}
                value={endpoint.port}
                onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                  updateModbusEndpoint(
                    endpoint.id ?? '',
                    'port',
                    Number.parseInt(e.target.value, 10),
                  )
                }
                placeholder="502"
              />
            </div>
            <Tooltip text={t('health.unitId')}>
              {(description) => (
                <div className="w-16 shrink-0">
                  <Input
                    {...description}
                    type="number"
                    aria-label={t('health.unitId')}
                    value={endpoint.unitId}
                    onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                      updateModbusEndpoint(
                        endpoint.id ?? '',
                        'unitId',
                        Number.parseInt(e.target.value, 10),
                      )
                    }
                    placeholder="Unit"
                  />
                </div>
              )}
            </Tooltip>
            <Tooltip text={t('health.testRegister')}>
              {(description) => (
                <div className="w-16 shrink-0">
                  <Input
                    {...description}
                    type="number"
                    aria-label={t('health.testRegister')}
                    value={endpoint.testRegister}
                    onChange={(e: React.ChangeEvent<HTMLInputElement>): void =>
                      updateModbusEndpoint(
                        endpoint.id ?? '',
                        'testRegister',
                        Number.parseInt(e.target.value, 10),
                      )
                    }
                    placeholder="Reg"
                  />
                </div>
              )}
            </Tooltip>
            <button
              type="button"
              onClick={(): void => removeModbusEndpoint(endpoint.id ?? '')}
              className={cn('text-status-error hover:text-status-error/80', spacing.actionBtn)}
            >
              {t('common.remove')}
            </button>
          </div>
        ))}
      </div>
    </>
  );
}
