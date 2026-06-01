# Throtgo

Throtgo is a local network bandwidth controller built with Go and React. It scans devices on the current Wi-Fi or LAN, lets you choose a target device, and applies a Mbps limit from a simple web interface.

The project is inspired by the local-network bandwidth limiter concept from [frayude/throttnux](https://github.com/frayude/throttnux), but this repository contains an original Go + React implementation.

> Only use Throtgo on networks you own or have explicit permission to manage.

## Features

- Detect active network adapters, IPv4 address, CIDR range, gateway, and wireless status.
- Scan the local subnet for nearby devices.
- Show device IP, MAC address, vendor/type hints, OS hints, common open ports, gateway status, and local-host status.
- Select a target device and apply a custom Mbps limit.
- Monitor active sessions with current Mbps, total bytes, packets, overlimits, status messages, and errors.
- Restore network state when the limit session is stopped.
- Serve the built React frontend directly from the Go backend.

## How It Works

Throtgo has two parts:

- `backend`: Go HTTP API for interface discovery, network scanning, capability checks, and bandwidth limiting.
- `frontend`: React + Vite dashboard for scanning devices and controlling limit sessions.

The frontend calls the backend under `/api`. During development, Vite proxies API requests to the Go server. In production, the Go server can serve `frontend/dist`.

## Platform Support

### Windows

Windows mode uses built-in Windows QoS policies through PowerShell NetQos cmdlets.

Requirements:

- Windows with PowerShell.
- NetQos module available.
- Administrator privileges.

Important limitation: Windows QoS can only limit traffic that passes through the Windows host. If another device communicates directly with the router, Windows cannot fully shape that device's internet traffic. For stronger per-device control, route the target through this computer first, for example with Mobile Hotspot, Internet Connection Sharing, a bridge, or another forwarding setup.

### Linux

Linux mode uses:

- `tc` from `iproute2` for traffic shaping.
- `arpspoof` from `dsniff` for ARP spoofing.
- Root privileges to enable IP forwarding and manage traffic control rules.

Install dependencies:

```bash
# Debian / Ubuntu
sudo apt install dsniff iproute2

# Fedora / RHEL
sudo dnf install dsniff iproute

# Arch / CachyOS
sudo pacman -S dsniff iproute2
```

### Other Operating Systems

Network scanning may work partially on other platforms, but traffic limiting is currently implemented for Windows and Linux only.

## Tech Stack

- Go for the backend API and network control logic.
- React for the web interface.
- Vite for frontend development and builds.
- TypeScript for frontend code.
- Bun for JavaScript package management and scripts.
- `concurrently` for running backend and frontend development servers together.

## Project Structure

```text
.
+-- backend/
|   +-- cmd/server/              # Go server entry point
|   +-- internal/
|       +-- api/                 # HTTP routes and JSON API handlers
|       +-- network/             # Interface discovery, scanning, probing, formatting
|       +-- throttle/            # Capability detection and limit session management
+-- frontend/
|   +-- src/                     # React app source
|   +-- index.html
|   +-- vite.config.ts
+-- package.json                 # Root scripts for dev, build, and checks
+-- go.mod
+-- bun.lock
```

## API Endpoints

| Method | Endpoint | Description |
| --- | --- | --- |
| `GET` | `/api/health` | Health check with UTC timestamp. |
| `GET` | `/api/capabilities` | Returns host OS, limit support, privileges, dependencies, and warnings. |
| `GET` | `/api/interfaces` | Lists usable network interfaces. |
| `POST` | `/api/scan` | Scans devices for a selected interface. |
| `GET` | `/api/session` | Returns the current limit session, if any. |
| `POST` | `/api/session` | Starts a bandwidth limit session. |
| `DELETE` | `/api/session` | Stops the active session and cleans up rules/policies. |

Example session request:

```json
{
  "interfaceName": "Wi-Fi",
  "gatewayIp": "192.168.1.1",
  "targetIp": "192.168.1.25",
  "targetMac": "aa:bb:cc:dd:ee:ff",
  "limitMbps": 2
}
```

## Prerequisites

- Go installed.
- Bun installed.
- Windows Administrator privileges or Linux root privileges for bandwidth limiting.
- Linux dependencies installed when running Linux mode.

## Development

Install dependencies:

```bash
bun install
cd frontend
bun install
cd ..
```

Run the backend and frontend together:

```bash
bun run dev
```

Open:

```text
http://127.0.0.1:5173
```

The backend listens on:

```text
http://127.0.0.1:8787
```

The Vite development server proxies `/api` requests to the backend.

## Build

Build the frontend and backend binary:

```bash
bun run build
```

This creates:

```text
bin/throtgo
frontend/dist/
```

Run checks:

```bash
bun run check
```

The check script runs Go tests and builds the React frontend.

## Running Production Build

After building, run the Go server:

```bash
./bin/throtgo
```

On Windows PowerShell:

```powershell
.\bin\throtgo.exe
```

Then open:

```text
http://127.0.0.1:8787
```

The server automatically serves `frontend/dist` when it exists.

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `THROTGO_PORT` | `8787` | Port used by the Go backend. |
| `THROTGO_WEB_DIR` | auto-detected | Optional path to a built frontend directory. |

Example:

```bash
THROTGO_PORT=9000 ./bin/throtgo
```

Windows PowerShell:

```powershell
$env:THROTGO_PORT = "9000"
.\bin\throtgo.exe
```

## Running on Windows

Start an Administrator terminal, then run:

```powershell
bun run build
$env:THROTGO_PORT = "8787"
go run ./backend/cmd/server
```

Open:

```text
http://127.0.0.1:8787
```

## Running on Linux

Run the backend with root privileges:

```bash
bun run build
sudo THROTGO_PORT=8787 go run ./backend/cmd/server
```

Open:

```text
http://127.0.0.1:8787
```

## GitHub Publishing Notes

Before pushing to GitHub, make sure generated and local files are not committed:

- `node_modules/`
- `frontend/node_modules/`
- `frontend/dist/`
- `bin/`
- `*.log`
- `*.tsbuildinfo`

This project already includes a `.gitignore` for those paths.

If this folder is not a Git repository yet, initialize it with:

```bash
git init
git add .
git commit -m "Initial commit"
```

Then create a GitHub repository and add it as a remote:

```bash
git remote add origin https://github.com/YOUR_USERNAME/throtgo.git
git branch -M main
git push -u origin main
```

## Security and Legal Notice

Throtgo changes local network behavior and may disrupt connectivity for selected devices. Use it only for legitimate network administration, testing, learning, or parental/self-managed bandwidth control on networks where you have permission.

The maintainers are not responsible for misuse, unauthorized network interference, or damage caused by running this software.

## License

No license file is currently included. Add a license before publishing if you want others to use, copy, modify, or redistribute the project.
