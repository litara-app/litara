# Integrations

Setup › Integrations turns on the services that reach Litara from outside the web app:

- **OPDS catalog and downloads**, for reading apps that browse an OPDS catalog.
- **Email delivery**, with the largest file that can be emailed (1 to 100 MiB) and the number of emails per person per hour.
- **KOReader progress sync.**

All three start turned off. A turned-off service refuses every request, even with a valid credential. People create their own credentials under [Credentials](credentials.md).

This page also holds the switch for reading in the browser (see [Web reader security](../README.md#web-reader-security)), the guide marks beside page titles, and agent access over MCP ([Agent access over MCP](../operations/agents.md)).
