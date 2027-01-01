# Live Poll deployment · 9.1

## Run the packaged app on Windows

Use Command Prompt in the extracted directory containing Dockerfile. Keep Docker Desktop running with Linux containers. Stop old Go and Vite terminals with Ctrl+C. The preview only needs Node to generate two keys. Vite and Go run during the image build, and Go serves the result.

```cmd
node tools\preview.mjs
docker compose -f compose.preview.yaml config --quiet
docker compose -f compose.preview.yaml up --build -d --wait
docker compose -f compose.preview.yaml ps
```

The config command is silent on success. Avoid sharing output from config without --quiet because it can reveal secrets. Open [the preview](http://localhost:9090) using exactly that hostname. [Health](http://localhost:9090/api/health) should report ok. Use a fresh test account. Only the app port is published on loopback. This separate project uses its own Mongo volume and Redis service. Keep .env.preview private and stable. The key generator reuses an existing file. Never use these test keys on Render.

- Create a poll, refresh its share page, open the copied link directly in an InPrivate window and vote.
- Confirm My Polls updates automatically. Reload the voter page. Try editing a vote, then close the poll.
- Open /api/unknown and expect a JSON 404. Open /my-polls directly and expect the application.
- Leave both streams open for 90 seconds. Confirm that idle activity does not extend the creator session.
- If a container fails, inspect the logs locally. Remove private information before sharing errors.

```cmd
docker compose -f compose.preview.yaml logs --tail 60 app
docker compose -f compose.preview.yaml down
```

Down stops the preview and keeps the named volume. Do not add -v. The existing compose.yaml still supports the original Vite workflow on 127.0.0.1:5173 with Go on 127.0.0.1:9090.

## Later cloud setup

Use the repository root as the Render Docker build context. Choose Singapore and the Free instance. Set the health check path to /readyz. This lightweight endpoint checks initial index setup. The diagnostic /api/health checks current MongoDB and Redis connectivity. The container runs as a non-root user and writes no application data to its filesystem.

| Setting | Value |
|---|---|
| MONGODB_URI | Atlas mongodb+srv URI with a dedicated database user |
| MONGODB_DATABASE | guvi_poll |
| REDIS_URL | Upstash TCP rediss URI with TLS verification enabled |
| VOTER_SIGNING_KEY | Fresh random secret, at least 32 bytes |
| VOTER_DERIVATION_KEY | Independent random secret, at least 32 bytes |
| APP_ORIGIN | Leave unset for Render's default RENDER_EXTERNAL_URL. For a custom domain use the exact HTTPS origin without a trailing slash. |
| PORT | Hosting platform port. Image default 10000. |
| WEB_DIR | Already set to /app/web by Dockerfile |
| TRUSTED_PROXY_CIDRS | Optional comma-separated verified ingress proxy networks only. Leave unset until verified. |

Set secrets through the hosting dashboard. Do not copy preview keys or commit environment files. Keep the two voter keys stable across deployments. Leave LOCAL_PREVIEW unset. Restrict Atlas network access to required addresses. Verify the production Redis subscription with tools/pubsub before submission.

Forwarded client addresses are ignored by default. Users behind the same reverse proxy may share a login rate limit. Verify the ingress network and forwarded header behavior before changing proxy trust. Never use an all-address range. Render outbound addresses for Atlas are a separate setting.

After deployment check HTTPS cookies, login throttling, direct links, real-time votes across devices, Redis loss and recovery, the idle cold start, and scheduled closure through a restart. Record results before submitting.
