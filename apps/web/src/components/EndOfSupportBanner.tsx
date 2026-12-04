import { Alert, Anchor, Text } from '@mantine/core';
import { IconAlertTriangle, IconExternalLink } from '@tabler/icons-react';
import { useAtom } from 'jotai';
import { v1EndOfSupportDismissedAtom } from '../store/atoms';

export const MIGRATION_GUIDE_URL =
  'https://github.com/litara-app/litara/blob/main/docs/migrating-from-v1.md';

interface EndOfSupportBannerProps {
  /** When false the notice cannot be closed (used on the About page). */
  dismissible?: boolean;
}

/**
 * Litara v1 end-of-support notice. Shown on every page until the user
 * closes it; the choice is remembered in this browser's localStorage.
 */
export function EndOfSupportBanner({
  dismissible = true,
}: EndOfSupportBannerProps) {
  const [dismissed, setDismissed] = useAtom(v1EndOfSupportDismissedAtom);

  if (dismissible && dismissed) return null;

  return (
    <Alert
      icon={<IconAlertTriangle size={16} />}
      color="orange"
      mb="md"
      title="Litara v1 is no longer supported"
      withCloseButton={dismissible}
      closeButtonLabel="Dismiss end-of-support notice"
      onClose={() => setDismissed(true)}
    >
      <Text size="sm">
        Litara 2.0 is the way forward; it is not an automatic upgrade. This is
        the final v1 release and it will not receive further fixes.
      </Text>
      <Anchor
        href={MIGRATION_GUIDE_URL}
        target="_blank"
        rel="noopener noreferrer"
        size="sm"
        mt={4}
        style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}
      >
        <IconExternalLink size={14} />
        Read the migration guide
      </Anchor>
    </Alert>
  );
}
