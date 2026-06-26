# NAS Deployment

## Runtime Model

- Mac PC is the development machine.
- NAS is the server runtime.
- Docker Compose runs backend and frontend containers.
- NAS reverse proxy handles domain, HTTPS, certificate renewal, public access, and rate limiting.

## First Deployment

1. Copy the project to NAS.
2. Create an environment file:

```bash
cp deploy/.env.example deploy/.env
```

3. Edit `deploy/.env` on the NAS:

```bash
ADMIN_PASSWORD=<strong initial admin password>
SESSION_SECRET=<long random string>
WEB_PORT=8088
```

4. Start containers:

```bash
docker compose --env-file deploy/.env -f deploy/docker-compose.yml up -d --build
```

5. Open the app through LAN first:

```text
http://<nas-lan-ip>:8088
```

6. Configure NAS reverse proxy:

```text
https://download.example.com -> http://127.0.0.1:8088
```

## Data

The default Compose file stores SQLite and downloads in the named volume `nas_downloader_data`.

For a visible NAS folder, replace the backend volume with a bind mount:

```yaml
volumes:
  - /volume1/docker/nas-downloader/data:/data
```

## Security Notes

- Change `ADMIN_PASSWORD` before first public exposure.
- Change `SESSION_SECRET` before first public exposure.
- Keep HTTPS at the reverse proxy.
- Do not expose backend port `8080` directly to the public internet.
- v1 supports public links only. Do not paste private account links or cookies.
