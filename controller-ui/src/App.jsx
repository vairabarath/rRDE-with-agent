import { useEffect, useState } from "react";
import "./App.css";

const API_BASE = "http://localhost:8080";

export default function App() {
  const [view, setView] = useState("rde");

  const [cidrs, setCidrs] = useState("");
  const [ports, setPorts] = useState("");

  const [scans, setScans] = useState([]);
  const [results, setResults] = useState([]);
  const [selectedScan, setSelectedScan] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(null);
  const [filter, setFilter] = useState("");
  const [sortBy, setSortBy] = useState("ip");
  const [busyResourceId, setBusyResourceId] = useState("");
  const [accessMap, setAccessMap] = useState({});

  const [agents, setAgents] = useState([]);
  const [selectedAgentId, setSelectedAgentId] = useState("");
  const [agentDetails, setAgentDetails] = useState(null);
  const [agentPort, setAgentPort] = useState("");
  const [agentProtocol, setAgentProtocol] = useState("TCP");
  const [agentActionLoading, setAgentActionLoading] = useState(false);

  const val = (row, upper, lower) => row?.[upper] ?? row?.[lower];

  const getServiceName = (port) => {
    const commonPorts = {
      21: "FTP",
      22: "SSH",
      23: "Telnet",
      25: "SMTP",
      53: "DNS",
      80: "HTTP",
      110: "POP3",
      143: "IMAP",
      443: "HTTPS",
      554: "RTSP",
      993: "IMAPS",
      995: "POP3S",
      3306: "MySQL",
      3389: "RDP",
      5432: "PostgreSQL",
      6379: "Redis",
      8080: "HTTP-Alt",
      8443: "HTTPS-Alt",
    };
    return commonPorts[port] || `Unknown (${port})`;
  };

  const fetchScans = async () => {
    try {
      const res = await fetch(`${API_BASE}/api/scans/list`);
      if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      const data = await res.json();
      setScans(Array.isArray(data) ? data : []);
    } catch (err) {
      console.error(err);
      setError("Failed to fetch scan list");
      setScans([]);
    }
  };

  const fetchResults = async (scanId) => {
    setSelectedScan(scanId);
    try {
      const res = await fetch(`${API_BASE}/api/scans/${scanId}/results`);
      if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      const data = await res.json();
      setResults(Array.isArray(data) ? data : []);
      await fetchResourceAccess();
    } catch (err) {
      console.error(err);
      setError(`Failed to fetch results for scan ${scanId}`);
      setResults([]);
    }
  };

  const fetchResourceAccess = async () => {
    try {
      const connectorHost = window.location.hostname || "localhost";
      const res = await fetch(
        `${API_BASE}/api/resources/access?connector_id=connector.local&access_host=${encodeURIComponent(connectorHost)}`
      );
      if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      const data = await res.json();
      const items = Array.isArray(data?.items) ? data.items : [];
      const map = {};
      for (const item of items) {
        if (item?.resource_id) map[item.resource_id] = item;
      }
      setAccessMap(map);
    } catch (err) {
      console.error(err);
    }
  };

  const fetchAgents = async () => {
    try {
      const res = await fetch(`${API_BASE}/api/agents`);
      if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      const data = await res.json();
      const rows = Array.isArray(data?.agents) ? data.agents : [];
      setAgents(rows);
    } catch (err) {
      console.error(err);
      setError("Failed to fetch agents");
      setAgents([]);
    }
  };

  const fetchAgentDetails = async (agentId) => {
    if (!agentId) return;
    try {
      const res = await fetch(`${API_BASE}/api/agents/${agentId}`);
      if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      const data = await res.json();
      setAgentDetails(data);
    } catch (err) {
      console.error(err);
      setError("Failed to fetch agent details");
      setAgentDetails(null);
    }
  };

  const startScan = async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await fetch(`${API_BASE}/api/scans`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cidrs: cidrs.split(",").map((s) => s.trim()),
          ports: ports.split(",").map(Number),
        }),
      });
      if (!res.ok) throw new Error(`HTTP ${res.status}: ${res.statusText}`);
      await res.json();
      await fetchScans();
    } catch (err) {
      setError(`Failed to start scan: ${err.message}`);
    } finally {
      setLoading(false);
    }
  };

  const protectResource = async (resourceId, chosenAgentId) => {
    const agentId = chosenAgentId;
    if (!agentId) {
      setError("No agent matched for this resource IP");
      return;
    }
    setBusyResourceId(resourceId);
    try {
      const res = await fetch(`${API_BASE}/api/resources/${resourceId}/protect`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ agent_id: agentId, delivery_mode: "connector" }),
      });
      if (!res.ok) {
        const msg = await res.text();
        throw new Error(msg || `HTTP ${res.status}`);
      }
      if (selectedScan) await fetchResults(selectedScan);
      await fetchAgentDetails(agentId);
      await fetchResourceAccess();
    } catch (err) {
      setError(`Protect failed: ${err.message}`);
    } finally {
      setBusyResourceId("");
    }
  };

  const unprotectResource = async (resourceId) => {
    setBusyResourceId(resourceId);
    try {
      const res = await fetch(`${API_BASE}/api/resources/${resourceId}/unprotect`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ delivery_mode: "connector" }),
      });
      if (!res.ok) {
        const msg = await res.text();
        throw new Error(msg || `HTTP ${res.status}`);
      }
      if (selectedScan) await fetchResults(selectedScan);
      if (selectedAgentId) await fetchAgentDetails(selectedAgentId);
      await fetchResourceAccess();
    } catch (err) {
      setError(`Unprotect failed: ${err.message}`);
    } finally {
      setBusyResourceId("");
    }
  };

  const sendPing = async () => {
    if (!selectedAgentId) return;
    setAgentActionLoading(true);
    try {
      const res = await fetch(`${API_BASE}/api/ping`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ agent_id: selectedAgentId }),
      });
      if (!res.ok) {
        const msg = await res.text();
        throw new Error(msg || `HTTP ${res.status}`);
      }
      await fetchAgentDetails(selectedAgentId);
    } catch (err) {
      setError(`Ping failed: ${err.message}`);
    } finally {
      setAgentActionLoading(false);
    }
  };

  const sendDirectProtect = async () => {
    if (!selectedAgentId) return;
    setAgentActionLoading(true);
    try {
      const res = await fetch(`${API_BASE}/api/protect`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          agent_id: selectedAgentId,
          port: Number(agentPort),
          protocol: agentProtocol,
        }),
      });
      if (!res.ok) {
        const msg = await res.text();
        throw new Error(msg || `HTTP ${res.status}`);
      }
      await fetchAgentDetails(selectedAgentId);
    } catch (err) {
      setError(`Direct protect failed: ${err.message}`);
    } finally {
      setAgentActionLoading(false);
    }
  };

  const sendDirectUnprotect = async () => {
    if (!selectedAgentId) return;
    setAgentActionLoading(true);
    try {
      const res = await fetch(`${API_BASE}/api/unprotect`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          agent_id: selectedAgentId,
          port: Number(agentPort),
        }),
      });
      if (!res.ok) {
        const msg = await res.text();
        throw new Error(msg || `HTTP ${res.status}`);
      }
      await fetchAgentDetails(selectedAgentId);
    } catch (err) {
      setError(`Direct unprotect failed: ${err.message}`);
    } finally {
      setAgentActionLoading(false);
    }
  };

  const exportResults = (format) => {
    const filename = `scan_${selectedScan}_${new Date().toISOString().slice(0, 10)}`;
    if (format === "json") {
      const dataStr = JSON.stringify(results, null, 2);
      const dataUri = "data:application/json;charset=utf-8," + encodeURIComponent(dataStr);
      const link = document.createElement("a");
      link.setAttribute("href", dataUri);
      link.setAttribute("download", `${filename}.json`);
      link.click();
      return;
    }

    const csvHeader = "ID,IP,Port,Protocol,Service,Status\n";
    const csvData = results
      .map((r) => {
        const id = val(r, "ID", "id") || "";
        const ip = val(r, "IP", "ip") || "";
        const port = val(r, "Port", "port") || "";
        const protocol = val(r, "Protocol", "protocol") || "";
        const status = val(r, "Status", "status") || "";
        return `${id},${ip},${port},${protocol},${getServiceName(port)},${status}`;
      })
      .join("\n");
    const blob = new Blob([csvHeader + csvData], { type: "text/csv;charset=utf-8;" });
    const link = document.createElement("a");
    const url = URL.createObjectURL(blob);
    link.setAttribute("href", url);
    link.setAttribute("download", `${filename}.csv`);
    link.style.visibility = "hidden";
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
  };

  useEffect(() => {
    fetchScans();
    fetchAgents();
    fetchResourceAccess();
    const i = setInterval(() => {
      fetchScans();
      fetchAgents();
      if (selectedScan) {
        const currentScan = scans.find((s) => s.ID === selectedScan);
        if (currentScan && currentScan.Status === "running") {
          fetchResults(selectedScan);
        }
      }
    }, 4000);
    return () => clearInterval(i);
  }, [selectedScan]);

  useEffect(() => {
    if (selectedAgentId) fetchAgentDetails(selectedAgentId);
  }, [selectedAgentId]);

  return (
    <div className="app-container">
      <div className="app-header">
        <h1 className="app-title">ZTNA Controller UI</h1>
        <p className="app-subtitle">Unified RDE discovery and Agent control plane</p>
      </div>

      <div className="tab-nav">
        <button className={`tab-btn ${view === "rde" ? "active" : ""}`} onClick={() => setView("rde")}>RDE</button>
        <button className={`tab-btn ${view === "agents" ? "active" : ""}`} onClick={() => setView("agents")}>Agents</button>
      </div>

      {error && (
        <div className="error-alert">
          <div><strong>Error:</strong> {error}</div>
          <button onClick={() => setError(null)} className="error-close">✕</button>
        </div>
      )}

      {view === "rde" && (
        <>
          <div className="scan-form">
            <h3>Start Network Discovery</h3>
            <div className="form-grid">
              <div className="form-field">
                <label className="form-label">Network Range (CIDR)</label>
                <input type="text" value={cidrs} onChange={(e) => setCidrs(e.target.value)} placeholder="192.168.1.0/24" className="form-input" />
                <small className="form-hint">Example: 192.168.1.0/24,10.0.0.0/16</small>
              </div>
              <div className="form-field">
                <label className="form-label">Target Ports</label>
                <input type="text" value={ports} onChange={(e) => setPorts(e.target.value)} placeholder="22,80,443" className="form-input" />
                <small className="form-hint">Common: 22,80,443,3389,5432,9443</small>
              </div>
              <div className="form-field">
                <button onClick={startScan} disabled={loading || !cidrs.trim() || !ports.trim()} className="btn btn-primary">
                  {loading ? "Scanning..." : "Start Discovery"}
                </button>
              </div>
            </div>
          </div>

          <div className="section-header"><h3 className="section-title">Scan History</h3></div>
          {scans.length === 0 ? (
            <div className="empty-state"><p>No scans yet</p><p>Start your first network discovery scan above</p></div>
          ) : (
            <div className="table-container">
              <table className="table">
                <thead>
                  <tr><th>Scan ID</th><th>Target Range</th><th>Ports</th><th>Status</th><th>Created</th><th>Action</th></tr>
                </thead>
                <tbody>
                  {scans.slice().reverse().map((s) => (
                    <tr key={s.ID} className={s.ID === selectedScan ? "selected" : ""}>
                      <td className="mono">{s.ID.slice(0, 8)}...</td>
                      <td>{(s.CIDRs || []).join(", ")}</td>
                      <td>{(s.Ports || []).join(", ")}</td>
                      <td><span className={`badge ${(s.Status || "").toLowerCase()}`}>{s.Status}</span></td>
                      <td>{new Date(s.CreatedAt).toLocaleString()}</td>
                      <td><button onClick={() => fetchResults(s.ID)} className="btn btn-secondary btn-sm">View Results</button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {selectedScan && (
            <>
              <div className="section-header">
                <div>
                  <h3 className="section-title">Network Discovery Results</h3>
                  <p className="section-subtitle">
                    Scan ID: {selectedScan} {scans.find((s) => s.ID === selectedScan)?.Status === "running" && (
                      <span className="live-indicator"><span className="live-dot"></span>Live</span>
                    )}
                  </p>
                </div>
                <div className="controls">
                  <input type="text" placeholder="Filter by IP or port..." value={filter} onChange={(e) => setFilter(e.target.value)} className="filter-input" />
                  <select value={sortBy} onChange={(e) => setSortBy(e.target.value)} className="sort-select">
                    <option value="ip">Sort by IP</option>
                    <option value="port">Sort by Port</option>
                    <option value="protocol">Sort by Protocol</option>
                  </select>
                </div>
              </div>

              <div className="stats-grid">
                <div className="stat-card success"><strong>Total Resources:</strong> {results.length}</div>
                <div className="stat-card primary"><strong>Unique IPs:</strong> {new Set(results.map((r) => val(r, "IP", "ip"))).size}</div>
                <div className="stat-card warning"><strong>Open Ports:</strong> {new Set(results.map((r) => val(r, "Port", "port"))).size}</div>
                <div className="stat-card error"><strong>Protocols:</strong> {new Set(results.map((r) => val(r, "Protocol", "protocol"))).size}</div>
              </div>

              {results.length === 0 ? (
                <div className="empty-state">
                  <p>No network resources discovered yet.</p>
                  <p>The scan may still be running or no resources were found in the specified range.</p>
                </div>
              ) : (
        <div className="table-container">
                  <table className="table">
                    <thead>
                      <tr>
                        <th>Resource ID</th><th>IP Address</th><th>Port</th><th>Protocol</th><th>Service</th><th>Status</th><th>Agent</th><th>Access</th><th>Action</th>
                      </tr>
                    </thead>
                    <tbody>
                      {results
                        .filter((r) => {
                          const ip = (val(r, "IP", "ip") || "").toString();
                          const port = (val(r, "Port", "port") || "").toString();
                          return filter === "" || ip.toLowerCase().includes(filter.toLowerCase()) || port.includes(filter);
                        })
                        .sort((a, b) => {
                          const aIp = (val(a, "IP", "ip") || "").toString();
                          const bIp = (val(b, "IP", "ip") || "").toString();
                          const aPort = Number(val(a, "Port", "port") || 0);
                          const bPort = Number(val(b, "Port", "port") || 0);
                          const aProto = (val(a, "Protocol", "protocol") || "").toString();
                          const bProto = (val(b, "Protocol", "protocol") || "").toString();
                          if (sortBy === "ip") return aIp.localeCompare(bIp);
                          if (sortBy === "port") return aPort - bPort;
                          if (sortBy === "protocol") return aProto.localeCompare(bProto);
                          return 0;
                        })
                        .map((r) => {
                          const id = val(r, "ID", "id");
                          const ip = val(r, "IP", "ip");
                          const port = val(r, "Port", "port");
                          const protocol = (val(r, "Protocol", "protocol") || "tcp").toUpperCase();
                          const status = (val(r, "Status", "status") || "DISCOVERED").toUpperCase();
                          const access = accessMap[id];
                          const matchedAgent = agents.find(
                            (a) =>
                              String(a.IPAddress || "").trim() ===
                              String(ip || "").trim()
                          );
                          const chosenAgentId = matchedAgent?.ID || "";
                          return (
                            <tr key={id || `${ip}-${port}-${protocol}`}>
                              <td className="mono">{id ? `${id.slice(0, 8)}...` : "-"}</td>
                              <td className="mono">{ip}</td>
                              <td className="mono">{port}</td>
                              <td><span className={`badge ${protocol.toLowerCase()}`}>{protocol}</span></td>
                              <td>{getServiceName(port)}</td>
                              <td><span className={`badge ${status.toLowerCase()}`}>{status}</span></td>
                              <td>
                                {matchedAgent ? (
                                  <span className="mono">
                                    {matchedAgent.Hostname} ({matchedAgent.ID.slice(0, 6)}...)
                                  </span>
                                ) : (
                                  <span className="badge offline">No Match</span>
                                )}
                              </td>
                              <td>
                                {status === "PROTECTED" && access?.access_url ? (
                                  <a className="mono" href={access.access_url} target="_blank" rel="noreferrer">
                                    {access.access_url}
                                  </a>
                                ) : (
                                  <span className="mono">-</span>
                                )}
                              </td>
                              <td>
                                <div className="row-actions">
                                  <button className="btn btn-success btn-sm" disabled={!chosenAgentId || busyResourceId === id} onClick={() => protectResource(id, chosenAgentId)}>Protect</button>
                                  <button className="btn btn-secondary btn-sm" disabled={busyResourceId === id} onClick={() => unprotectResource(id)}>Unprotect</button>
                                </div>
                              </td>
                            </tr>
                          );
                        })}
                    </tbody>
                  </table>
                </div>
              )}

              {results.length > 0 && (
                <div className="export-actions">
                  <button onClick={() => exportResults("json")} className="btn btn-primary">Export JSON</button>
                  <button onClick={() => exportResults("csv")} className="btn btn-success">Export CSV</button>
                </div>
              )}
            </>
          )}
        </>
      )}

      {view === "agents" && (
        <div className="agent-layout">
          <div className="scan-form">
            <h3>Agents</h3>
            <div className="controls">
              <button className="btn btn-secondary" onClick={fetchAgents}>Refresh Agents</button>
              <button className="btn btn-primary" disabled={!selectedAgentId || agentActionLoading} onClick={sendPing}>Ping Agent</button>
            </div>
            {agents.length === 0 ? (
              <div className="empty-state"><p>No agents registered.</p><p>Start an agent to register with controller.</p></div>
            ) : (
              <div className="table-container" style={{ marginTop: "1rem" }}>
                <table className="table">
                  <thead>
                    <tr><th>ID</th><th>Hostname</th><th>IP</th><th>Status</th><th>Action</th></tr>
                  </thead>
                  <tbody>
                    {agents.map((a) => (
                      <tr key={a.ID} className={a.ID === selectedAgentId ? "selected" : ""}>
                        <td className="mono">{a.ID.slice(0, 8)}...</td>
                        <td>{a.Hostname}</td>
                        <td>{a.IPAddress}</td>
                        <td><span className={`badge ${(a.Status || "").toLowerCase()}`}>{a.Status}</span></td>
                        <td><button className="btn btn-secondary btn-sm" onClick={() => setSelectedAgentId(a.ID)}>Select</button></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="scan-form">
            <h3>Agent Commands</h3>
            <div className="form-grid agent-command-grid">
              <div className="form-field">
                <label className="form-label">Target Agent</label>
                <select className="form-input" value={selectedAgentId} onChange={(e) => setSelectedAgentId(e.target.value)}>
                  <option value="">Select agent</option>
                  {agents.map((a) => (
                    <option key={a.ID} value={a.ID}>{a.Hostname} ({a.ID.slice(0, 8)}...)</option>
                  ))}
                </select>
              </div>
              <div className="form-field">
                <label className="form-label">Port</label>
                <input className="form-input" type="number" value={agentPort} onChange={(e) => setAgentPort(e.target.value)} />
              </div>
              <div className="form-field">
                <label className="form-label">Protocol</label>
                <select className="form-input" value={agentProtocol} onChange={(e) => setAgentProtocol(e.target.value)}>
                  <option value="TCP">TCP</option>
                  <option value="UDP">UDP</option>
                  <option value="BOTH">BOTH</option>
                </select>
              </div>
              <div className="form-field">
                <div className="row-actions">
                  <button className="btn btn-success" disabled={!selectedAgentId || !agentPort || agentActionLoading} onClick={sendDirectProtect}>Direct Protect</button>
                  <button className="btn btn-secondary" disabled={!selectedAgentId || !agentPort || agentActionLoading} onClick={sendDirectUnprotect}>Direct Unprotect</button>
                </div>
              </div>
            </div>
          </div>

          <div className="scan-form">
            <h3>Selected Agent Details</h3>
            {!agentDetails ? (
              <div className="empty-state"><p>Select an agent to view policies and recent commands.</p></div>
            ) : (
              <>
                <p className="section-subtitle">Agent: <span className="mono">{agentDetails.agent?.ID}</span></p>
                <div className="table-container" style={{ marginTop: "1rem" }}>
                  <table className="table">
                    <thead>
                      <tr><th>Policy</th><th>Port</th><th>Protocol</th><th>Status</th></tr>
                    </thead>
                    <tbody>
                      {(agentDetails.policies || []).length === 0 ? (
                        <tr><td colSpan="4">No active policies.</td></tr>
                      ) : (
                        (agentDetails.policies || []).map((p) => (
                          <tr key={p.ID}><td>{p.Action}</td><td>{p.Port}</td><td>{p.Protocol}</td><td><span className={`badge ${(p.Status || "").toLowerCase()}`}>{p.Status}</span></td></tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
                <div className="table-container" style={{ marginTop: "1rem" }}>
                  <table className="table">
                    <thead>
                      <tr><th>Command ID</th><th>Type</th><th>Status</th><th>Sent At</th></tr>
                    </thead>
                    <tbody>
                      {(agentDetails.commands || []).length === 0 ? (
                        <tr><td colSpan="4">No recent commands.</td></tr>
                      ) : (
                        (agentDetails.commands || []).map((c) => (
                          <tr key={c.ID}><td className="mono">{c.ID.slice(0, 8)}...</td><td>{c.Type}</td><td><span className={`badge ${(c.Status || "").toLowerCase()}`}>{c.Status}</span></td><td>{new Date(c.SentAt).toLocaleString()}</td></tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
