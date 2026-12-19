/**
 * The shared useTableLabels reads seed's `common:table.*` keys; these hold
 * that every one resolves in Spanish, with no English left behind.
 */
import { useTableLabels } from '@mustardseednetworks/ui-shared/useTableLabels';
import { renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import i18n from './index';

beforeEach(async () => {
  await i18n.changeLanguage('es');
});
afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('common:table labels', () => {
  it('speaks Spanish with no English left behind', () => {
    const { result } = renderHook(() => useTableLabels<string>());
    expect(result.current.selectAll).toBe('Seleccionar todas las filas de esta página');
    expect(result.current.selectRow('x')).toBe('Seleccionar fila');
    expect(result.current.pagination).toBe('Páginas de la tabla');
    expect(result.current.previousPage).toBe('Página anterior');
    expect(result.current.nextPage).toBe('Página siguiente');
    expect(result.current.loading).toBe('Cargando');
    expect(result.current.pageStatus(2, 5, 113)).toBe('Página 2 de 5 (113 filas)');
    expect(result.current.actions).toBe('Acciones');
  });
});
