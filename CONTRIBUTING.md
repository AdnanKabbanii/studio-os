# Contributing

Thanks for your interest in Studio OS.

1. Open an issue first for anything larger than a small fix, so we can agree on the approach.
2. Follow the conventions in [AGENTS.md](AGENTS.md): dependency direction, database rules, translations and code style.
3. After any SQL or API change, run `just gen` and commit the generated files.
4. Run `just check` before opening a pull request. It must pass.
5. A change to a prompt or a route's request shape needs an eval in `evals/` using synthetic inputs only.
6. Every new UI string needs a key in `web/src/i18n/en.ts` and an Arabic entry in `ar.ts`.

Never commit real client documents, personal data or API keys, including in tests and fixtures.
