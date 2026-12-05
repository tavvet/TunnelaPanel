[Project](../README.md) · **English** · [Русский](./panel-settings.ru.md)

# Panel settings

The panel opens in English by default, including on existing installations after an update if no language preference has been saved. It does not detect the browser's language.

## Interface language

Sign in as the administrator and open **Settings → Interface → Language**. Select **English** or **Русский**, then click **Save settings**. In Russian, the same section is **Настройки → Интерфейс → Язык**, with the **Сохранить настройки** button.

The choice applies to all administrator sessions and the login page. It persists across panel restarts and container recreation. Saving the language takes effect without restarting the panel or TrustTunnel, interrupting VPN connections, or applying or discarding the VPN user draft.

Panel pages and controls use the selected language. Log entries and diagnostics returned by TrustTunnel or the endpoint agent retain their original language.

## Panel access path

Open **Settings → Panel access**. Enter a single path segment of 16–64 ASCII letters, digits, hyphens, or underscores, or click **Generate** for a random 32-character path. Click **Save access path** to open settings at the new address. Use **Copy link** to save the full address for your next sign-in.

Until you save a path, the panel uses the root address. Once saved, sign in at `https://vpn.example.com:8443/<path>/`. If you access the panel over HTTP through an SSH tunnel with `PANEL_COOKIE_SECURE=false`, append the same path to the tunnel's URL. The previous sign-in address returns `404`. Changes take effect immediately, and sign-in still requires the administrator password. Saving the path leaves the running VPN process and the VPN user draft intact.

If you lose the link, sign in to the server over SSH and read `access_path` from `runtime/panel/settings.json`. To restore the original root address, stop only the `panel` service, remove the `access_path` field from the JSON while preserving `language` and file permissions, then start `panel` again.

## Security warning

Every page after sign-in shows a warning if HTTPS is unconfirmed for the current connection or a private access path is missing. Use the links in the warning to open the HTTPS instructions or the access path setting. HTTP through an SSH tunnel also shows the HTTPS warning. SSH encrypts traffic inside the tunnel.

For the HTTPS reverse proxy, set `PANEL_TRUSTED_PROXIES` to the proxy address. The panel determines the connection scheme from the `X-Forwarded-Proto` header set by the trusted proxy. The warning clears when the connection uses HTTPS and a private path is set. See [HTTPS setup](./https.md#enable-the-proxy) for the header requirements.

## Storage and configuration boundaries

The language and access path are panel preferences. The [TrustTunnel TOML configuration](./configuration.md) and `deploy/.env` hold deployment settings such as public addresses, ports, cookies and trusted proxies.

The panel saves preferences to `settings.json` in its `StateDir`, configured through `PANEL_STATE_DIR`. With the supplied Compose configuration, `/data/panel/settings.json` inside the container is `runtime/panel/settings.json` on the server. An example with both preferences set follows.

```json
{"language":"en","access_path":"d2e7a34bd0054563af602ea0beef9371"}
```

Supported language values are `en` and `ru`. `access_path` stores a single segment without a leading slash. With no settings file, the panel opens in English at the root address.

Back up the whole `runtime/` directory, including `runtime/panel/`, to retain the panel settings and administrator data. See [operations](./operations.md#persistent-data-and-backups) for backup scope and update instructions.
