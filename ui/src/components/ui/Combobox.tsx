/**
 * Combobox — generic typeahead select built on cmdk for consistency
 * with the command palette.
 *
 * Keyboard accessible (arrow keys, enter, escape). Lightweight wrapper
 * around `cmdk` so the same look-and-feel applies wherever the user
 * picks from a list.
 *
 * Example:
 *   <Combobox<Iface>
 *     value={selected}
 *     onChange={setSelected}
 *     options={interfaces}
 *     getKey={(o) => o.name}
 *     getLabel={(o) => `${o.name} (${o.speed} Mbps)`}
 *     placeholder="Select interface…"
 *   />
 */

import { accessibleNameIncluding } from '@mustardseednetworks/ui-shared/accessibleName';
import { Command } from 'cmdk';
import { Check, ChevronsUpDown } from 'lucide-react';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

export interface ComboboxProps<T> {
  value: T | null;
  onChange: (next: T) => void;
  options: T[];
  getKey: (option: T) => string;
  getLabel: (option: T) => string;
  renderItem?: (option: T, isSelected: boolean) => ReactNode;
  placeholder?: string;
  emptyText?: string;
  className?: string;
  /** ARIA label so screen-reader users know what the combobox controls. */
  ariaLabel?: string;
  disabled?: boolean;
}

export function Combobox<T>({
  value,
  onChange,
  options,
  getKey,
  getLabel,
  renderItem,
  placeholder = 'Select…',
  emptyText,
  className = '',
  ariaLabel = 'Combobox',
  disabled = false,
}: ComboboxProps<T>): React.JSX.Element {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const containerRef = useRef<HTMLDivElement>(null);

  // Close on outside click.
  useEffect(() => {
    if (!open) {
      return;
    }
    const onClick = (e: MouseEvent): void => {
      if (!containerRef.current?.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, [open]);

  useEffect(() => {
    if (!open) {
      setQuery('');
    }
  }, [open]);

  const selectedLabel = value ? getLabel(value) : '';

  const handleSelect = (option: T): void => {
    onChange(option);
    setOpen(false);
  };

  return (
    <div ref={containerRef} className={`relative inline-block w-full ${className}`}>
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={accessibleNameIncluding(ariaLabel, selectedLabel || placeholder)}
        disabled={disabled}
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center justify-between gap-compact rounded-lg border border-surface-border bg-bg-base/60 px-3 py-row text-sm text-text-primary transition-colors hover:border-surface-border focus:outline-none focus:ring-2 focus:ring-brand-primary/30 disabled:cursor-not-allowed disabled:control-disabled"
      >
        <span className={selectedLabel ? '' : 'text-text-muted'}>
          {selectedLabel || placeholder}
        </span>
        <ChevronsUpDown className="h-4 w-4 text-text-muted" aria-hidden="true" />
      </button>
      {open ? (
        <div className="absolute left-0 right-0 z-40 mt-tight rounded-lg border border-surface-border bg-bg-surface shadow-xl">
          <Command shouldFilter={true} className="overflow-hidden rounded-lg">
            <Command.Input
              autoFocus={true}
              value={query}
              onValueChange={setQuery}
              placeholder={t('labels.searchPlaceholder')}
              className="w-full bg-transparent px-3 py-row text-sm text-text-primary placeholder:text-text-muted focus:outline-none border-b border-surface-border"
            />
            <Command.List className="max-h-60 overflow-y-auto py-compact text-sm">
              <Command.Empty className="px-3 py-4 text-center text-text-muted">
                {emptyText ?? t('labels.noMatches')}
              </Command.Empty>
              {options.map((option) => {
                const key = getKey(option);
                const label = getLabel(option);
                const isSelected = value !== null && getKey(value) === key;
                return (
                  <Command.Item
                    key={key}
                    value={`${label} ${key}`}
                    onSelect={() => handleSelect(option)}
                    className="flex cursor-pointer items-center gap-compact px-3 py-row text-text-primary aria-selected:bg-surface-hover"
                  >
                    <span className="flex-1">
                      {renderItem !== undefined
                        ? (renderItem(option, isSelected) ?? null)
                        : label || null}
                    </span>
                    {isSelected ? (
                      <Check className="h-4 w-4 text-brand-accent" aria-hidden="true" />
                    ) : null}
                  </Command.Item>
                );
              })}
            </Command.List>
          </Command>
        </div>
      ) : null}
    </div>
  );
}
