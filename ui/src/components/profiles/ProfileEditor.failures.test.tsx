/**
 * ProfileEditor.failures.test.tsx — a refused save is explained inside the editor.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { ProfileEditor } from './ProfileEditor';

describe('ProfileEditor — refused save', () => {
  it('shows the message, hint and request id until a field changes', async () => {
    const onSave = vi.fn(async () => ({ message: 'M', hint: 'H', requestId: 'R' }));
    render(<ProfileEditor profile={null} onSave={onSave} onCancel={vi.fn()} isLoading={false} />);

    const name = screen.getByLabelText(/name/i);
    await userEvent.type(name, 'Site A');
    await userEvent.tab();
    await userEvent.click(screen.getByRole('button', { name: 'Create' }));

    const box = await screen.findByTestId('profile-editor-action-error');
    expect(box).toHaveTextContent('M');
    expect(box).toHaveTextContent('H');
    expect(box).toHaveTextContent('R');

    await userEvent.type(name, 'x');
    expect(screen.queryByTestId('profile-editor-action-error')).not.toBeInTheDocument();
  });
});
