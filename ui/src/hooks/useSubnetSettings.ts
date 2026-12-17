/**
 * useSubnetSettings
 *
 * Manages the list of configured network-discovery subnets on the
 * /api/v1/security/devices/subnets endpoint. Owns the subnet list state,
 * the new-subnet form fields, the save-status, and the
 * fetch/add/toggle/delete callbacks. Previously inline in
 * SettingsDrawer.
 */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../api';
import { useApiActionError } from '../components/ui/ApiActionError';
import { LogComponents, logger } from '../lib/logger';
import type { SaveStatus, SubnetConfig } from '../types/settings';

const API_BASE: string = import.meta.env.VITE_API_BASE || '';

interface UseSubnetSettingsResult {
  subnets: SubnetConfig[];
  newSubnetCidr: string;
  setNewSubnetCidr: (value: string) => void;
  newSubnetName: string;
  setNewSubnetName: (value: string) => void;
  subnetError: string | null;
  setSubnetError: (value: string | null) => void;
  subnetsStatus: SaveStatus;
  /** The failed add/toggle/delete, kept until the subnet inputs or list change. */
  subnetsError: ActionErrorValue | null;
  fetchSubnets: () => Promise<void>;
  addSubnet: () => Promise<void>;
  toggleSubnet: (cidr: string, enabled: boolean) => Promise<void>;
  deleteSubnet: (cidr: string) => Promise<void>;
}

export function useSubnetSettings(): UseSubnetSettingsResult {
  const { t } = useTranslation('settings');
  const [subnets, setSubnets] = useState<SubnetConfig[]>([]);
  const [newSubnetCidr, setNewSubnetCidr] = useState('');
  const [newSubnetName, setNewSubnetName] = useState('');
  const [subnetError, setSubnetError] = useState<string | null>(null);
  const [subnetsStatus, setSubnetsStatus] = useState<SaveStatus>('idle');
  const action = useApiActionError([newSubnetCidr, newSubnetName, subnets]);

  const fetchSubnets = async (): Promise<void> => {
    await fetch(`${API_BASE}/api/v1/security/devices/subnets`, { credentials: 'include' })
      .then(async (response) => {
        if (response.ok) {
          const data = await (response.json() as Promise<Record<string, unknown>>);
          setSubnets(Array.isArray(data) ? data : []);
        }
      })
      .catch((err: unknown) => {
        logger.error(LogComponents.DISCOVERY, 'Failed to fetch subnets', err);
      });
  };

  const addSubnet = async (): Promise<void> => {
    const cidr = newSubnetCidr.trim();
    if (!cidr) {
      setSubnetError(t('network.cidrRequired'));
      return;
    }

    setSubnetError(null);
    setSubnetsStatus('saving');

    const result = await action.run(() =>
      api.post('/api/v1/security/devices/subnets', {
        cidr,
        name: newSubnetName.trim() || cidr,
        enabled: true,
      }),
    );
    if (!result.ok) {
      setSubnetsStatus('idle');
      return;
    }
    setNewSubnetCidr('');
    setNewSubnetName('');
    setSubnetsStatus('saved');
    setTimeout(() => setSubnetsStatus('idle'), 2000);
    await fetchSubnets();
  };

  const toggleSubnet = async (cidr: string, enabled: boolean): Promise<void> => {
    setSubnetsStatus('saving');
    const result = await action.run(() =>
      api.put('/api/v1/security/devices/subnets', { cidr, enabled }),
    );
    if (!result.ok) {
      setSubnetsStatus('idle');
      return;
    }
    setSubnetsStatus('saved');
    setTimeout(() => setSubnetsStatus('idle'), 2000);
    await fetchSubnets();
  };

  const deleteSubnet = async (cidr: string): Promise<void> => {
    setSubnetsStatus('saving');
    // Backend expects CIDR as query parameter, not in body
    const result = await action.run(() =>
      api.delete(`/api/v1/security/devices/subnets?cidr=${encodeURIComponent(cidr)}`),
    );
    if (!result.ok) {
      setSubnetsStatus('idle');
      return;
    }
    setSubnetsStatus('saved');
    setTimeout(() => setSubnetsStatus('idle'), 2000);
    await fetchSubnets();
  };

  return {
    subnets,
    newSubnetCidr,
    setNewSubnetCidr,
    newSubnetName,
    setNewSubnetName,
    subnetError,
    setSubnetError,
    subnetsStatus,
    subnetsError: action.error,
    fetchSubnets,
    addSubnet,
    toggleSubnet,
    deleteSubnet,
  };
}
