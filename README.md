# tgbot

Single-binary, LLM-friendly CLI for the [Telegram Bot API](https://core.telegram.org/bots/api).

Every subcommand maps 1:1 to a Bot API method. Output is always JSON on stdout. Parameter names, types, and help text come from an embedded schema, so `--help` is a reliable source of truth for any LLM (or human) driving the tool.

## Install

```sh
git clone <this-repo> && cd tgbot-go
go build -o tgbot .
```

Requires Go 1.20+. The binary has no runtime dependencies.

## Auth

Set the token once via env var, or pass `--token` per call:

```sh
export TELEGRAM_BOT_TOKEN=123456:ABC-DEF...
```

## Quickstart

```sh
tgbot get-me
tgbot send-message --chat-id 123456 --text "hello from tgbot"
tgbot get-updates --limit 10 --timeout 30
```

## Discovery (LLM-friendly)

```sh
tgbot --help                  # list every method
tgbot send-message --help     # per-method params, types, required/optional
tgbot methods                 # full schema as JSON (machine-readable)
```

`tgbot methods` emits the embedded schema verbatim — use it to let an agent enumerate capabilities programmatically.

## Parameter conventions

- **Naming.** Bot API `snake_case` becomes CLI `--kebab-case`. `chat_id` → `--chat-id`.
- **Types.** Each flag is typed. Invalid input fails before the network call:
  - `integer`, `float`, `boolean` — parsed strictly.
  - `string` — passed through.
  - `array`, `object` — pass a raw JSON string.
  - `file` — either a Telegram `file_id`, an HTTPS URL, or `@/local/path` to upload.
- **Required.** Missing a required flag fails with `missing required --foo (<type>)`.

### Examples

Inline keyboard:
```sh
tgbot send-message \
  --chat-id 123 \
  --text "Pick one:" \
  --reply-markup '{"inline_keyboard":[[{"text":"OK","callback_data":"ok"}]]}'
```

Upload a local photo:
```sh
tgbot send-photo --chat-id 123 --photo @./cat.jpg --caption "meow"
```

Reply to a message:
```sh
tgbot send-message \
  --chat-id 123 \
  --text "re:" \
  --reply-parameters '{"message_id":42}'
```

Long-polling:
```sh
tgbot get-updates --offset 0 --timeout 25 --allowed-updates '["message","callback_query"]'
```

## Output

Stdout is JSON from the Bot API (`{"ok":true,"result":...}` or `{"ok":false,"error_code":...,"description":"..."}`), pretty-printed by default. Disable with `--pretty=false`.

Errors before the network call (missing token, bad flag type, missing required param) go to **stderr** with a non-zero exit.

## Exit codes

| Code | Meaning                                              |
|------|------------------------------------------------------|
| 0    | HTTP 2xx and `ok: true`                              |
| 1    | Local error (bad flags, no token, transport error)   |
| 2    | API returned non-2xx or `ok: false`                  |

The API's JSON response is always printed to stdout, regardless of exit code, so an agent can parse `description` / `error_code` on failure.

## Global flags

| Flag           | Default                         | Purpose                          |
|----------------|---------------------------------|----------------------------------|
| `--token`      | `$TELEGRAM_BOT_TOKEN`           | Bot token.                       |
| `--base-url`   | `https://api.telegram.org`      | For self-hosted Bot API servers. |
| `--pretty`     | `true`                          | Pretty-print JSON output.        |

## Supported methods

35 curated methods covering messaging, media, chat management, callbacks, webhooks, and bot profile. Run `tgbot --help` for the current list, or `tgbot methods` for the full schema.

To add a method, append an entry to `internal/schema/bot-api.json` and rebuild — no Go code changes required.

## Project layout

```
.
├── main.go                         entry point
├── internal/
│   ├── cli/cli.go                  cobra root + per-method command builder
│   ├── client/client.go            HTTP client (JSON + multipart)
│   └── schema/
│       ├── schema.go               loader for the embedded schema
│       └── bot-api.json            curated Bot API schema (embedded)
└── go.mod
```
