/**
 * The phone-width gate's setup-command (MustardSeedNetworks/.github
 * phone-width.yml): sign the fresh E2E daemon in with the suite's own sign-in
 * and save the session, so the gate visits each route signed in rather than
 * judging the login screen. Runs under plain `node`, so local imports carry
 * `.ts`.
 */
import { runPhoneWidthSetup } from '@mustardseednetworks/ui-shared/e2e/phoneWidth';

import { signIn } from './helpers/sign-in.ts';

await runPhoneWidthSetup(signIn);
