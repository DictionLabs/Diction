# AI Chat and Polish with your own model

Two AI features in the Diction keyboard run on your own server, with the model you choose:

- **Polish.** One tap fixes the spelling, grammar and punctuation of text you typed, and leaves your wording alone. It works on the text you selected, or on the text around the cursor when nothing is selected. Undo puts your original back.
- **AI chat.** Select some text (or share text or a screenshot to Diction), then say or type what you want: "make it friendlier", "answer this in two lines", "translate to German". **Replace** puts the answer back into the app you're typing in.

On your own server both are free: no subscription, no account, no limits beyond your model.

## What you need

1. **A gateway with an AI model.** Set `LLM_BASE_URL` and `LLM_MODEL` (Ollama, OpenAI, Groq, vLLM, llama.cpp, LM Studio or any OpenAI-compatible server). This is the same setup as [AI cleanup](ai-cleanup.md); if cleanup already works, Polish and AI chat work too.
2. **Gateway v17.0 or newer** (`dictionlabs/gateway:v17.0`). AI chat arrived in v16.1, Polish's own prompt in v17.0.
3. **A paired phone.** Like every text route, both answer only to [paired phones](pairing.md), unless you set `TEXT_ROUTES_OPEN=true` (only do that on a private network).
4. **On the phone:** Diction 17 or newer, **Mode → Self-Hosted** pointing at your gateway, and **Full Access** on for the Diction keyboard (without it the keyboard cannot reach the network).

That's all. The app asks your gateway what it offers (`GET /v1/models`, the `capabilities` object) and shows Polish and AI chat when the gateway says `text_polish` and `chat` are available. It checks again when you open Writing Tools in the app, and on the first dictation after an hour, so a change on the server shows up within the hour.

## Minimal setup: one model for everything

With nothing else set, AI chat uses the same model as cleanup and Polish:

```yaml
  gateway:
    image: dictionlabs/gateway:latest
    environment:
      LLM_BASE_URL: "http://ollama:11434/v1"
      LLM_MODEL: "qwen3:8b"
      # LLM_API_KEY: "${LLM_API_KEY}"     # only for hosted providers
```

## A different model for chat

Chat is a conversation, so it benefits from a bigger model than cleanup, which only tidies sentences. Point chat at its own model with `CHAT_BASE_URL` and `CHAT_MODEL` (both required once `CHAT_BASE_URL` is set; chat then ignores the `LLM_*` settings):

```yaml
  gateway:
    environment:
      LLM_BASE_URL: "http://ollama:11434/v1"   # cleanup + Polish: small and fast
      LLM_MODEL: "qwen3:8b"
      CHAT_BASE_URL: "http://ollama:11434/v1"  # chat: bigger
      CHAT_MODEL: "qwen3:32b"
      # CHAT_API_KEY: "${CHAT_API_KEY}"        # only if the provider needs one
```

**Claude instead of an OpenAI-compatible server:**

```yaml
      CHAT_PROVIDER: "anthropic"
      CHAT_API_KEY: "${ANTHROPIC_API_KEY}"     # or set ANTHROPIC_API_KEY itself
      # CHAT_MODEL defaults to claude-haiku-5-5, CHAT_EFFORT to low
```

**Chat off, cleanup and Polish on:** `CHAT_PROVIDER: "off"`.

## Polish settings

Polish uses the `LLM_*` model. Its system prompt is built in (printed in [`AGENTS.md`](../AGENTS.md)); replace it with `LLM_PROMPT_POLISH` (a string, or a file path starting with `/` mounted into the container). The gateway rejects an answer that is empty, far longer than your text, cut to under half of it, or that pulled in text from around the cursor; your text then stays as it was.

In the app you can also tell Polish what to do (**What Polish should do**), and choose it per app.

## Chat settings

| Variable | Default | What it does |
|---|---|---|
| `CHAT_PROVIDER` | (empty) | `openai` (any OpenAI-compatible server), `anthropic` or `off`. Empty: `openai` when `CHAT_BASE_URL` is set, else the `LLM_*` model when it is set, else chat is off. |
| `CHAT_BASE_URL` | (empty) | `openai`: the URL before `/chat/completions`, e.g. `http://ollama:11434/v1`. `anthropic`: optional API URL override. |
| `CHAT_MODEL` | `claude-haiku-5-5` for `anthropic` | Model id. Required for `openai`. |
| `CHAT_API_KEY` | (empty) | Provider key. `anthropic` falls back to `ANTHROPIC_API_KEY`; local servers need none. |
| `CHAT_EFFORT` | `low` for `anthropic` | Anthropic effort, or OpenAI-compatible `reasoning_effort` (sent only when set). |
| `DICTION_CHAT_SCOPE` | `open` | `open`: the assistant answers anything. `keyboard`: it steers off-topic requests back to the shared text or to writing. |
| `DICTION_CHAT_MAX_OUTPUT_TOKENS` | `2048` | Longest answer (reasoning tokens count against it). |
| `DICTION_CHAT_TIMEOUT_MS` | `60000` | How long one answer may take. Raise it for a slow local model. |
| `DICTION_CHAT_MAX_CONTEXT_CHARS` | `16000` | Longest shared text; longer text is shortened. |
| `DICTION_CHAT_MAX_TURNS` / `_MAX_MESSAGE_CHARS` / `_MAX_TOTAL_CHARS` | `12` / `4000` / `24000` | Request limits; larger requests get `413`. |
| `DICTION_CHAT_COMPACT_TOKENS` / `_COMPACT_MESSAGES` / `_KEEP_MESSAGES` | `12000` / `24` / `6` | Long chats: past these sizes older messages are summarised and the newest N kept. Lower the token trigger for a model with a small context window; `0` turns a trigger off. |

Every limit and the wire format are in [`AGENTS.md`](../AGENTS.md).

**What the model receives.** Chat sends the text you shared or selected and the messages of that conversation (older ones as a summary once a chat gets long). Polish sends the text it fixes, a little of the text around it so the model knows where it sits, and your Polish instruction when you set one.

## Check that it works

The startup log says what chat will use:

```bash
docker logs diction-gateway 2>&1 | grep 'chat:'
# chat: provider=openai scope=open limits ctx=16000 turns=12 out=2048 ...   <- on
# chat: off (no CHAT_PROVIDER and no LLM configured)                         <- no model set
# chat: disabled: CHAT_PROVIDER=openai needs CHAT_BASE_URL and CHAT_MODEL    <- a setting is missing
```

Ask the gateway what it offers. `llm` must be `true`. From an unpaired machine `chat` and `text_polish` read `false` unless `TEXT_ROUTES_OPEN=true`; the paired phone gets `true`:

```bash
curl -s http://localhost:8080/v1/models | python3 -m json.tool | grep -E '"(llm|chat|text_polish)"'
```

## If it doesn't show up on the phone

- **No Polish or AI chat button:** check both are switched on in the app's keyboard settings, and that Full Access is on.
- **AI chat shows a message instead of opening:** the gateway is not advertising `chat`. Check the `chat:` log line above, that the image is v16.1 or newer, and that the phone is paired. Then open Writing Tools in the app so it asks the server again.
- **Answers are slow or time out:** raise `DICTION_CHAT_TIMEOUT_MS`, or give chat a faster model with `CHAT_MODEL`.
- **Polish leaves the text unchanged:** the model's answer was rejected (empty, or changed too much). Small models under 7B often rewrite instead of fixing; try a bigger one.
