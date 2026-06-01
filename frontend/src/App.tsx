import {
  Activity,
  CircleAlert,
  Gauge,
  Laptop,
  Loader2,
  Play,
  Radar,
  RefreshCw,
  Router,
  Server,
  Square,
  Wifi
} from "lucide-react";
import type { ReactNode } from "react";
import { useEffect, useMemo, useState } from "react";
import "./styles.css";

type NetInterface = {
  name: string;
  hardwareAddr: string;
  ipv4: string;
  cidr: string;
  gateway?: string;
  isDefault: boolean;
  isWireless: boolean;
};

type Device = {
  ip: string;
  mac?: string;
  hostname?: string;
  vendor: string;
  deviceType: string;
  osHint?: string;
  isGateway: boolean;
  isLocal: boolean;
  openPorts?: number[];
};

type Capabilities = {
  os: string;
  mode: string;
  limitSupported: boolean;
  isRoot: boolean;
  needsRoot: boolean;
  reason?: string;
  warning?: string;
  recommendedHost?: string;
  dependencies: Array<{ name: string; found: boolean; installHint?: string }>;
};

type Session = {
  id: string;
  state: string;
  interfaceName: string;
  gatewayIp: string;
  targetIp: string;
  targetMac?: string;
  limitMbps: number;
  startedAt: string;
  stoppedAt?: string;
  currentMbps: number;
  totalBytes: number;
  packets: number;
  overlimits: number;
  lastError?: string;
  message?: string;
};

type ScanResult = {
  interface: NetInterface;
  devices: Device[];
  scannedHosts: number;
  rangeWasLimited: boolean;
};

const presets = [1, 2, 3];

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...init
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload.error || response.statusText);
  }
  return payload as T;
}

function App() {
  const [capabilities, setCapabilities] = useState<Capabilities | null>(null);
  const [interfaces, setInterfaces] = useState<NetInterface[]>([]);
  const [selectedInterface, setSelectedInterface] = useState("");
  const [scanResult, setScanResult] = useState<ScanResult | null>(null);
  const [selectedDevice, setSelectedDevice] = useState<Device | null>(null);
  const [limitMbps, setLimitMbps] = useState(2);
  const [session, setSession] = useState<Session | null>(null);
  const [loading, setLoading] = useState(true);
  const [scanning, setScanning] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const activeInterface = useMemo(
    () => interfaces.find((item) => item.name === selectedInterface) || scanResult?.interface || null,
    [interfaces, scanResult, selectedInterface]
  );

  const targetableDevices = useMemo(
    () => (scanResult?.devices || []).filter((device) => !device.isGateway && !device.isLocal),
    [scanResult]
  );

  const sessionActive = session?.state === "running" || session?.state === "starting" || session?.state === "stopping";

  useEffect(() => {
    void loadInitial();
    const timer = window.setInterval(() => {
      void refreshSession();
    }, 1500);
    return () => window.clearInterval(timer);
  }, []);

  async function loadInitial() {
    setLoading(true);
    setError("");
    try {
      const [capabilityPayload, interfacePayload, sessionPayload] = await Promise.all([
        requestJSON<Capabilities>("/api/capabilities"),
        requestJSON<{ interfaces: NetInterface[] }>("/api/interfaces"),
        requestJSON<{ session: Session | null }>("/api/session")
      ]);
      setCapabilities(capabilityPayload);
      setInterfaces(interfacePayload.interfaces);
      const preferred =
        interfacePayload.interfaces.find((item) => item.isDefault && item.isWireless) ||
        interfacePayload.interfaces.find((item) => item.isDefault) ||
        interfacePayload.interfaces.find((item) => item.isWireless) ||
        interfacePayload.interfaces[0];
      if (preferred) {
        setSelectedInterface(preferred.name);
      }
      setSession(sessionPayload.session);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  async function refreshSession() {
    try {
      const payload = await requestJSON<{ session: Session | null }>("/api/session");
      setSession(payload.session);
    } catch {
      // Polling should stay quiet when the backend is restarting.
    }
  }

  async function scanNetwork() {
    setScanning(true);
    setError("");
    try {
      const result = await requestJSON<ScanResult>("/api/scan", {
        method: "POST",
        body: JSON.stringify({ interfaceName: selectedInterface })
      });
      setScanResult(result);
      setSelectedInterface(result.interface.name);
      setSelectedDevice(result.devices.find((device) => !device.isGateway && !device.isLocal) || null);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setScanning(false);
    }
  }

  async function startLimit() {
    if (!selectedDevice || !activeInterface) {
      return;
    }
    setBusy(true);
    setError("");
    try {
      const payload = await requestJSON<{ session: Session }>("/api/session", {
        method: "POST",
        body: JSON.stringify({
          interfaceName: activeInterface.name,
          gatewayIp: activeInterface.gateway,
          targetIp: selectedDevice.ip,
          targetMac: selectedDevice.mac || "",
          limitMbps
        })
      });
      setSession(payload.session);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function stopLimit() {
    setBusy(true);
    setError("");
    try {
      const payload = await requestJSON<{ session: Session }>("/api/session", { method: "DELETE" });
      setSession(payload.session);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="shell">
      <header className="topbar">
        <div>
          <p className="eyebrow">Local network controller</p>
          <h1>Throtgo</h1>
        </div>
        <div className="top-actions">
          <StatusPill capabilities={capabilities} />
          <button className="icon-button" onClick={loadInitial} title="Refresh" aria-label="Refresh" disabled={loading}>
            {loading ? <Loader2 className="spin" size={18} /> : <RefreshCw size={18} />}
          </button>
        </div>
      </header>

      {error && (
        <div className="notice error">
          <CircleAlert size={18} />
          <span>{error}</span>
        </div>
      )}

      {capabilities && !capabilities.limitSupported && (
        <div className="notice">
          <CircleAlert size={18} />
          <span>{capabilities.reason}</span>
        </div>
      )}

      {capabilities?.limitSupported && capabilities.warning && (
        <div className="notice">
          <CircleAlert size={18} />
          <span>{capabilities.warning}</span>
        </div>
      )}

      <section className="stats-grid">
        <Metric icon={<Wifi size={18} />} label="Interface" value={activeInterface?.name || "No interface"} detail={activeInterface?.ipv4 || "-"} />
        <Metric icon={<Router size={18} />} label="Gateway" value={activeInterface?.gateway || "Unknown"} detail={activeInterface?.cidr || "-"} />
        <Metric icon={<Server size={18} />} label="Host" value={capabilities?.os || "-"} detail={hostAccessLabel(capabilities)} />
        <Metric icon={<Activity size={18} />} label="Session" value={session?.state || "Idle"} detail={session?.message || "Ready"} />
      </section>

      <section className="workspace">
        <div className="panel network-panel">
          <div className="panel-head">
            <div>
              <p className="eyebrow">Network</p>
              <h2>Adapter</h2>
            </div>
            <button className="icon-button" onClick={scanNetwork} title="Scan" aria-label="Scan" disabled={!selectedInterface || scanning}>
              {scanning ? <Loader2 className="spin" size={18} /> : <Radar size={18} />}
            </button>
          </div>

          <label className="field">
            <span>Interface</span>
            <select value={selectedInterface} onChange={(event) => setSelectedInterface(event.target.value)}>
              {interfaces.map((item) => (
                <option value={item.name} key={`${item.name}-${item.ipv4}`}>
                  {item.name} ({item.ipv4})
                </option>
              ))}
            </select>
          </label>

          <div className="details-list">
            <Detail label="IPv4" value={activeInterface?.ipv4 || "-"} />
            <Detail label="MAC" value={activeInterface?.hardwareAddr || "-"} />
            <Detail label="Gateway" value={activeInterface?.gateway || "-"} />
            <Detail label="Range" value={activeInterface?.cidr || "-"} />
          </div>

          <div className="dependency-list">
            {(capabilities?.dependencies || []).map((dependency) => (
              <span className={dependency.found ? "dependency good" : "dependency missing"} key={dependency.name}>
                {dependency.name}
              </span>
            ))}
          </div>
        </div>

        <div className="panel devices-panel">
          <div className="panel-head">
            <div>
              <p className="eyebrow">Devices</p>
              <h2>{scanResult ? `${targetableDevices.length} targets` : "Not scanned"}</h2>
            </div>
            {scanResult && <span className="muted">{scanResult.scannedHosts} hosts</span>}
          </div>

          <div className="device-table" role="table">
            <div className="device-row header" role="row">
              <span>IP</span>
              <span>MAC</span>
              <span>Type</span>
            </div>
            {(scanResult?.devices || []).map((device) => {
              const disabled = device.isGateway || device.isLocal;
              const selected = selectedDevice?.ip === device.ip;
              return (
                <button
                  className={`device-row ${selected ? "selected" : ""}`}
                  disabled={disabled || sessionActive}
                  onClick={() => setSelectedDevice(device)}
                  key={`${device.ip}-${device.mac}`}
                >
                  <span className="ip-cell">{device.ip}</span>
                  <span className="mac-cell">{device.mac || "-"}</span>
                  <span className="type-cell">
                    {deviceIcon(device)}
                    <span className="type-stack">
                      <strong>{deviceLabel(device)}</strong>
                      <small>{deviceMeta(device)}</small>
                    </span>
                  </span>
                </button>
              );
            })}
            {!scanResult && <div className="empty-state">Scan your active adapter to list local devices.</div>}
            {scanResult && scanResult.devices.length === 0 && <div className="empty-state">No ARP entries were found.</div>}
          </div>
        </div>

        <div className="panel control-panel">
          <div className="panel-head">
            <div>
              <p className="eyebrow">Limit</p>
              <h2>{selectedDevice ? selectedDevice.ip : "No target"}</h2>
            </div>
            <Gauge size={22} />
          </div>

          <div className="preset-group">
            {presets.map((preset) => (
              <button className={limitMbps === preset ? "preset active" : "preset"} onClick={() => setLimitMbps(preset)} disabled={sessionActive} key={preset}>
                {preset} Mbps
              </button>
            ))}
          </div>

          <label className="field">
            <span>Custom Mbps</span>
            <input
              type="number"
              min="0.1"
              max="1000"
              step="0.1"
              value={limitMbps}
              disabled={sessionActive}
              onChange={(event) => setLimitMbps(Number(event.target.value))}
            />
          </label>

          <div className="live-box">
            <Detail label="Current" value={`${(session?.currentMbps || 0).toFixed(2)} Mbps`} />
            <Detail label="Total" value={formatBytes(session?.totalBytes || 0)} />
            <Detail label="Packets" value={`${session?.packets || 0}`} />
            <Detail label="Overlimits" value={`${session?.overlimits || 0}`} />
          </div>

          {session?.lastError && <div className="mini-error">{session.lastError}</div>}

          <div className="action-row">
            <button className="primary-action" onClick={startLimit} disabled={!canStart(capabilities, selectedDevice, activeInterface, sessionActive, busy)}>
              {busy && !sessionActive ? <Loader2 className="spin" size={18} /> : <Play size={18} />}
              Start
            </button>
            <button className="secondary-action" onClick={stopLimit} disabled={!sessionActive || busy}>
              {busy && sessionActive ? <Loader2 className="spin" size={18} /> : <Square size={18} />}
              Stop
            </button>
          </div>
        </div>
      </section>
    </main>
  );
}

function StatusPill({ capabilities }: { capabilities: Capabilities | null }) {
  if (!capabilities) {
    return <span className="status-pill neutral">Checking</span>;
  }
  const readyLabel = capabilities.mode === "windows-qos" ? "Windows QoS ready" : "Limit ready";
  return <span className={capabilities.limitSupported ? "status-pill good" : "status-pill warn"}>{capabilities.limitSupported ? readyLabel : "Scan mode"}</span>;
}

function Metric({ icon, label, value, detail }: { icon: ReactNode; label: string; value: string; detail: string }) {
  return (
    <div className="metric">
      <div className="metric-icon">{icon}</div>
      <div>
        <span>{label}</span>
        <strong>{value}</strong>
        <small>{detail}</small>
      </div>
    </div>
  );
}

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div className="detail">
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

function canStart(capabilities: Capabilities | null, device: Device | null, activeInterface: NetInterface | null, sessionActive: boolean, busy: boolean) {
  return Boolean(capabilities?.limitSupported && device && activeInterface?.gateway && !sessionActive && !busy);
}

function hostAccessLabel(capabilities: Capabilities | null) {
  if (!capabilities) return "-";
  if (capabilities.os === "windows") {
    return capabilities.isRoot ? "Administrator" : "User mode";
  }
  return capabilities.isRoot ? "Root access" : "User mode";
}

function deviceIcon(device: Device) {
  const label = deviceLabel(device).toLowerCase();
  if (device.isGateway || label.includes("router") || label.includes("network")) return <Router size={15} />;
  if (device.isLocal || label.includes("pc") || label.includes("laptop") || label.includes("windows")) return <Laptop size={15} />;
  return <Wifi size={15} />;
}

function deviceLabel(device: Device) {
  if (device.isGateway) return device.deviceType || "Router";
  if (device.isLocal) return "Laptop";
  return device.deviceType || device.vendor || "Device";
}

function deviceMeta(device: Device) {
  const ports = device.openPorts?.length ? `Ports ${device.openPorts.slice(0, 3).join(",")}` : "";
  const vendor = device.vendor && device.vendor !== "Unknown" ? device.vendor : "";
  return [device.hostname, vendor, device.osHint, ports].filter(Boolean).join(" · ") || "No extra signal";
}

function formatBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

function errorMessage(err: unknown) {
  return err instanceof Error ? err.message : "Unexpected error";
}

export default App;
