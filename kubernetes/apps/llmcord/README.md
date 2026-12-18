# llmcord (Discord LLM bot)

**Definition:** a Discord bot that turns Discord into an LLM chat front end.
**Use:** @mention the bot (or reply to its messages) to talk to a local or cloud model; conversation history lives in Discord reply chains, so there is no database.

## Deployment

- Runs as a single Deployment in the `llmcord` namespace (plus a summarizer CronJob and a wiki-dump CronJob).
- The bot source and prompt configuration are in the `llmcord-app` ConfigMap, stored **SOPS-encrypted** in Git and decrypted by Flux at reconcile time.
- Runtime credentials live in the out-of-band `llmcord-secrets` Secret (Discord token/client ID, provider API key) - never in Git.
- Egress-only: Discord and LLM providers over 443. No ingress, no public UI.
- The bot's ServiceAccount has a namespace-scoped Role (create/poll summarizer Jobs) - see `rbac.yaml`.
