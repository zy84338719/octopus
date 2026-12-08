# Security Policy

## Supported Versions

Only the latest `main` branch receives security fixes.

## Reporting a Vulnerability

Please **do not** open a public issue for security problems.

Use GitHub's private vulnerability reporting:

1. Open the repository's **Security** tab.
2. Click **Report a vulnerability**.
3. Include reproduction steps, affected version/commit, and impact.

You can expect an initial acknowledgement within 72 hours. Please give us a
reasonable window to release a fix before public disclosure.

## Secrets

This repository never accepts real credentials in code, tests, issues, or
pull requests. If you find a committed secret, report it privately and rotate
the credential immediately — removing it from the current tree does not remove
it from Git history or from any clone.