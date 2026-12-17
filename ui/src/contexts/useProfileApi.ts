/**
 * useProfileApi — backwards-compatible wrappers around the profile-related
 * React Query mutations / queries. Extracted from ProfileContext so the
 * provider stays focused on assembling its context value.
 */

import { toApiError } from '@mustardseednetworks/auth-ui/errors';
import type { ActionResult } from '@mustardseednetworks/ui-shared/useActionError';
import { api } from '../api';
import { LogComponents, logger } from '../lib/logger';
import { getQueryClient } from '../lib/queryClient';
import {
  profileKeys,
  useActiveProfileQuery,
  useCreateProfileMutation,
  useDeleteProfileMutation,
  useDuplicateProfileMutation,
  useImportProfilesMutation,
  useProfilesQuery,
  useSwitchProfileMutation,
  useUpdateProfileMutation,
} from '../stores/profileQueries';
import type { ProfileImportResponse } from '../types/generated/profile-import-response';
import type {
  Profile,
  ProfileExportResponse,
  ProfileImportRequest,
  ProfileRequest,
} from '../types/profile';

/**
 * Every operation settles to an ActionResult, never a bare null/false, so a
 * caller can show the server's message, next step and request id inline.
 */
export interface ProfileApi {
  refreshProfiles: () => Promise<void>;
  refreshActiveProfile: () => Promise<void>;
  createProfile: (profile: ProfileRequest) => Promise<ActionResult<Profile>>;
  updateProfile: (id: string, profile: ProfileRequest) => Promise<ActionResult<Profile>>;
  deleteProfile: (id: string) => Promise<ActionResult<void>>;
  switchProfile: (profileId: string) => Promise<ActionResult<void>>;
  duplicateProfile: (id: string, newName?: string) => Promise<ActionResult<Profile>>;
  importProfiles: (request: ProfileImportRequest) => Promise<ActionResult<ProfileImportResponse>>;
  exportProfiles: () => Promise<ActionResult<ProfileExportResponse>>;
  downloadProfiles: () => Promise<ActionResult<void>>;
}

/** Runs one profile operation, logging a failure and returning it as a value. */
async function settle<T>(what: string, operation: () => Promise<T>): Promise<ActionResult<T>> {
  try {
    return { ok: true, value: await operation() };
  } catch (err) {
    logger.error(LogComponents.PROFILES, `Failed to ${what}`, err);
    return { ok: false, error: toApiError(err) };
  }
}

/**
 * Returns wrappers around the profile-related queries / mutations. Each
 * takes only the stable `refetch` / `mutateAsync`, never the whole result
 * object, which is new on every render and would change every wrapper.
 */
export function useProfileApi(): ProfileApi {
  const { refetch: refetchProfiles } = useProfilesQuery();
  const { refetch: refetchActiveProfile } = useActiveProfileQuery();
  const { mutateAsync: createProfileAsync } = useCreateProfileMutation();
  const { mutateAsync: updateProfileAsync } = useUpdateProfileMutation();
  const { mutateAsync: deleteProfileAsync } = useDeleteProfileMutation();
  const { mutateAsync: switchProfileAsync } = useSwitchProfileMutation();
  const { mutateAsync: duplicateProfileAsync } = useDuplicateProfileMutation();
  const { mutateAsync: importProfilesAsync } = useImportProfilesMutation();

  const refreshProfiles = async () => {
    await Promise.resolve(refetchProfiles());
  };

  const refreshActiveProfile = async () => {
    await Promise.resolve(refetchActiveProfile());
  };

  const createProfile = (profile: ProfileRequest): Promise<ActionResult<Profile>> =>
    settle('create profile', () => Promise.resolve(createProfileAsync(profile)));

  const updateProfile = (id: string, profile: ProfileRequest): Promise<ActionResult<Profile>> =>
    settle('update profile', () => Promise.resolve(updateProfileAsync({ id, profile })));

  const deleteProfile = (id: string): Promise<ActionResult<void>> =>
    settle('delete profile', async () => {
      await deleteProfileAsync(id);
    });

  const switchProfile = (profileId: string): Promise<ActionResult<void>> =>
    settle('switch profile', async () => {
      await switchProfileAsync(profileId);
    });

  const duplicateProfile = (id: string, _newName?: string): Promise<ActionResult<Profile>> =>
    settle('duplicate profile', () => Promise.resolve(duplicateProfileAsync(id)));

  const importProfiles = (
    request: ProfileImportRequest,
  ): Promise<ActionResult<ProfileImportResponse>> =>
    settle('import profiles', () => Promise.resolve(importProfilesAsync(request)));

  const exportProfiles = (): Promise<ActionResult<ProfileExportResponse>> =>
    settle('export profiles', async () => {
      const result = await getQueryClient().fetchQuery({
        queryKey: [...profileKeys.all, 'export'],
        queryFn: () => api.get<ProfileExportResponse>('/api/v1/profiles/export'),
        staleTime: 0,
      });
      logger.info(LogComponents.PROFILES, 'Profiles exported', {
        count: result.profiles.length,
      });
      return result;
    });

  const downloadProfiles = async (): Promise<ActionResult<void>> => {
    const exported = await exportProfiles();
    if (!exported.ok) {
      return exported;
    }
    return settle('download profiles', async () => {
      const blob = new Blob([JSON.stringify(exported.value, null, 2)], {
        type: 'application/json',
      });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `seed-profiles-${new Date().toISOString().split('T')[0]}.json`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
    });
  };

  return {
    refreshProfiles,
    refreshActiveProfile,
    createProfile,
    updateProfile,
    deleteProfile,
    switchProfile,
    duplicateProfile,
    importProfiles,
    exportProfiles,
    downloadProfiles,
  };
}
