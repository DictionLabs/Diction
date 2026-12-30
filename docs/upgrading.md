# Upgrading

```bash
docker compose pull && docker compose up -d
```

Containers are recreated; the named volumes (`gateway-data` with the pairing key, `whisper-models`
with downloaded weights) are kept, so phones stay paired and models are not downloaded again.

Every gateway release is also published under its version tag. To pin one, or roll back after a
bad upgrade, replace `latest` with a tag from the
[releases page](https://github.com/DictionLabs/Diction/releases), e.g.
`image: dictionlabs/gateway:v14.1`, and run `docker compose up -d`.

## December 2026: Parakeet image fix

The `dictionlabs/parakeet:latest-int8` image before 2026-12-30 could leave out whole stretches of clear speech and
misheard more words, mostly in languages other than English. If you run the default Parakeet setup, you are affected.
Whisper setups are not. Update with:

```bash
docker compose pull && docker compose up -d
```

With the `docker-compose.yml` from this repository, add the profile to both commands:
`docker compose --profile parakeet pull && docker compose --profile parakeet up -d`.

Recordings over about 6 and a half minutes failed before. They work now, and memory stays at about 2.5 GB however long
the recording is. To go back, set the Parakeet image to `dictionlabs/parakeet:rollback-2026-11-07-int8` and start it
again. To stay on exactly this version, use `dictionlabs/parakeet:2026-12-30-int8`.

Known limit of both images: with loud background noise, the model can slip into English in the middle of a recording in
another language. It showed up mostly in Spanish.

## Moving off the old image name

> **`ghcr.io/omachala/diction-gateway` is retired as of v13.0 (2026-09-11).** Images already
> published there stay pullable and are not going anywhere, but **no new versions will land on it** -
> that ref is frozen at v12.0. If you are pulling it, switch to `dictionlabs/gateway` to keep
> receiving updates:
>
> ```diff
> -    image: ghcr.io/omachala/diction-gateway:latest
> +    image: dictionlabs/gateway:latest
> ```
>
> Images are published under [Diction Labs](https://github.com/DictionLabs) on Docker Hub
> (`dictionlabs/gateway`, canonical) and GHCR (`ghcr.io/dictionlabs/gateway`).
