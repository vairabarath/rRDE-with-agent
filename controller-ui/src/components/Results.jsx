import { useEffect, useState } from "react";

export default function Results({ scanId }) {
  const [rows, setRows] = useState([]);

  useEffect(() => {
    if (!scanId) return;
    const i = setInterval(async () => {
      const res = await fetch(
        `http://localhost:8080/api/scans/results?id=${scanId}`
      );
      setRows(await res.json());
    }, 2000);
    return () => clearInterval(i);
  }, [scanId]);

  return (
    <table>
      <thead>
        <tr><th>IP</th><th>Port</th><th>Protocol</th></tr>
      </thead>
      <tbody>
        {rows.map((r, i) => (
          <tr key={i}>
            <td>{r.ip}</td>
            <td>{r.port}</td>
            <td>{r.protocol}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
