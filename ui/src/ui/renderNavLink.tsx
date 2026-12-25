import type { AppNavLinkProps } from '@mustardseednetworks/ui-shared/AppNav';
import type { ReactNode } from 'react';
import { Link } from 'wouter';

/** Points the shared rail's and phone menu's links at wouter. */
export function renderNavLink(props: AppNavLinkProps): ReactNode {
  return <Link {...props} />;
}
