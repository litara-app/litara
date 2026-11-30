# ADR-0122: Creating a library in Administration gives its creator access

Status: Accepted
Date: 2026-11-29
Decision owner: Repository owner
Amends: [ADR-0031](0031-admin-provisioned-accounts-and-library-grants.md)

## Context

The owner added a library under Administration. The page loaded for a while and then said "Access to this library was
removed". Administration created the library without a grant and then opened its page, whose requests need one
([ADR-0056](0056-shared-catalog-administrator-library-permissions.md)). The way out it described did not work either:
the library list under Users, like every library list, holds only the libraries the signed-in account has been granted.
A library created this way could not be reached or granted from the web app. Setup was not affected, because it makes
the grant itself ([ADR-0119](0119-web-first-run-setup.md)).

## Decision

On 2026-11-29 the owner chose, from presented options:

- **Creating a library in Administration also gives its creator access to it, and the form says so**, as setup already
  does.

The rest of ADR-0031 stands: new users have no library access, and being an administrator grants none. Another
administrator needs a grant of their own.

## Alternatives

- Keep grants separate, and list every library to administrators under Users, including the names of libraries they
  cannot read, so that they grant themselves access. Not chosen.

## Consequences

The web app creates the library and then makes the grant, as setup does. The API is unchanged: `POST
/api/v1/admin/libraries` alone still gives no one access, so other clients make the grant themselves. If the grant
fails, the form keeps the new library and pressing the button again retries it without creating a second one. Leaving
the page at that point still leaves a library that the web app cannot reach, and so does removing the last grant of a
library.

## Verification

- A web test: creating a library makes the grant for the signed-in account; after a failed grant, a second try creates
  no second library.
- The web typecheck and unit tests.

Done on 2026-11-29: both web checks. The browser end-to-end tests ran afterwards, in parts; the admin group passed. No
end-to-end test was added for creating a library.

## Open questions

None within this record's scope.
