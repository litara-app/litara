# Credentials

App credentials let a reading app use your library without your account password. Each credential works only for its own purpose (an OPDS catalog or KOReader sync), can be revoked at any time, and cannot sign in to Litara or change anything.

## Creating one

Choose **New credential**, give it a name you will recognise and pick what it is used for. Litara shows the username and password once: copy the password before you close the dialog, because it is not shown again. For OPDS, the page also shows the catalog address (and the OPDS 2.0 address) to give your reading app.

OPDS and KOReader sync start turned off. You can create a credential before an administrator turns them on under [Integrations](integrations.md); it works once they do.

## Revoking

Revoking is permanent and takes effect on the app's next request. Create a new credential to replace one.
