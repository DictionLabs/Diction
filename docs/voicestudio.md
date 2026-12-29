# Use VoiceStudio as Your Speech Server

<p align="center"><img src="https://diction.one/blog/voicestudio/demo.gif" width="260" alt="Dictating into Notes on an iPhone with the Diction keyboard; the text comes from a VoiceStudio server"></p>

<p align="center"><em>The text lands about a second after the check mark. VoiceStudio did the speech recognition. Diction Cloud AI then tidied the text, which is optional.</em></p>

Tap the mic in any iPhone app and your [VoiceStudio](https://github.com/debpalash/VoiceStudio) server turns what you said into text at your cursor. The Diction gateway in this repo sits in between: it takes the audio from your phone and passes it to VoiceStudio. The iPhone app is available [on the App Store](https://apps.apple.com/app/id6759807364), and it's free to use with your own server.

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

Go in order, in one terminal. If you open a new one, or change `.env`, go to the folder and run `source .env`.

## Route A - VoiceStudio already runs

Find the container. Look at the image column for `ghcr.io/debpalash/voicestudio` or `palashdeb/omnivoice-studio`. The name in that row is the one you need.

```bash
docker ps --format 'table {{.Names}}\t{{.Image}}'
```

Make a folder:

```bash
mkdir -p ~/diction-voicestudio
cd ~/diction-voicestudio
```

Print the key your VoiceStudio uses, with your container's name in place of `omnivoice`:

```bash
docker exec omnivoice printenv OMNIVOICE_API_KEY
```

If it prints nothing, your container runs without a key. Set one first, as in [VoiceStudio's Docker guide](https://github.com/debpalash/VoiceStudio/blob/main/docs/install/docker.md).

Find your server's address. It is the one after `src`:

```bash
ip route get 1.1.1.1
```

Create a file called `.env` with this in it. Use your address, your container's name and its key:

```
SERVER_IP=192.168.1.42
GATEWAY_PORT=8080
VOICESTUDIO=omnivoice
OMNIVOICE_API_KEY=paste-the-key-here
```

```bash
chmod 600 .env
source .env
echo "Your phone will use http://$SERVER_IP:$GATEWAY_PORT"
```

Put VoiceStudio on a Docker network that the gateway can join. If you have done this before, Docker says it already exists, which is fine.

```bash
docker network create diction
docker network connect diction $VOICESTUDIO
```

Create a file called `docker-compose.yml` with this in it. **Without an NVIDIA GPU**, change `whisper-1` to `parakeet`.

```yaml
services:
  gateway:
    image: dictionlabs/gateway:latest
    restart: unless-stopped
    ports:
      - "${GATEWAY_PORT}:8080"
    environment:
      CUSTOM_BACKEND_URL: http://${VOICESTUDIO}:3900
      CUSTOM_BACKEND_MODEL: whisper-1
      CUSTOM_BACKEND_AUTH: Bearer ${OMNIVOICE_API_KEY}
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
```

```bash
docker compose up -d --wait
```

The gateway should end up `Healthy`. Next: [install the speech model](#install-the-speech-model). Those commands expect VoiceStudio at `127.0.0.1:3900`, its usual address. If yours is published on another port, change 3900 there, but not in the compose file.

If you recreate the VoiceStudio container later, for example to update it, connect it again with `docker network connect diction $VOICESTUDIO`.

## Route B - Start from zero, NVIDIA GPU

Do [make the settings](#make-the-settings) first. Then create a file called `docker-compose.yml` with this in it:

```yaml
services:
  voicestudio:
    image: ghcr.io/debpalash/voicestudio:stable
    restart: unless-stopped
    ports:
      - "127.0.0.1:3900:3900"
    environment:
      OMNIVOICE_API_KEY: ${OMNIVOICE_API_KEY}
      OMNIVOICE_DATA_DIR: /app/omnivoice_data
      # Unload the speech model after 15 idle minutes
      OMNIVOICE_IDLE_TIMEOUT: 900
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
      CUSTOM_BACKEND_MODEL: whisper-1
      CUSTOM_BACKEND_AUTH: Bearer ${OMNIVOICE_API_KEY}
      DICTION_GATEWAY_AUTH: required
      PUBLIC_URL: http://${SERVER_IP}:${GATEWAY_PORT}
    volumes:
      - gateway-data:/data

volumes:
  voicestudio-data:
  gateway-data:
```

```bash
docker compose up -d --wait
```

Both containers should end up `Healthy`. Next: [install the speech model](#install-the-speech-model).

## Route C - Start from zero, CPU only

Do [make the settings](#make-the-settings) first. Then create a file called `docker-compose.yml` with this in it:

```yaml
services:
  voicestudio:
    image: ghcr.io/debpalash/voicestudio:stable
    restart: unless-stopped
    ports:
      - "127.0.0.1:3900:3900"
    environment:
      OMNIVOICE_API_KEY: ${OMNIVOICE_API_KEY}
      OMNIVOICE_DATA_DIR: /app/omnivoice_data
      # Unload the speech model after 15 idle minutes
      OMNIVOICE_IDLE_TIMEOUT: 900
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
      CUSTOM_BACKEND_MODEL: parakeet
      CUSTOM_BACKEND_AUTH: Bearer ${OMNIVOICE_API_KEY}
      DICTION_GATEWAY_AUTH: required
      PUBLIC_URL: http://${SERVER_IP}:${GATEWAY_PORT}
    volumes:
      - gateway-data:/data

volumes:
  voicestudio-data:
  gateway-data:
```

```bash
docker compose up -d --wait
```

Both containers should end up `Healthy`. Next: [install the speech model](#install-the-speech-model), the CPU part.

## Make the settings

For Routes B and C. Make a folder:

```bash
mkdir -p ~/diction-voicestudio
cd ~/diction-voicestudio
```

Find your server's address. It is the one after `src`:

```bash
ip route get 1.1.1.1
```

Make a random key for VoiceStudio:

```bash
openssl rand -hex 32
```

Create a file called `.env` with this in it. Use your address and your key:

```
SERVER_IP=192.168.1.42
GATEWAY_PORT=8080
OMNIVOICE_API_KEY=paste-the-key-here
```

```bash
chmod 600 .env
source .env
echo "Your phone will use http://$SERVER_IP:$GATEWAY_PORT"
```

Now go back to [Route B](#route-b---start-from-zero-nvidia-gpu) or [Route C](#route-c---start-from-zero-cpu-only).

## Install the speech model

A new VoiceStudio has no speech model, and every dictation fails until you install one.

### NVIDIA GPU: Whisper large-v3 Turbo

```bash
curl -s http://127.0.0.1:3900/models/install \
  -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"repo_id":"deepdml/faster-whisper-large-v3-turbo-ct2"}'
```

This shows how far the download is. Run it again until it prints `{"jobs":[]}`:

```bash
curl -s http://127.0.0.1:3900/models/install/status \
  -H "Authorization: Bearer $OMNIVOICE_API_KEY"
```

`whisper-1` in the compose file means "whichever speech engine is active in VoiceStudio". If you switched engines before, dictation uses that one.

### CPU only: Parakeet

```bash
curl -s http://127.0.0.1:3900/models/install \
  -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"repo_id":"csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8"}'
```

Run this until it prints `{"jobs":[]}`:

```bash
curl -s http://127.0.0.1:3900/models/install/status \
  -H "Authorization: Bearer $OMNIVOICE_API_KEY"
```

VoiceStudio wants you to accept this model's license, or every request fails with `403`. This shows what it knows about it. It prints a long block of JSON, which is expected:

```bash
curl -s http://127.0.0.1:3900/models/licenses/details/csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8 \
  -H "Authorization: Bearer $OMNIVOICE_API_KEY" -o license.json
cat license.json
```

To accept it, you need one value from that:

```bash
grep -o '"fingerprint":"[^"]*"' license.json
```

Put the long value after `"fingerprint":` into this command, where it says `paste-the-fingerprint-here`:

```bash
curl -s http://127.0.0.1:3900/models/licenses/accept \
  -H "Authorization: Bearer $OMNIVOICE_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"repo_id":"csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8","fingerprint":"paste-the-fingerprint-here","accepted":true}'
```

You should see `"accepted":true`.

Parakeet covers 25 European languages. It can skip speech in long recordings, so try a long dictation of yours before you rely on it for those. Whisper Turbo on a CPU took about 7 seconds per clip in our test, too slow for dictation.

## Test it from the terminal

Get a test clip:

```bash
curl -fsSL -o test.wav https://raw.githubusercontent.com/ggml-org/whisper.cpp/v1.7.4/samples/jfk.wav
```

Print the gateway's pairing link:

```bash
docker compose exec gateway gateway auth
```

In the link under the QR code, copy the part that starts with `dk_`, up to the `&`, and put it here:

```bash
KEY=paste-the-dk-key-here
```

Send the clip:

```bash
curl -s http://localhost:$GATEWAY_PORT/v1/audio/transcriptions \
  -H "Authorization: Bearer $KEY" \
  -F file=@test.wav \
  -w '\nHTTP %{http_code} in %{time_total} seconds\n'
```

You should get the sentence back, with `HTTP 200`. The first request loads the model and is slower. The gateway's `/v1/models` lists the speech model as available even when VoiceStudio is stopped or the key is wrong, so trust this test instead.

| What you see | What to do |
|---|---|
| `409`, `asr_model_missing` | The speech model is missing. Install [Whisper Turbo](#nvidia-gpu-whisper-large-v3-turbo) with a GPU, or [Parakeet](#cpu-only-parakeet) on a CPU |
| `403`, `model_licence_required` | [Accept the Parakeet license](#cpu-only-parakeet) |
| `401`, `API key required` | The key in `.env` is not VoiceStudio's key. Fix it, then `docker compose up -d --wait` |
| `401` with a pairing hint | `KEY` is empty or wrong. Copy the `dk_` key again |
| `502` | The gateway cannot reach VoiceStudio. Run `docker compose up -d --wait`. In Route A, start VoiceStudio, then `docker network connect diction $VOICESTUDIO` |
| Nothing, it hangs | In Route A, VoiceStudio's container was replaced while the gateway was running. Press Ctrl+C, then do the same as for `502` |

On Linux, `http://host.docker.internal:3900` does not reach a VoiceStudio published on `127.0.0.1`. That is why both containers share a network here.

## Pair your iPhone

Install [Diction from the App Store](https://apps.apple.com/app/id6759807364) if you haven't yet.

This prints an address. Open it in Safari on the phone. It should show `"status":"ok"`.

```bash
echo "http://$SERVER_IP:$GATEWAY_PORT/health"
```

If it doesn't load, check that the phone is on the same network, then look at the router or your provider's firewall. A ufw rule on the server normally makes no difference, because [Docker's published ports bypass ufw](https://docs.docker.com/engine/network/packet-filtering-firewalls/#docker-and-ufw).

Then print the QR code:

```bash
docker compose exec gateway gateway auth
```

In Diction, open **Mode**, choose **Self-Hosted**, tap **Scan to Pair**, scan the code and tap **Pair**. Open any app, switch to the Diction keyboard, tap the mic and talk.

## On a VPS or other public server

The gateway's port is open to the internet there, and ufw does not close it. Nobody can transcribe without a paired key, but your audio and that key travel over plain `http`. Don't leave it like that. Set `SERVER_IP` in `.env` to the server's Tailscale address (`tailscale ip -4`), and change the gateway's line under `ports:` so it listens only there:

```yaml
      - "${SERVER_IP}:${GATEWAY_PORT}:8080"
```

```bash
source .env
docker compose up -d --wait
```

After that, use `$SERVER_IP` in place of `localhost` in the test. If the gateway does not come back after a reboot, Docker may have started before Tailscale: run `docker compose up -d --wait` again. For a public address with HTTPS, see [Use your server away from home, safely](remote-access.md).

## Remove it

In a new terminal, run `cd ~/diction-voicestudio` and `source .env` first.

Routes B and C. This removes the containers, the pairing, the downloaded models and the folder with your key:

```bash
docker compose down -v
rm -r ~/diction-voicestudio
```

The images stay and take up about 18 GB. This removes them:

```bash
docker image rm dictionlabs/gateway:latest ghcr.io/debpalash/voicestudio:stable
```

Route A. This removes only what you added. Your VoiceStudio and its models stay:

```bash
docker compose down -v
docker network disconnect diction $VOICESTUDIO
docker network rm diction
rm -r ~/diction-voicestudio
docker image rm dictionlabs/gateway:latest
```

## Good to know

- **A port is taken.** `port is already allocated` and `address already in use` both mean that. For 8080, change `GATEWAY_PORT` in `.env`, run `source .env`, then `docker compose up -d --wait`. For 3900, you most likely have a VoiceStudio running already: run `docker compose down` and take [Route A](#route-a---voicestudio-already-runs).
- **Slow after a break.** VoiceStudio unloads its models after 15 idle minutes, and the next dictation takes a few seconds longer. In Routes B and C, change `OMNIVOICE_IDLE_TIMEOUT` from 900 to 28800 and run `docker compose up -d --wait` to keep them for 8 hours. In Route A, set it where you start VoiceStudio.
- **Where models come from.** `OMNIVOICE_HF_ENDPOINT_MODE: manual` keeps downloads on Hugging Face. Without it, VoiceStudio can switch to a community mirror, hf-mirror.com, which helps on networks where Hugging Face is blocked. In Route A, set it where you start VoiceStudio if you want the same.
- **Away from home:** use your Tailscale address as `SERVER_IP`. It also encrypts the audio on the way, which plain `http` on your Wi-Fi does not. More in [Use your server away from home, safely](remote-access.md).
- **My Words** work as hints with Whisper Turbo. Parakeet ignores them.
- **AI cleanup needs a separate model.** VoiceStudio does the speech part. To remove filler words, edit by voice or use Polish and AI chat, connect an LLM such as Ollama: [AI cleanup](ai-cleanup.md).
- **Graphics memory:** Whisper Turbo used about 1.8 GB. Dictating while VoiceStudio generates speech on the same card was not tested.

## What was tested

On 2026-12-29, with VoiceStudio 0.6.3 and Diction gateway v18.0 on Ubuntu 24.04: every route above, on a Quadro RTX 5000 and on a Core i9-7900X. Also dictation from the Diction keyboard on an iPhone over Tailscale, up to 29 seconds, with Whisper Turbo on the GPU.

Not tested: dictating for minutes at a time on the phone, the VoiceStudio desktop app, AMD graphics cards and ARM machines. Both projects change quickly.

## Next

- [Get Diction on the App Store](https://apps.apple.com/app/id6759807364) and dictate your next message through your own server.
- If this guide helped, star the repo. If a step fails, [open an issue](https://github.com/DictionLabs/Diction/issues).
