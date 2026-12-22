import { PageLoadError } from '@mustardseednetworks/ui-shared/lazyPage';
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { logger } from '../lib/logger';
import { ErrorBoundary } from './ErrorBoundary';
import { PageErrorBoundary } from './PageErrorBoundary';

function Crash(): never {
  throw new Error('render failed');
}

function LostPage(): never {
  throw new PageLoadError(new Error('404'));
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

describe('PageErrorBoundary', () => {
  it('says Seed was updated when a page file is gone, and offers a reload', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    vi.spyOn(logger, 'error').mockImplementation(() => undefined);
    render(
      <PageErrorBoundary>
        <LostPage />
      </PageErrorBoundary>,
    );
    expect(screen.getByTestId('page-load-error')).toHaveTextContent('Seed was updated');
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
  });

  it('calls any other error a page error, with a retry', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    vi.spyOn(logger, 'error').mockImplementation(() => undefined);
    render(
      <PageErrorBoundary>
        <Crash />
      </PageErrorBoundary>,
    );
    expect(screen.queryByTestId('page-load-error')).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'This page stopped working' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});
