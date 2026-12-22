import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { SearchInput } from '@mustardseednetworks/ui-shared/SearchInput';
import { Spinner } from '@mustardseednetworks/ui-shared/Spinner';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';

/** Create, edit, switch and transfer saved profiles. */

import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { Check, Copy, Download, Layers, Pencil, Plus, Trash2 } from 'lucide-react';
import type React from 'react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useProfileContext } from '../../contexts/profileContext';
import { cn, icon, radius, spacing } from '../../styles/theme';
import type { Profile, ProfileRequest } from '../../types/profile';
import { ApiActionError, useApiActionError } from '../ui/ApiActionError';
import { WriteGate } from '../ui/WriteGate';
import { ProfileEditor } from './ProfileEditor';

interface ProfileManagementProps {
  onClose: () => void;
}

/**
 * Modal-style management UI for MSP profiles (create, edit, delete, duplicate, import/export).
 */
export function ProfileManagement({ onClose }: ProfileManagementProps): React.ReactElement {
  const { t } = useTranslation();
  const {
    profiles,
    activeProfile,
    isLoading,
    error,
    createProfile,
    updateProfile,
    deleteProfile,
    switchProfile,
    duplicateProfile,
    downloadProfiles,
  } = useProfileContext();

  // Local state
  const [searchQuery, setSearchQuery] = useState('');
  const [editingProfile, setEditingProfile] = useState<Profile | null>(null);
  const [isEditorOpen, setIsEditorOpen] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState<string | null>(null);
  // One slot for the list's actions (clone, activate, export): they sit on
  // different controls, so the error names itself rather than being reused
  // by the next one; it stays until the profile set or the search changes.
  const listAction = useApiActionError([profiles, searchQuery]);
  const deleteAction = useApiActionError([deleteConfirm]);
  const exportAction = useApiActionError([profiles]);

  // Filter profiles by search
  const query = searchQuery.toLowerCase();
  const filteredProfiles = searchQuery.trim()
    ? profiles.filter(
        (p) => p.name.toLowerCase().includes(query) || p.description?.toLowerCase().includes(query),
      )
    : profiles;

  // Handlers
  const handleCreate = (): void => {
    setEditingProfile(null);
    setIsCreating(true);
    setIsEditorOpen(true);
  };

  const handleEdit = (profile: Profile): void => {
    setEditingProfile(profile);
    setIsCreating(false);
    setIsEditorOpen(true);
  };

  // The editor shows its own failure inline (ProfileEditor's onSave contract),
  // so a failed save returns it rather than raising a second banner here.
  const handleSave = async (data: ProfileRequest): Promise<ActionErrorValue | null> => {
    const result = isCreating
      ? await createProfile(data)
      : editingProfile
        ? await updateProfile(editingProfile.id, data)
        : null;
    if (result === null) {
      return null;
    }
    if (!result.ok) {
      return result.error;
    }
    setIsEditorOpen(false);
    return null;
  };

  const handleDelete = async (id: string): Promise<void> => {
    const result = await deleteProfile(id);
    if (result.ok) {
      setDeleteConfirm(null);
    } else {
      deleteAction.setError(result.error);
    }
  };

  const handleDuplicate = async (profile: Profile): Promise<void> => {
    const result = await duplicateProfile(profile.id);
    if (!result.ok) {
      listAction.setError(result.error);
    }
  };

  const handleSetActive = async (id: string): Promise<void> => {
    const result = await switchProfile(id);
    if (!result.ok) {
      listAction.setError(result.error);
    }
  };

  const handleExport = async (): Promise<void> => {
    const result = await downloadProfiles();
    if (!result.ok) {
      exportAction.setError(result.error);
    }
  };

  return (
    <>
      <Modal
        open
        onClose={onClose}
        title={t('profile.management')}
        closeLabel={t('common.close')}
        data-testid="profile-modal"
      >
        <p className="body-small text-text-muted mb-content">{t('profile.managementDesc')}</p>

        {/* Actions bar */}
        <div
          className={cn(
            spacing.pad.default,
            'border-b border-surface-border bg-surface-base flex flex-wrap items-center gap-compact',
          )}
        >
          <WriteGate>
            <Button
              variant="primary"
              icon={<Plus className={icon.size.sm} aria-hidden="true" />}
              onClick={handleCreate}
              data-testid="profile-create"
            >
              {t('profile.create')}
            </Button>
          </WriteGate>
          <Tooltip text={t('profile.export')}>
            <Button
              icon={<Download className={icon.size.sm} aria-hidden="true" />}
              onClick={handleExport}
            >
              {t('profile.export')}
            </Button>
          </Tooltip>

          {/* Search bar */}
          <div className="min-w-48 flex-1">
            <SearchInput
              value={searchQuery}
              onValueChange={setSearchQuery}
              label={t('profile.searchPlaceholder')}
              clearLabel={t('profile.clearSearch')}
              placeholder={t('profile.searchPlaceholder')}
            />
          </div>
        </div>

        <ApiActionError
          error={exportAction.error}
          onRetry={(): void => void handleExport()}
          className="mt-content"
          data-testid="profile-export-action-error"
        />
        <ApiActionError
          error={listAction.error}
          className="mt-content"
          data-testid="profile-action-error"
        />

        {/* Failure loading the list */}
        {error ? (
          <Alert tone="error" size="sm" className="mt-content">
            {error}
          </Alert>
        ) : null}

        {/* Scrollable content */}
        <div className="mt-content">
          {/* Loading state */}
          {isLoading && profiles.length === 0 ? (
            <div className="flex-center gap-compact py-centered body-small text-text-muted">
              <Spinner size="md" />
              {t('common.loading')}
            </div>
          ) : null}

          {/* Profile grid */}
          {!isLoading && filteredProfiles.length === 0 ? (
            <EmptyState
              icon={<Layers className={icon.size.lg} aria-hidden="true" />}
              title={searchQuery ? t('profile.noResults') : t('profile.noProfiles')}
              hint={searchQuery ? t('profile.noResultsDesc') : t('profile.noProfilesDesc')}
              action={
                searchQuery ? null : (
                  <WriteGate>
                    <Button onClick={handleCreate}>{t('profile.createFirst')}</Button>
                  </WriteGate>
                )
              }
            />
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-comfortable">
              {filteredProfiles.map((profile) => (
                <ProfileCard
                  key={profile.id}
                  profile={profile}
                  isActive={profile.id === activeProfile?.id}
                  onEdit={(): void => handleEdit(profile)}
                  onDelete={(): void => setDeleteConfirm(profile.id)}
                  onDuplicate={(): void => void handleDuplicate(profile)}
                  onSetActive={(): void => void handleSetActive(profile.id)}
                />
              ))}
            </div>
          )}
        </div>
      </Modal>
      {/* Profile editor modal */}
      {isEditorOpen ? (
        <ProfileEditor
          profile={editingProfile}
          onSave={handleSave}
          onCancel={(): void => setIsEditorOpen(false)}
          isLoading={isLoading}
        />
      ) : null}
      {/* Delete confirmation modal */}
      {deleteConfirm ? (
        <ConfirmDialog
          open
          title={t('profile.deleteConfirm')}
          message={
            <>
              {t('profile.deleteConfirmDesc', {
                name: profiles.find((p) => p.id === deleteConfirm)?.name || '',
              })}
              <ApiActionError
                error={deleteAction.error}
                className="mt-content"
                data-testid="profile-delete-action-error"
              />
            </>
          }
          confirmLabel={t('common.delete')}
          cancelLabel={t('common.cancel')}
          closeLabel={t('common.close')}
          onConfirm={(): void => void handleDelete(deleteConfirm)}
          onCancel={(): void => setDeleteConfirm(null)}
          confirming={isLoading}
        />
      ) : null}
    </>
  );
}

// ============================================================================
// Profile Card Component
// ============================================================================

interface ProfileCardProps {
  profile: Profile;
  isActive: boolean;
  onEdit: () => void;
  onDelete: () => void;
  onDuplicate: () => void;
  onSetActive: () => void;
}

function ProfileCard({
  profile,
  isActive,
  onEdit,
  onDelete,
  onDuplicate,
  onSetActive,
}: ProfileCardProps): React.ReactElement {
  const { t } = useTranslation();
  const locale = useLocale();

  return (
    <div
      className={cn(
        radius.lg,
        'border',
        isActive ? 'border-brand-primary ring-2 ring-brand-primary/20' : 'border-surface-border',
        'bg-surface-raised overflow-hidden',
      )}
    >
      {/* Card content */}
      <div className={cn(spacing.pad.default)}>
        <div className="flex items-start justify-between mb-2">
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-compact flex-wrap">
              <h3 className="heading-4 truncate">{profile.name}</h3>
              {profile.isDefault ? (
                <span className="caption px-1.5 py-0.5 rounded bg-brand-primary/10 text-brand-primary-strong font-medium">
                  {t('profile.default')}
                </span>
              ) : null}
              {isActive ? (
                <span className="caption px-1.5 py-0.5 rounded bg-status-success/10 text-status-success-strong font-medium">
                  {t('profile.active')}
                </span>
              ) : null}
            </div>
            {profile.description ? (
              <p className="caption text-text-muted mt-tight line-clamp-2">{profile.description}</p>
            ) : null}
          </div>
        </div>

        {/* Updated date */}
        <p className="caption text-text-muted mb-heading">
          {t('profile.updated')} {new Date(profile.updatedAt).toLocaleDateString(locale)}
        </p>

        {/* Action buttons - hidden for viewers (#1226). */}
        <WriteGate>
          <div className="flex items-center gap-compact flex-wrap">
            {/* Edit button */}
            <Tooltip text={t('common.edit')}>
              <Button
                size="sm"
                icon={<Pencil className={icon.size.sm} aria-hidden="true" />}
                onClick={onEdit}
              >
                {t('common.edit')}
              </Button>
            </Tooltip>

            {/* Clone/Duplicate button */}
            <Tooltip text={t('common.clone')}>
              <Button
                size="sm"
                icon={<Copy className={icon.size.sm} aria-hidden="true" />}
                onClick={onDuplicate}
              >
                {t('common.clone')}
              </Button>
            </Tooltip>

            {/* Delete button - only if not default and not active */}
            {profile.isDefault || isActive ? null : (
              <Tooltip text={t('common.delete')}>
                <Button
                  variant="destructive"
                  size="sm"
                  icon={<Trash2 className={icon.size.sm} aria-hidden="true" />}
                  onClick={onDelete}
                  data-testid={`profile-delete-${profile.id}`}
                >
                  {t('common.delete')}
                </Button>
              </Tooltip>
            )}

            {/* Activate button - only if not active */}
            {isActive ? null : (
              <Tooltip text={t('profile.activate')}>
                <Button
                  size="sm"
                  icon={<Check className={icon.size.sm} aria-hidden="true" />}
                  className="ml-auto"
                  onClick={onSetActive}
                >
                  {t('profile.activate')}
                </Button>
              </Tooltip>
            )}
          </div>
        </WriteGate>
      </div>
    </div>
  );
}

export default ProfileManagement;
