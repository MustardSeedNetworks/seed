import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import i18n from '../i18n';
import { StatusRollup } from './StatusRollup';

// The rollup's behaviour is tested in ui-shared; this holds seed's state words.
afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('StatusRollup state words', () => {
  it.each([
    ['ok', 'All clear'],
    ['warn', 'Degraded'],
    ['crit', 'Critical'],
    ['unknown', 'No data'],
    ['idle', 'Idle'],
  ] as const)('%s reads %s', (state, word) => {
    render(<StatusRollup state={state} headline="h" />);
    expect(screen.getByText(word)).toBeInTheDocument();
  });

  it('speaks Spanish', async () => {
    await i18n.changeLanguage('es');
    render(<StatusRollup state="unknown" headline="h" />);
    expect(screen.getByText('Sin datos')).toBeInTheDocument();
  });
});
