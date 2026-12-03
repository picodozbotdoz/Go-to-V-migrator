// client.mjs MSG... : talk to the pico channel over its websocket, print
// every server message (ids and timestamps dropped), one session.
const msgs = process.argv.slice(2);
const ws = new WebSocket('ws://127.0.0.1:18790/pico/ws?session_id=s1', ['token.tok123']);
let i = 0, idle;
const next = () => {
  if (i >= msgs.length) { ws.close(); return; }
  const m = msgs[i++];
  console.log('>>> ' + m);
  ws.send(JSON.stringify({type: 'message.send', id: 'c' + i, payload: {content: m}}));
};
const arm = () => { clearTimeout(idle); idle = setTimeout(next, 3000); };
ws.onopen = () => { console.log('open'); next(); arm(); };
ws.onmessage = (e) => {
  let o;
  try { o = JSON.parse(e.data); } catch (_) { console.log('<<< raw ' + JSON.stringify(String(e.data))); arm(); return; }
  delete o.id; delete o.timestamp;
  if (o.payload) { delete o.payload.message_id; }
  console.log('<<< ' + JSON.stringify(o));
  arm();
};
ws.onerror = (e) => console.log('error ' + (e.message || ''));
ws.onclose = (e) => { console.log('close ' + e.code); process.exit(0); };
