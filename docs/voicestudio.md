# Use VoiceStudio as Your Speech Server

Tap the mic in any iPhone app and your [VoiceStudio](https://github.com/debpalash/VoiceStudio) server turns what you said into text at your cursor. The Diction gateway sits in between: it takes the audio from your phone and passes it to VoiceStudio.

VoiceStudio has an iPhone app of its own, and you can dictate inside it. Diction adds a keyboard, so the text goes straight into Messages, Mail or Slack.

> **Don't use VoiceStudio?** Take the [normal Diction setup](../README.md#set-up-your-own-server) instead. It is a 0.8 GB download against 6 GB for the VoiceStudio image.

Diction and VoiceStudio are separate projects. The VoiceStudio team did not make or endorse this guide.

## Pick your route

| You have | Start at |
|---|---|
| VoiceStudio already running in Docker | [Route A](#route-a---voicestudio-already-runs) |
| Nothing yet, and an NVIDIA GPU | [Route B](#route-b---start-from-zero-nvidia-gpu) |
| Nothing yet, and no NVIDIA GPU | [Route C](#route-c---start-from-zero-cpu-only) |

You need Linux with Docker and Compose, [Diction](https://apps.apple.com/app/id6759807364) on your iPhone, and for a GPU the [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html). For a new install, keep about 30 GB of disk free.

Paste the blocks in order. They share one terminal: if you open a new one, go back to the folder and run `source .env`.

## Route A - VoiceStudio already runs

Find the container:

```bash
VOICESTUDIO=$(docker ps --format '{{.Names}} {{.Image}}' | grep -iE 'voicestudio|omnivoice' | head -n 1 | cut -d' ' -f1)
echo "Found: $VOICESTUDIO"
```

Make the folder and the settings. The key is read from your container:

```bash
mkdir diction-voicestudio
cd diction-voicestudio
cat > .env <<EOF
SERVER_IP=$(ip route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
GATEWAY_PORT=8080
SPEECH_MODEL=whisper-1
VOICESTUDIO=$VOICESTUDIO
OMNIVOICE_API_KEY=$(docker exec "$VOICESTUDIO" printenv OMNIVOICE_API_KEY)
EOF
chmod 600 .env
source .env
echo "Key length: ${#OMNIVOICE_API_KEY}"
echo "Your phone will use http://$SERVER_IP:$GATEWAY_PORT"
```

A key length of 0 means your container runs without a key. Set one first, as in [VoiceStudio's Docker guide](https://github.com/debpalash/VoiceStudio/blob/main/docs/install/docker.md).

**Only without an NVIDIA GPU**, switch to the CPU model:

```bash
sed -i 's/^SPEECH_MODEL=.*/SPEECH_MODEL=parakeet/' .env
source .env
```

Start the gateway on a network it shares with VoiceStudio:

```bash
docker network create diction
docker network connect diction "$VOICESTUDIO"
cat > docker-compose.yml <<'EOF'
services:
  gateway:
    image: dictionlabs/gateway:latest
    restart: unless-stopped
    ports:
      - "${GATEWAY_PORT}:8080"
    environment:
      CUSTOM_BACKEND_URL: http://${VOICESTUDIO}:3900
      CUSTOM_BACKEND_MODEL: ${SPEECH_MODEL}
      CUSTOM_BACKEND_AUTH: "Bearer ${OMNIVOICE_API_KEY:?missing in .env}"
      DICTION_GATEWAY_AUTH: required
      PUBLIC_URL: http://${SERVER_IP}:${GATEWAY_PORT}
    volumes:
      - gateway-data:/data
    networks:
      - diction

volumes:
  gateway-data:

networks:
  diction:
    external: true
EOF
docker compose up -d --wait
```

Next: [install the speech model](#install-the-speech-model).

If you recreate the VoiceStudio container later, for example to update it, connect it again with `docker network connect diction "$VOICESTUDIO"`.

## Route B - Start from zero, NVIDIA GPU

```bash
mkdir diction-voicestudio
cd diction-voicestudio
cat > .env <<EOF
SERVER_IP=$(ip route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
GATEWAY_PORT=8080
SPEECH_MODEL=whisper-1
IDLE_SECONDS=900
OMNIVOICE_API_KEY=$(openssl rand -hex 32)
EOF
chmod 600 .env
source .env
echo "Your phone will use http://$SERVER_IP:$GATEWAY_PORT"
```

```bash
cat > docker-compose.yml <<'EOF'
services:
  voicestudio:
    image: ghcr.io/debpalash/voicestudio:stable
    restart: unless-stopped
    ports:
      - "127.0.0.1:3900:3900"
    environment:
      OMNIVOICE_API_KEY: ${OMNIVOICE_API_KEY:?missing in .env}
      OMNIVOICE_DATA_DIR: /app/omnivoice_data
      OMNIVOICE_IDLE_TIMEOUT: ${IDLE_SECONDS}
      # Download models only from Hugging Face
      OMNIVOICE_HF_ENDPOINT_MODE: manual
    volumes:
      - voicestudio-data:/app/omnivoice_data
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]

  gateway:
    image: dictionlabs/gateway:latest
    restart: unless-stopped
    ports:
      - "${GATEWAY_PORT}:8080"
    environment:
      CUSTOM_BACKEND_URL: http://voicestudio:3900
      CUSTOM_BACKEND_MODEL: ${SPEECH_MODEL}
      CUSTOM_BACKEND_AUTH: "Bearer ${OMNIVOICE_API_KEY}"
      DICTION_GATEWAY_AUTH: required
      PUBLIC_URL: http://${SERVER_IP}:${GATEWAY_PORT}
    volumes:
      - gateway-data:/data

volumes:
  voicestudio-data:
  gateway-data:
EOF
docker compose config --quiet && echo "compose file OK"
```

```bash
docker compose up -d --wait
```

Both containers should end up `Healthy`. Next: [install the speech model](#install-the-speech-model).

## Route C - Start from zero, CPU only

```bash
mkdir diction-voicestudio
cd diction-voicestudio
cat > .env <<EOF
SERVER_IP=$(ip route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
GATEWAY_PORT=8080
SPEECH_MODEL=whisper-1
IDLE_SECONDS=900
OMNIVOICE_API_KEY=$(openssl rand -hex 32)
EOF
chmod 600 .env
source .env
echo "Your phone will use http://$SERVER_IP:$GATEWAY_PORT"
```

```bash
sed -i 's/^SPEECH_MODEL=.*/SPEECH_MODEL=parakeet/' .env
source .env
cat > docker-compose.yml <<'EOF'
services:
  voicestudio:
    image: ghcr.io/debpalash/voicestudio:stable
    restart: unless-stopped
    ports:
      - "127.0.0.1:3900:3900"
    environment:
      OMNIVOICE_API_KEY: ${OMNIVOICE_API_KEY:?missing in .env}
      OMNIVOICE_DATA_DIR: /app/omnivoice_data
      OMNIVOICE_IDLE_TIMEOUT: ${IDLE_SECONDS}
      # Download models only from Hugging Face
      OMNIVOICE_HF_ENDPOINT_MODE: manual
    volumes:
      - voicestudio-data:/app/omnivoice_data

  gateway:
    image: dictionlabs/gateway:latest
    restart: unless-stopped
    ports:
      - "${GATEWAY_PORT}:8080"
    environment:
      CUSTOM_BACKEND_URL: http://voicestudio:3900
      CUSTOM_BACKEND_MODEL: ${SPEECH_MODEL}
      CUSTOM_BACKEND_AUTH: "Bearer ${OMNIVOICE_API_KEY}"
      DICTION_GATEWAY_AUTH: required
      PUBLIC_URL: http://${SERVER_IP}:${GATEWAY_PORT}
    volumes:
      - gateway-data:/data

volumes:
  voicestudio-data:
  gateway-data:
EOF
docker compose up -d --wait
```

Both containers should end up `Healthy`. Next: [install the speech model](#install-the-speech-model), the CPU part.

## Install the speech model

A new VoiceStudio has no speech model, and every dictation fails until you install one.

### NVIDIA GPU: Whisper large-v3 Turbo

```bash
curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"repo_id":"deepdml/faster-whisper-large-v3-turbo-ct2"}' \
  http://127.0.0.1:3900/models/install; echo
```

```bash
while curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  http://127.0.0.1:3900/models/install/status | grep -q '"downloading"'
do echo "still downloading"; sleep 5; done
curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  http://127.0.0.1:3900/models/install/status; echo
```

Done when it prints `{"jobs":[]}`. `whisper-1` in the settings means "whichever speech engine is active in VoiceStudio". If you switched engines before, dictation uses that one.

### CPU only: Parakeet

```bash
REPO=csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8
curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"repo_id\":\"$REPO\"}" \
  http://127.0.0.1:3900/models/install; echo
while curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  http://127.0.0.1:3900/models/install/status | grep -q '"downloading"'
do echo "still downloading"; sleep 5; done
curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  http://127.0.0.1:3900/models/install/status; echo
```

VoiceStudio wants you to accept this model's license, or every request fails with `403`. This shows what it knows about it:

```bash
curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  "http://127.0.0.1:3900/models/licenses/details/$REPO" | tee license.json; echo
```

This accepts it:

```bash
FINGERPRINT=$(grep -o '"fingerprint":"[^"]*"' license.json | head -n 1 | cut -d'"' -f4)
curl -s -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  -H "Content-Type: application/json" \
  -d "{\"repo_id\":\"$REPO\",\"fingerprint\":\"$FINGERPRINT\",\"accepted\":true}" \
  http://127.0.0.1:3900/models/licenses/accept; echo
```

Parakeet covers 25 European languages. It can skip speech in long recordings, so try a long dictation of yours before you rely on it for those. Whisper Turbo on a CPU took about 7 seconds per clip in our test, too slow for dictation.

## Test it from the terminal

```bash
curl -sfL -o test.wav https://raw.githubusercontent.com/ggml-org/whisper.cpp/v1.7.4/samples/jfk.wav
KEY=$(docker compose exec -T gateway gateway auth </dev/null | grep -o 'dk_[A-Za-z0-9_-]*')
curl -s -H "Authorization: Bearer $KEY" -F file=@test.wav \
  -w '\nHTTP %{http_code} in %{time_total} seconds\n' \
  "http://localhost:$GATEWAY_PORT/v1/audio/transcriptions"
```

You should get the sentence back, with `HTTP 200`. The first request loads the model and is slower. The gateway lists the speech model as available even when VoiceStudio is stopped or the key is wrong, so trust this test and not the status.

| What you see | What to do |
|---|---|
| `409`, `asr_model_missing` | No speech model yet. [Install one](#install-the-speech-model) |
| `403`, `model_licence_required` | Accept the Parakeet license above |
| `401`, `API key required` | The key in `.env` is not VoiceStudio's key. Fix it, then `docker compose up -d` |
| `401` with a pairing hint | `KEY` is empty or wrong. Run the whole block again |
| `502` | VoiceStudio is stopped, or not on the same Docker network |

On Linux, `http://host.docker.internal:3900` does not reach a VoiceStudio published on `127.0.0.1`. That is why both containers share a network here.

## Pair your iPhone

This prints an address. Open it in Safari on the phone. It should show `"status":"ok"`. If it doesn't load, check that the phone is on the same network and that no firewall blocks the port.

```bash
echo "http://$SERVER_IP:$GATEWAY_PORT/health"
```

Then print the QR code:

```bash
docker compose exec gateway gateway auth
```

In Diction, open **Mode**, choose **Self-Hosted**, tap **Scan to Pair**, scan the code and tap **Pair**. Open any app, switch to the Diction keyboard, tap the mic and talk.

## Good to know

- **Slow after a break.** VoiceStudio unloads its models after 15 idle minutes, and the next dictation takes a few seconds longer. In Routes B and C, set `IDLE_SECONDS=28800` in `.env` and run `docker compose up -d` to keep them for 8 hours. In Route A, set `OMNIVOICE_IDLE_TIMEOUT` where you start VoiceStudio.
- **Where models come from.** `OMNIVOICE_HF_ENDPOINT_MODE: manual` keeps downloads on Hugging Face. Without it, VoiceStudio can switch to a community mirror, hf-mirror.com, which helps on networks where Hugging Face is blocked. In Route A, set it where you start VoiceStudio if you want the same.
- **Port 8080 taken?** Change `GATEWAY_PORT` in `.env`, run `source .env`, then `docker compose up -d`.
- **Away from home:** use your Tailscale address as `SERVER_IP`. It also encrypts the audio on the way, which plain `http` on your Wi-Fi does not. More in [Use your server away from home, safely](remote-access.md).
- **My Words** work as hints with Whisper Turbo. Parakeet ignores them.
- **AI cleanup needs a separate model.** VoiceStudio does the speech part. To remove filler words, edit by voice or use Polish and AI chat, connect an LLM such as Ollama: [AI cleanup](ai-cleanup.md).
- **Graphics memory:** Whisper Turbo used about 1.8 GB. Dictating while VoiceStudio generates speech on the same card was not tested.

## What was tested

On 2026-12-29, with VoiceStudio 0.6.3 and Diction gateway v18.0 on Ubuntu 24.04: every route above, pasted as printed, on a Quadro RTX 5000 and on a Core i9-7900X. Also dictation from the Diction keyboard on an iPhone over Tailscale, up to 29 seconds, with Whisper Turbo on the GPU.

Not tested: dictating for minutes at a time on the phone, the VoiceStudio desktop app, AMD graphics cards and ARM machines. Both projects change quickly. Something off? Open a [GitHub issue](https://github.com/DictionLabs/Diction/issues).
