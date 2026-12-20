import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { logger } from '../lib/logger';
import { ErrorBoundary } from './ErrorBoundary';

function Crash(): never {
  throw new Error('render failed');
}

afterEach(async () => {
  await i18n.changeLanguage('en');
});

describe('ErrorBoundary', () => {
  it('logs the render error and offers a reload, in the operator language', async () => {
    await i18n.changeLanguage('es');
    // React reports a caught render error on console.error; the logger is what we assert.
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const logged = vi.spyOn(logger, 'error').mockImplementation(() => undefined);
    render(
      <ErrorBoundary>
        <Crash />
      </ErrorBoundary>,
    );

    expect(screen.getByTestId('error-boundary-fallback')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Algo salió mal' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Recargar' })).toBeInTheDocument();
    expect(logged).toHaveBeenCalledWith(
      expect.anything(),
      'ErrorBoundary caught an error',
      expect.objectContaining({ message: 'render failed' }),
      expect.objectContaining({ componentStack: expect.any(String) }),
    );
  });

  it('renders its children when nothing throws', () => {
    render(
      <ErrorBoundary>
        <p>fine</p>
      </ErrorBoundary>,
    );
    expect(screen.getByText('fine')).toBeInTheDocument();
  });
});
