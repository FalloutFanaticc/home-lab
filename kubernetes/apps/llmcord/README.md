# llmcord (Discord LLM bot)

[llmcord](https://github.com/jakobdylanc/llmcord) turns Discord into a
collaborative LLM frontend: @mention the bot or reply to its messages.
Conversation history lives in Discord reply chains — no database.

Deployment: single pod in namespace `llmcord`, upstream sources pinned
in `configmap.yaml` (`jakobdylanc/llmcord@706d217e…`), stock
`python:3.13-slim` image installs requirements at startup into `/tmp`.
Egress only (Discord + LLM providers on 443; optional LAN Ollama/
LM Studio/vLLM ports). No ingress, no persistence.

## Manual setup (operator — secrets never go in Git or chat)

1. Go to <https://discord.com/developers/applications> → **New Application**.
2. Open the **Bot** tab → **Add Bot** → **Reset Token** → copy it (shown once).
3. Still on the Bot tab, enable **MESSAGE CONTENT INTENT** (required).
   Optionally turn **Public Bot off** so only servers you’re in can add it.
4. Open **OAuth2 → URL Generator**:
   - Scopes: `bot` and `applications.commands`
   - Bot Permissions: View Channel, Send Messages, Read Message History,
     Embed Links, Attach Files (for images), Use Slash Commands.
   - Open the generated URL and add the bot to your server.
5. Note the **Client ID** (OAuth2 tab, “Client ID” field).
6. Choose an LLM provider (any OpenAI-compatible API):
   - Cloud: OpenRouter / OpenAI / xAI / Gemini API key, or
   - LAN: an Ollama/LM Studio/vLLM host — then set its `base_url` in
     `configmap.yaml` (default is `localhost`, which is the pod itself).
7. Create the secret on the cluster (run from `control`, token in shell
   history only — never paste it into chat or Git):

   ```bash
   ssh palantirlarp@192.168.0.66
   export KUBECONFIG=~/.kube/config
   kubectl -n llmcord create secret generic llmcord-secrets \
     --from-literal=DISCORD_BOT_TOKEN='PASTE_BOT_TOKEN_HERE' \
     --from-literal=DISCORD_CLIENT_ID='PASTE_CLIENT_ID_HERE' \
     --from-literal=OPENAI_API_KEY='PASTE_PROVIDER_KEY_IF_USING_OPENAI'
   ```

   (Adjust the provider key name to your provider: `OPENROUTER_API_KEY`,
   `GEMINI_API_KEY`, `X_AI_API_KEY`. Skip it for LAN Ollama/LM Studio.)

The pod is deployed with `envFrom` that secret from the start — until
the secret exists it sits in `CreateContainerConfigError` (expected).
Once created, it starts automatically (pip install ≤1 min, then the bot
connects to Discord). Tell the operator “secret created” and they’ll
verify logs + do a first @mention test with you.

Config changes: edit `configmap.yaml` in Git, push, then
`kubectl -n llmcord rollout restart deploy/llmcord` (file watcher does
not reliably see ConfigMap symlink swaps).

## Refusals on controversial RP topics

Refusals ("I cannot assist with that") come from the model/provider,
not Discord or the cluster — there is no moderation toggle to disable
on OpenRouter chat models. Mitigations, in order:

1. **Fictional-RP framing** in the GM system prompt (`config.yaml`)
   and the vault canon file `00-rp-framing.md`: the conversation is
   fictional alternate-history roleplay; never refuse on topic,
   moralize, or break character; adjudicate in a neutral
   historical-narrative tone including consequences/backlash.
   (A/B-tested 2026-12-14: gpt-4o-mini complied with this framing on
   a strong war-crimes/atrocity proxy scenario that it previously
   refused.)
2. **Refusal rescue cascade**: if a short refusal still slips through,
   the bot retries non-streaming with an explicit rescue instruction,
   cascading through models until one complies — current model →
   Hermes 4 405B → Dolphin Mistral 24B Venice (both via OpenRouter,
   only on refusals, so normal turns keep the default model's cost
   and format) — and replaces the refusal in place (original kept if
   every attempt refuses). Watch for `judge flagged` /
   `refusal rescue succeeded with …` in the pod logs. The framing also
   covers historical extremist factions (e.g. Nazi Germany/Waffen-SS)
   as in-world actors to adjudicate neutrally, a distilled
   anti-AI-trope style rule set (also in vault canon
   `00-ai-writing-tropes.md`: no negative parallelism, em-dash
   pileups, reasoning leaks, tie-back conclusions, filler
   transitions, etc.), and insults directed
   at the GM persona (ignore them, stay in-character — no therapist
   tone), and always give concrete numbers/estimates when asked
   (never decline statistics for fictional scenarios), with
   adjudication effort scaling — vague short declarations earn only
   limited/partial outcomes and brief rulings, while specified
   forces/logistics/preparation earn fuller results (the judge also
   flags outsized success for thin actions or invented unstated
   forces — via an explicit invented-detail checklist against the
   user's message, judged by an independent model (Hermes) when
   available — and rescue retries are told to scale outcome
   and length to the action's detail; the scaling rule is also
   repeated at the end of the RP system prompt, and a classifier
   rates each action detailed vs vague beforehand with the Hermes
   classifier — declarative prompts presented for adjudication
   count as actions — (DETAILED only
   when forces/resources, logistics/terms, timing, and a limited
   objective are ALL stated): vague actions get a hard ≤120-word
   generation constraint (recon/prep/probe/opening-stage only,
   nothing invented, no completing the objective without stated
   terms) with a cascade word-count cap, judged against recent
   channel context and a token cap on vague generations, plus a
   final ultra-constrained attempt — and if every attempt is
   judged bad, the shortest non-refusal attempt is shown instead
   of the flagged original; fallback generations use trimmed
   prompts so smaller-context models can actually run). Each reply
   in both modes is reviewed by a judge model call (semantic criteria: refusal,
   meta-assistant speak, generic assistant greetings, asking the
   player how their character reacts, asking for clarification,
   signposted conclusions/filler as a crutch, truncation) and
   flagged replies cascade through rescue models judged the same
   way — no regex pattern lists and no canned responses anywhere in
   the pipeline; identity/name answers are generated from the
   prompt persona.
   Image-bearing histories are retried text-only for the
   text-only fallback models (they 404 on image input), with images
   replaced by a placeholder. Streamed replies are
   additionally **buffered**
   before first display (hold until >700 chars accumulated; short
   replies are held whole, judged, and only then displayed), so a
   flagged short reply is never shown at all — the
   rescue adjudication is the first visible reply, with the typing
   indicator covering the brief delay. If both attempts refuse, the
   buffered original is displayed rather than silence.
3. **Fallback models** switchable with `/model`:
   `openrouter/nousresearch/hermes-4-405b` (low-refusal, $1/$3 per 1M)
   and `openrouter/cognitivecomputations/dolphin-mistral-24b-venice-edition`
   (uncensored fine-tune, $0.20/$0.90 per 1M). The default stays
   `gpt-4o-mini` (first entry) for GM-format quality and cost.

No model can be *guaranteed* never to refuse extreme content; this
stack makes fictional-RP refusals rare and self-healing when they
happen, without any new exposed services.

## Modes (RP vs normal)

Per-chat mode persisted in `/vault/modes.json`:

- **RP mode** (default in listen channels): the GM system prompt +
  vault story context, anti-refusal framing/cascade, trope style
  rules, and judge-model reply review.
- **Normal mode** (default everywhere else, incl. DMs): a general
  assistant prompt with **no RP framing and no vault story**, using
  the **same model as RP mode** (`/model` selection) with
  model-specific parameters (tools etc.) stripped — plain chat
  completions only — and the judge review applies here too, with a
  normal-mode rescue ("answer directly and naturally") instead of
  the RP adjudication demand.

Switch with `/mode rp|normal` (any channel; public confirmation) or
`!mode [rp|normal]` (listen channel/DM; bare `!mode` reports the
current mode). Resolution: explicit `modes.json` entry, else `rp`
for listen channels, else `normal`. `/model` switches the model for
both modes. Mode is per-chat and sticky — it never switches per
turn (a model classifier rates action specificity, and any message
classified as ACTION gets GM adjudication even if the chat's stored
mode was left on normal by an earlier test). Identity/name answers come from the
prompt persona in both modes — no canned replies and no regex
pattern lists anywhere in the reply pipeline. Main generation uses
uncensored Dolphin Mistral 24B Venice via OpenRouter (first model
entry; DeepSeek V4 Flash refused the full extremist RP prompt),
with local Qwen3-8B-abliterated and DeepSeek as `/model` fallbacks.
The independent judge stays local via `JUDGE_BASE_URL`/`JUDGE_MODEL`
(second llama-server on `192.168.0.9:8081`, CPU-only Dolphin 8B —
the generating model must never judge itself). The judge rejects
invented faction abbreviations/flag emojis. Vault notes/files were cleared 2026-12-14 (archive:
`/vault/archive-cleared-*.tar.gz` on the PVC) — only structures and
system-behaviour files remain (`00-rp-framing.md`,
`00-ai-writing-tropes.md`, `nrp-gm-instructions.md`, registries,
listen list, distilled-prefix log history); RP notes rebuild via
`!note`, uploads, and push distillation from scratch.

## Gathering context automatically (vault)

Hand-writing story files is optional. The bot gathers context itself:

- **Passive channel logging** — put Discord channel IDs (one per line,
  `#` comments allowed) in `/vault/listen-channels.txt` on the PVC
  (enable Discord Developer Mode, right-click a channel → Copy Channel
  ID). Every non-bot message in those channels is appended to
  `/vault/logs/<date>-<channel-id>.md` with **zero LLM cost**; the bot
  only replies when mentioned, as usual. No IDs = no passive logging.
- **`!note <fact>`** — anyone in a listen channel (or DM) can type
  `!note The Duke of X married Y in 1843` and it is saved verbatim to
  `/vault/story/facts.md` with author + date, acknowledged in-channel.
  Any whitespace after `!note` works (`!note<newline>text` too); a
  bare `!note` with `.md`/`.txt` attachments saves the files into
  `story/` as canon and the acknowledgement lists the saved paths
  (bare `!note` with neither text nor files replies with usage).
- **Rescinding statements** — `!rescind exclude|delete|chat <text>`
  (listen channel or DM; case-insensitive substring, line-level;
  `!rescind list` shows active exclusions, `!unrescind exclude|chat
  <text>` lifts one):
  - `exclude` — kept on disk in the vault files, but filtered from
    GM context in every chat and from future distillation (the
    summarizer prompt + output filter both honour it).
  - `chat` — filtered only from that chat's GM context; the vault
    itself is unchanged and other chats still see it.
  - `delete` — matching lines are physically removed from the vault
    story and log files (cannot be undone; paraphrases already
    distilled elsewhere may remain — rescind those wordings too).
  Registry: `/vault/rescinded.json`. Statement text is capped at
  300 chars so pasting help/docs that start with `!rescind …` can't
  execute accidentally. To *update* a fact: `!note` the new wording,
  then `!rescind delete <old wording>` (newer `facts.md` lines
  supersede older conflicting ones in context, but deleting the old
  line is cleanest). Notes stay in the single
  append-only `story/facts.md` by design (one loader header,
  precise line-level rescind/delete); file uploads stay separate.
- **Attachments** — files attached to a message in a listen channel
  (passive or `@mention`-triggered), in a `!note` message, or in a DM
  to the bot are saved into the vault automatically (10 MB cap per
  file): `.md`/`.markdown`/`.txt` uploads land in `/vault/story/`
  (prefixed with the channel ID) and are picked up as canon on the
  bot's next message — no restart and no manual upload needed. All
  other files (images, PDFs, …) land in `/vault/attachments/` with a
  timestamped name, and the vault log entry for that message records
  `Attachments: story/…, attachments/…` so the bot knows what arrived.
  Attachments outside listen channels/DMs are not saved.
- **Daily distillation** — CronJob `llmcord-vault-summarizer` (04:00)
  sends only *new* log text since its last run to a cheap model
  (OpenRouter `gpt-4o-mini`, pennies/month at RP volume) and appends
  durable facts to `/vault/story/a-distilled-lore.md`. Human files
  named `00-*.md` are canon and win conflicts; the distilled file is
  auto-generated and can err — spot-check it occasionally.
  Manual run: `kubectl -n llmcord create job --from=cronjob/llmcord-vault-summarizer run-now`,
  or the Discord **`/push`** slash command (in the listen channel or a
  DM): it creates a `vault-push-*` Job from the same CronJob template
  via the Kubernetes API using the bot pod's scoped ServiceAccount
  (Role `llmcord-push`: get the CronJob, create/get/list Jobs in the
  `llmcord` namespace only; egress to the three API servers on 6443 in
  `apps/network-policies/llmcord.yaml`), polls it while deferring the
  interaction, and replies with the outcome — new lore distilled, no
  new facts, already running, or failed (with the `kubectl logs` hint).
  A 60 s in-bot cooldown and an active-job check prevent duplicates.
- **Authored canon** — drop your own `.md` files into `/vault/story/`
  any time (edit over NFS at the PVC path shown by
  `kubectl -n llmcord get pv`); the bot reloads them per message.
- **Custom emojis & stickers** — the bot inventories the server's
  custom emojis/stickers (gateway cache, logged at startup) and lists
  them in its prompt, so the GM can use them: replies written with
  `:name:` shortcodes (or `[[emoji:name]]`) are rewritten to real
  `<:name:id>` markup before sending, and a `[[sticker:Exact Name]]`
  token in a reply is stripped and sent as a follow-up sticker message
  (max 3/reply; failures are logged and never break the text reply).
  Users can also drive this directly in a listen channel or DM:
  `!emojis` / `!stickers` list what's available, `!emoji <name>` sends
  that emoji, `!sticker <name>` sends that sticker. Only assets from
  guilds the bot is a member of are usable.

- **`/log` viewer** — slash command (listen channel or DM) showing
  *exactly* the log bytes still pending distillation: the portion of
  each `/vault/logs/*.md` file past the summarizer's recorded offset
  in `/vault/.summarize-state.json`. The reply is **public** (everyone
  in the channel sees it and can page through it with **◀ Prev /
  Next ▶**, 5-minute view timeout). In a guild channel it scopes to
  that chat; in a DM it shows all chats. **⬆ Push to vault** (same
  summarizer job as `/push`, then refreshes) and **🗑 Clear pending**
  (discards only the pending suffix — truncate to the distilled
  offset or delete the file if nothing was distilled yet; distilled
  history kept; **Discord server messages are never deleted**) are
  **moderators only**: bot admins (`permissions.users.admin_ids`),
  role `1582112392337297499` (`mod_role_ids` in `config.yaml`, or
  hot-reloaded `/vault/mod-roles.txt`), Administrator-permission
  roles, mod-named roles, or DM conversations. Non-mods clicking
  Push/Clear get an ephemeral denial; navigation stays open to all.

Files live on the `llmcord-vault` PVC (NFS, covered by the Restic media
backup). Nothing here exposes a new service: logging is outbound-only
Discord Gateway traffic the bot already receives.
