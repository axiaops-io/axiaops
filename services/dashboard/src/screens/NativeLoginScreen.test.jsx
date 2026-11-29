// Pins the password-manager fix: Bitwarden & co. re-fire change/blur on the
// email field with the SAME value while autofilling. That used to flip the
// phase back to 'email', unmount the password input and re-run SSO discovery
// in a loop, wiping the filled password. A re-announced email must leave the
// password field mounted and must not trigger a second discovery call.
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import NativeLoginScreen from './NativeLoginScreen';

const discoverSSO = vi.fn();
vi.mock('../api/client', () => ({ discoverSSO: (...a) => discoverSSO(...a) }));
vi.mock('./_authShell', async () => {
  const actual = await vi.importActual('./_authShell');
  return {
    ...actual,
    useAuthTheme: () => ({
      styles: new Proxy({}, { get: () => ({}) }),
      colors: new Proxy({}, { get: () => '#000' }),
      isDark: true,
      toggleTheme: () => {},
    }),
  };
});

describe('NativeLoginScreen autofill stability', () => {
  beforeEach(() => {
    discoverSSO.mockReset();
    discoverSSO.mockResolvedValue({ has_sso: false });
  });

  it('keeps the password field mounted when the same email is re-announced', async () => {
    render(<NativeLoginScreen onSubmit={() => {}} loading={false} error="" />);
    const email = screen.getByLabelText('Email');

    fireEvent.change(email, { target: { value: 'a@b.io' } });
    fireEvent.blur(email);
    const password = await screen.findByLabelText('Password');
    fireEvent.change(password, { target: { value: 'secret' } });

    // Autofill replays change + blur with an identical value.
    fireEvent.change(email, { target: { value: 'a@b.io' } });
    fireEvent.blur(email);

    await waitFor(() => expect(screen.getByLabelText('Password')).toBe(password));
    expect(password.value).toBe('secret');
    expect(discoverSSO).toHaveBeenCalledTimes(1);
  });

  it('still re-runs discovery when the email really changes', async () => {
    render(<NativeLoginScreen onSubmit={() => {}} loading={false} error="" />);
    const email = screen.getByLabelText('Email');

    fireEvent.change(email, { target: { value: 'a@b.io' } });
    fireEvent.blur(email);
    await screen.findByLabelText('Password');

    fireEvent.change(email, { target: { value: 'c@d.io' } });
    fireEvent.blur(email);
    await waitFor(() => expect(discoverSSO).toHaveBeenCalledTimes(2));
    expect(discoverSSO).toHaveBeenLastCalledWith('c@d.io');
  });
});
