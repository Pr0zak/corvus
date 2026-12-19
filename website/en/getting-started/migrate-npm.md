---
description: "Import proxy hosts, redirection hosts, streams, certificates and access lists from Nginx Proxy Manager into Corvus. NPM itself is not changed."
---

# Migrate from Nginx Proxy Manager

**Import from NPM** copies your NPM setup into Corvus:

- proxy hosts (including custom locations), redirection hosts and streams
- certificates: Let's Encrypt and custom ones, including Cloudflare DNS tokens
- access lists: users and IP rules

It only **reads** NPM's files and database. NPM is not changed, so you can go back at any time.

Not imported: 404 hosts, and advanced configuration that uses NPM-specific variables (its upload
size limit and upstream timeout can be kept, see *Uploads and timeouts from advanced configuration that is not imported*
below). The preview lists everything that will be skipped. A host protected by an access list is only imported together
with that list, so it is never published without its protection; a host whose certificate is not
imported comes over without HTTPS and is listed in the report.

![Import from NPM](../img/import.png){ .shot }

## 1. Check which database NPM uses

Open NPM's `docker-compose.yml`:

| You see | NPM uses |
|---|---|
| no `DB_MYSQL_*` / `DB_POSTGRES_*` variables, and `data/database.sqlite` exists | **SQLite** (NPM's default) |
| `DB_MYSQL_HOST`, `DB_MYSQL_USER`, … and usually a separate `db` service | **MySQL / MariaDB** |
| `DB_POSTGRES_*` | PostgreSQL: not supported by the import; recreate the hosts in the console |

## 2. Mount NPM's folders into Corvus

Corvus reads certificate files from NPM's `data` and `letsencrypt` folders. Mount them read-only and
set `CORVUS_IMPORT_DIR`:

```yaml hl_lines="10 11 14 15"
services:
  corvus:
    image: 'ghcr.io/corvus-gateway/gateway:latest'
    restart: unless-stopped
    ports:
      - '80:80'
      - '443:443'
      - '9443:9443'
    environment:
      CORVUS_IMPORT_DIR: /import
    volumes:
      - ./data:/data
      - /path/to/npm/data:/import/npm/data:ro
      - /path/to/npm/letsencrypt:/import/npm/letsencrypt:ro
```

Use the host paths of NPM's `./data` and `./letsencrypt` volumes. NPM and Corvus both need ports
80/443, so they can't run at the same time.

## 3. Import

=== "NPM with SQLite"

    ```bash
    cd /path/to/npm && docker compose down        # stop NPM (frees 80/443)
    cd /path/to/corvus && docker compose up -d     # start Corvus with the mounts above
    ```

    In the console open **Import from NPM**, keep **SQLite**, click **Preview**, choose what to
    import and click **Import selected**.

    If the preview reports `permission denied`, make the files readable for Corvus (it runs as uid
    10001):

    ```bash
    sudo chmod o+rx /path/to/npm/data && sudo chmod o+r /path/to/npm/data/database.sqlite
    ```

=== "NPM with MySQL / MariaDB"

    Corvus has to reach NPM's database during the import, so stop only NPM's proxy service and keep
    its database running:

    ```bash
    cd /path/to/npm && docker compose stop app     # the NPM service that owns 80/443 (often "app")
    cd /path/to/corvus && docker compose up -d

    # connect Corvus to NPM's Docker network for the import
    docker network ls | grep -i npm                # e.g. npm_default
    docker network connect npm_default $(docker compose ps -q corvus)
    ```

    In **Import from NPM** choose **MySQL / MariaDB** and enter NPM's database settings: host = the
    database service name (usually `db`), port `3306`, and the values of `DB_MYSQL_NAME`,
    `DB_MYSQL_USER` and `DB_MYSQL_PASSWORD`. The connection is read-only and the password is not
    stored. Then **Preview** → **Import selected**.

    For a server on the local machine or network (a container name such as `db`, `localhost`, a
    private IP address, or a `.local`/`.lan`/`.internal`/`.home.arpa` name) Corvus uses TLS when the
    server offers it and otherwise connects without it, as NPM's bundled MariaDB has no TLS. Any
    other server must offer TLS with a certificate that is trusted by the system and valid for the
    host name you entered; if it does not, enter the server's private IP address instead.

    When the import is done:

    ```bash
    docker network disconnect npm_default $(docker compose ps -q corvus)
    cd /path/to/npm && docker compose down         # stop NPM's database too
    ```

Imported items are deployed right away.

## 4. After the import

- Check the imported hosts, then remove `CORVUS_IMPORT_DIR` and the two `/import` mounts and run
  `docker compose up -d` again.
- Certificates keep renewing in Corvus. Hosts that used an unsupported DNS provider are imported
  without automatic renewal; the preview warns about them.
- **Streams:** on a bridge network, publish each stream port in `docker-compose.yml`
  (see [Streams](../proxy/streams.md)).
- **Uploads:** imported proxy hosts get a 2000 MB **Maximum upload size**, like NPM, unless their
  advanced configuration sets `client_max_body_size` itself.
- **Uploads and timeouts from advanced configuration that is not imported:**
  when a proxy host's advanced configuration uses NPM-specific variables or includes, it is not
  imported, but the `client_max_body_size`, `proxy_read_timeout` and `proxy_send_timeout` it sets
  at its own level or in a `location /` block are read. The size becomes the host's **Maximum
  upload size**. Corvus has one **Upstream timeout** for reading and sending: it is set to the
  longer of the two NPM timeouts (one not set counts as nginx's 60 s) when that is longer than what
  Corvus uses anyway (60 s, or 1 hour with WebSocket support). Both settings apply to the whole
  host, so when it also has custom locations, a value from `location /` is used only as far as it
  does not tighten them: they keep at least the upload limit and timeouts they had in NPM (the
  configuration's own level, or NPM's 2000 MB and 60 s). Values that are not valid nginx syntax or
  are outside Corvus's limits are not kept.
- **Own locations:** in NPM, the locations in a host's advanced configuration (including its own
  `location /`) did not get its access list. In Corvus the host's password protection, rate limit and
  access queue also apply to them (see the advanced nginx config in
  [Proxy hosts](../proxy/proxy-hosts.md)); write `auth_basic off;` in a location that must stay open.
- **Access logs:** NPM writes an access log for every proxy host. In Corvus this is the request log
  with **Data retention → Request log → All requests** (the default, *Notable requests*, keeps only
  errors, blocks and security events). For statistics, export it in nginx's combined format for
  GoAccess (see [Visitor statistics](../operations/traffic.md#visitor-statistics)). NPM's old log
  files are not imported.
- **Going back:** `docker compose down` in Corvus, then `docker compose up -d` in NPM.

## NPM terms in Corvus

| NPM | Corvus |
|---|---|
| Proxy Hosts | **Proxy hosts** |
| Custom Locations | **Custom locations** in the proxy host form |
| Redirection Hosts | **Redirection hosts** |
| Streams | **Streams** |
| SSL Certificates | **Certificates** |
| Access Lists | Imported with their users and IP rules and attached to the same hosts. For new hosts use **Password protection** in the proxy host form, and [security rules](../security/rules.md) for IP restrictions |
| Advanced (custom Nginx configuration) | **Advanced → Advanced nginx config** |
| Access logs (`/data/logs/proxy-host-*_access.log`) | [Request log](../operations/traffic.md#request-logs) with **Data retention → Request log → All requests**; export as **Combined** for GoAccess |
| Settings → Default Site | [Unknown hosts](../operations/pages.md#unknown-hosts) under **Block & error pages**: 404 and Congratulations become **Not found page (404)**, No Response (444) and Redirect are imported; a custom HTML page is not |
