# Security Policy

## Supported versions

Security fixes are provided for the latest `v1.x` release on `main`.

## Reporting a vulnerability

Please do not open a public issue for security problems. Report them privately
through GitHub Security Advisories ("Report a vulnerability") on this
repository.

Include:

- affected version/commit,
- a minimal reproduction (without real credentials or tokens),
- impact and any suggested mitigation.

## Credential and token handling

- Never commit portal credentials, session tokens, or `.env` files.
- Pass credentials through environment variables or a secret manager.
- The library keeps tokens in memory only and masks tokens in network error
  URLs, but returned URLs from `GetDownloadURL` contain the live token. Do not
  log or share them.
- Cross-host HTTP redirects are refused, and token query parameters are
  stripped from `Referer` on same-host redirects.
- `WithLogger` events contain metadata and redacted errors only; review custom
  integrations before forwarding logs to third parties.
- Live integration tests are opt-in via environment variables
  (`FATURA_TEST_USER`, `FATURA_TEST_PASS`, and `FATURA_INTEGRATION_WRITE=1`).
