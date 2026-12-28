import { Button } from '@mustardseednetworks/ui-shared/Button';
import type { TooltipDescription } from '@mustardseednetworks/ui-shared/Tooltip';
import { Info } from '../../ui/Icons';

/** The Info button that carries the read-only reason beside a disabled control. */
export function ReadOnlyInfo({
  description,
  reason,
}: {
  description: TooltipDescription;
  reason: string | undefined;
}) {
  if (!reason) return null;
  return (
    <Button
      variant="ghost"
      size="xs"
      iconOnly
      icon={<Info className="h-4 w-4" aria-hidden="true" />}
      aria-label={reason}
      {...description}
      onClick={(event) => event.preventDefault()}
    />
  );
}
