// load.mjs SESSIONS MSGS : open SESSIONS pico websockets (one session each),
// each sends MSGS plain messages one after another and waits for the reply
// (message.create). Prints throughput and reply-latency percentiles.
const [S, M] = process.argv.slice(2).map(Number);
const lat = [];
const t0 = performance.now();
const one = (s) => new Promise((done, fail) => {
  const ws = new WebSocket(`ws://127.0.0.1:18790/pico/ws?session_id=b${s}`, ['token.tok123']);
  let i = 0, ts = 0;
  const next = () => {
    if (i >= M) { ws.close(); done(); return; }
    i++; ts = performance.now();
    ws.send(JSON.stringify({type: 'message.send', id: `c${s}_${i}`, payload: {content: `bench message ${i}`}}));
  };
  ws.onopen = next;
  ws.onmessage = (e) => {
    const o = JSON.parse(e.data);
    if (o.type === 'message.create') { lat.push(performance.now() - ts); next(); }
  };
  ws.onerror = (e) => fail(new Error('ws error ' + (e.message || '')));
});
setTimeout(() => { console.log('TIMEOUT replies=' + lat.length); process.exit(1); }, 600000);
await Promise.all([...Array(S).keys()].map(one));
const tot = (performance.now() - t0) / 1000;
lat.sort((a, b) => a - b);
const p = (q) => lat[Math.min(lat.length - 1, Math.floor(q * lat.length))].toFixed(1);
console.log(`replies=${lat.length} secs=${tot.toFixed(2)} rps=${(lat.length / tot).toFixed(1)} p50_ms=${p(0.5)} p90_ms=${p(0.9)} p99_ms=${p(0.99)}`);
process.exit(0);
