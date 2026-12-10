# KOReader sync

KOReader can sync its reading position with Litara using a KOReader [credential](credentials.md). An administrator turns KOReader sync on under [Integrations](integrations.md).

KOReader keeps its own position in Litara, separate from your place in the Litara reader, and it never changes whether a book is marked finished.

## Conflicts

When a device would overwrite a position saved by another device, Litara keeps the incoming position here, under **Waiting for your decision**, instead of replacing the saved one. Choose **Keep the saved position** or **Use this device's position**. **Reapply this position** records it again as a new, deliberate change; the device reads the result on its next sync.

## Document bindings

KOReader identifies a book by a fingerprint of its file. When two files have the same fingerprint, a device cannot tell which one it opened: choose the right one on that book's page under *KOReader*. Existing bindings are listed here.
