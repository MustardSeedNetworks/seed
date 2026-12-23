/** Contextual, translated help for the current Seed page. */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { RightDrawer } from '@mustardseednetworks/ui-shared/RightDrawer';
import { SearchInput } from '@mustardseednetworks/ui-shared/SearchInput';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { type ReactElement, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import '../../i18n/helpTexts';
import { HelpSectionBody } from './HelpSectionBody';
import { sectionSearchText } from './helpModel';
import { helpSections } from './helpSections';

interface HelpDrawerProps {
  isOpen: boolean;
  onClose: () => void;
  /** Application version from backend, shown in the header. */
  version?: string;
  /**
   * Section this open was requested on — supplied by a page header's (?).
   * The shell clears it on close, so clicking (?) always lands on the page's
   * own section even if the reader browsed elsewhere during the last open.
   */
  section?: string;
}

export function HelpDrawer({
  isOpen,
  onClose,
  version,
  section,
}: HelpDrawerProps): ReactElement | null {
  const { t } = useTranslation(['help', 'cards', 'pages', 'common', 'security']);
  const [activeSection, setActiveSection] = useState<string>(section ?? 'about');
  const [requestedSection, setRequestedSection] = useState(section);
  const [wasOpen, setWasOpen] = useState(isOpen);
  const [searchQuery, setSearchQuery] = useState('');
  const sectionSelectRef = useRef<HTMLSelectElement>(null);

  if (section !== requestedSection || isOpen !== wasOpen) {
    setRequestedSection(section);
    setWasOpen(isOpen);
    setSearchQuery('');
    if (section) {
      setActiveSection(section);
    }
  }

  const query = searchQuery.trim().toLowerCase();

  // Filter the TOC: a section matches on its translated title, its id, or any
  // of its rendered body text / keywords.
  const filteredSections = query
    ? helpSections.filter((candidate) => {
        const title = t(candidate.titleKey).toLowerCase();
        return (
          title.includes(query) ||
          candidate.id.toLowerCase().includes(query) ||
          sectionSearchText(candidate, t).includes(query)
        );
      })
    : helpSections;

  // Keep the active section valid as the filter narrows the list.
  const currentSection =
    filteredSections.find((s) => s.id === activeSection) ??
    filteredSections.at(0) ??
    helpSections.at(0);

  // No sections at all means the drawer has nothing to show. Rendering it
  // anyway produced a header for a section that does not exist.
  if (!(isOpen && currentSection)) {
    return null;
  }

  return (
    <RightDrawer
      open={isOpen}
      onClose={onClose}
      title={t('modal.title')}
      closeLabel={t('modal.closeHelp')}
      data-testid="help-drawer"
    >
      <div className="space-y-4">
        {version ? (
          <p className="text-xs text-text-muted">
            {version.startsWith('v') ? version : `v${version}`}
          </p>
        ) : null}

        <SearchInput
          value={searchQuery}
          onValueChange={setSearchQuery}
          label={t('modal.searchPlaceholder')}
          clearLabel={t('modal.clearSearch')}
          placeholder={t('modal.searchPlaceholder')}
        />

        <FormField label={t('modal.contents')}>
          {(control) => (
            <Select
              {...control}
              ref={sectionSelectRef}
              data-testid="help-section-select"
              value={currentSection.id}
              onValueChange={setActiveSection}
              options={(filteredSections.length > 0 ? filteredSections : helpSections).map(
                (entry) => ({ value: entry.id, label: t(entry.titleKey) }),
              )}
            />
          )}
        </FormField>

        <div
          // Reset scroll on reopen: keying the pane to the active section
          // remounts it, so it always starts at the top.
          key={currentSection.id}
          data-testid="help-drawer-content"
        >
          <h3 className="heading-4">{t(currentSection.titleKey)}</h3>
          <Button
            variant="link"
            size="sm"
            onClick={() => sectionSelectRef.current?.focus()}
            data-testid="help-return-to-select"
            className="mb-2"
          >
            {t('modal.backToSections')}
          </Button>
          <HelpSectionBody blocks={currentSection.blocks} />
        </div>
      </div>
    </RightDrawer>
  );
}

export default HelpDrawer;
