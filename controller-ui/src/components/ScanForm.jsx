import { useState } from "react";

export default function ScanForm({ onCreated }) {
  const [cidrs, setCidrs] = useState("");
  const [ports, setPorts] = useState("");

  const submit = async () => {
    const res = await fetch("http://localhost:8080/api/scans", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        cidrs: cidrs.split(","),
        ports: ports.split(",").map(Number),
      }),
    });
    onCreated(await res.json());
  };

  return (
    <>
      <input placeholder="CIDRs" onChange={e => setCidrs(e.target.value)} />
      <input placeholder="Ports" onChange={e => setPorts(e.target.value)} />
      <button onClick={submit}>Start Scan</button>
    </>
  );
}
