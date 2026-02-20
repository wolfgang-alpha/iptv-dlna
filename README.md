# IPTV DLNA Server

A lightweight DLNA media server that streams M3U8/DASH TV channels to Samsung Tizen TVs (and other DLNA-compatible devices). The TV discovers the server automatically on the local network, lists channels, and plays them.

Each stream is remuxed on-the-fly by FFmpeg (HLS/DASH → MPEG-TS) inside a Docker container.

## Architecture

```
Samsung TV ←──SSDP discovery──→ DLNA Server (Go + FFmpeg in Docker)
Samsung TV ←──SOAP Browse──────→ Content Directory (channel list)
Samsung TV ←──HTTP GET─────────→ FFmpeg remux (HLS/DASH → MPEG-TS) → pipe to TV
```

## Prerequisites

- Docker and Docker Compose
- An M3U playlist file with channel URLs

## Quick Start

1. **Clone the repository:**
   ```bash
   git clone https://github.com/wolfgang-alpha/iptv-dlna.git
   cd iptv-dlna
   ```

2. **Add your channel playlist:**
   Place your M3U file at `tvchannels/channels.m3u`. The expected format:
   ```
   #EXTM3U
   #EXTINF:-1 tvg-id="Example.ch@HD",Example Channel HD
   https://example.com/stream/playlist.m3u8
   ```

3. **Build and run:**
   ```bash
   docker compose up --build -d
   ```

4. **Find the server on your TV:**
   Go to Sources → Connected Devices and look for **"TV Channels"**.

## Configuration

Environment variables in `docker-compose.yml`:

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8200` | HTTP server port |
| `M3U_PATH` | `/data/channels.m3u` | Path to the M3U playlist inside the container |
| `HOST_IP` | auto-detected | Override the server IP advertised via SSDP |

## Project Structure

```
├── Dockerfile                  # Multi-stage: Go build + Alpine + FFmpeg
├── docker-compose.yml          # network_mode: host for SSDP multicast
└── server/
    ├── go.mod                  # Zero external dependencies, stdlib only
    ├── main.go                 # Entry point, HTTP routing, signal handling
    ├── m3u/
    │   └── parser.go           # Parse channels.m3u → []Channel
    ├── ssdp/
    │   └── ssdp.go             # SSDP multicast NOTIFY + M-SEARCH responses
    ├── dlna/
    │   └── dlna.go             # DLNA constants, flags, protocolInfo strings
    ├── upnp/
    │   ├── device.go           # Device description XML (/device.xml)
    │   ├── contentdirectory.go # SOAP Browse → DIDL-Lite channel listing
    │   └── connectionmanager.go# SOAP GetProtocolInfo
    └── stream/
        └── stream.go           # Spawn FFmpeg per request, pipe MPEG-TS to HTTP
```

## How It Works

1. **SSDP Discovery** — The server announces itself on the local network via multicast (239.255.255.250:1900). The TV finds it automatically.
2. **UPnP Browse** — The TV queries the Content Directory service to get the list of channels as DIDL-Lite XML.
3. **Streaming** — When a channel is selected, FFmpeg remuxes the HLS/DASH source to MPEG-TS and pipes it directly to the TV over HTTP. No intermediate files.
4. **Lifecycle** — When the TV disconnects, the HTTP request context is cancelled and FFmpeg is killed automatically.

## Troubleshooting

**Server not appearing on TV:**
- Ensure `network_mode: host` is set — SSDP multicast requires it.
- Check that port 1900/udp (SSDP) and 8200/tcp are not blocked by a firewall.
- Verify with: `curl http://localhost:8200/device.xml`

**Channels not loading:**
- Check logs: `docker compose logs -f`
- Test a stream directly: `curl http://localhost:8200/stream/1 | ffplay -`

**Slow channel startup:**
- This is normal for live HLS streams — FFmpeg needs to download the first few segments before playback begins.

## Notes

- Uses `network_mode: host` so SSDP multicast works without extra configuration.
- Samsung-specific DLNA extensions (`sec:` namespace, `X_GetFeatureList`) are included for compatibility.
- The server is written in pure Go with zero external dependencies.
