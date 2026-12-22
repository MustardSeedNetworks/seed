import { renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import type { Profile, ProfileSettings } from '../types/profile';
import { useCardSettings, useIperfSettings, useProfileStore } from './profileStore';

function store(settings: ProfileSettings, defaults: unknown = null) {
  useProfileStore.setState({
    activeProfile: { id: 'p1', config: { settings } } as unknown as Profile,
    backendDefaults: defaults as never,
  });
}

afterEach(() => useProfileStore.setState({ activeProfile: null, backendDefaults: null }));

describe('settings a profile stores in part', () => {
  // A profile that stored one card used to replace every other card's
  // settings, and the app stopped on the first one it read.
  it('keep the defaults of the cards it does not name', () => {
    store({ cardSettings: { dns: { enabled: true, autoRunOnLink: false } } } as ProfileSettings);
    const { result } = renderHook(() => useCardSettings());
    expect(result.current.dns).toEqual({ enabled: true, autoRunOnLink: false });
    expect(result.current.link).toEqual({ enabled: true, autoRunOnLink: true });
    expect(result.current.performance?.speedtest).toEqual({ enabled: true, autoRunOnLink: true });
  });

  it('override the daemon defaults field by field, and a list whole', () => {
    store({ iperf: { server: '10.0.0.9', tags: ['a'] } } as unknown as ProfileSettings, {
      iperf: { server: '', port: 5201, tags: ['b', 'c'] },
    });
    const { result } = renderHook(() => useIperfSettings());
    expect(result.current).toEqual({ server: '10.0.0.9', port: 5201, tags: ['a'] });
  });
});
