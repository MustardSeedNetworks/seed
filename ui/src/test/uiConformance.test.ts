/**
 * Holds seed's UI to the fleet's shared controls and scale (UI-C-GATE-FLEET).
 * A control the design needs to draw itself says why in a comment above it,
 * `raw-control: <reason>`.
 */
import { resolve } from 'node:path';
import { assertUiConformance } from '@mustardseednetworks/ui-shared/test/uiConformance';
import { it } from 'vitest';

it('uses the shared controls and scale', () => {
  assertUiConformance({ root: resolve(import.meta.dirname, '../..'), dirs: ['src'] });
});
