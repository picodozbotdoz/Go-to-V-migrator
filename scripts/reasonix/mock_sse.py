# Mock OpenAI chat-completions server that streams (SSE), for reasonix
# parity runs. Deterministic replies; logs a summary of each request.
#   "CALL name {json}" -> one tool call; a tool result -> echo it back;
#   anything else -> a short text answer (with reasoning_content).
import json, sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
LOG = sys.argv[2]
class H(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'
    def log_message(self, *a): pass
    def do_GET(self):
        body = b'{"object":"list","data":[{"id":"mock-1","object":"model"}]}'
        self.send_response(200); self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body))); self.end_headers(); self.wfile.write(body)
    def chunk(self, obj):
        data = ('data: ' + (obj if isinstance(obj, str) else json.dumps(obj)) + '\n\n').encode()
        self.wfile.write(b'%x\r\n%s\r\n' % (len(data), data)); self.wfile.flush()
    def do_POST(self):
        n = int(self.headers.get('Content-Length', 0))
        req = json.loads(self.rfile.read(n) or b'{}')
        msgs = req.get('messages', [])
        last = msgs[-1] if msgs else {}
        lc = last.get('content')
        if isinstance(lc, list):
            lc = ' '.join(p.get('text', '') for p in lc if isinstance(p, dict))
        lc = str(lc)
        with open(LOG, 'a') as f:
            f.write(json.dumps({'path': self.path, 'model': req.get('model'),
                'roles': [m.get('role') for m in msgs], 'last': lc[-200:],
                'tools': sorted(t.get('function', {}).get('name', '') for t in (req.get('tools') or [])),
                'stream': req.get('stream'), 'keys': sorted(req.keys())}) + '\n')
        base = {'id': 'cmpl-1', 'object': 'chat.completion.chunk', 'created': 1, 'model': req.get('model')}
        def delta(d, fr=None):
            return dict(base, choices=[{'index': 0, 'delta': d, 'finish_reason': fr}])
        self.send_response(200); self.send_header('Content-Type', 'text/event-stream')
        self.send_header('Transfer-Encoding', 'chunked'); self.end_headers()
        if last.get('role') == 'tool':
            self.chunk(delta({'role': 'assistant', 'content': 'tool said: ' + lc[:160]}))
            fr = 'stop'
        elif 'CALL ' in lc:
            rest = lc[lc.index('CALL ') + 5:]
            name, _, args = rest.partition(' ')
            self.chunk(delta({'role': 'assistant', 'content': None, 'tool_calls': [{'index': 0, 'id': 'call_1',
                'type': 'function', 'function': {'name': name, 'arguments': ''}}]}))
            self.chunk(delta({'tool_calls': [{'index': 0, 'function': {'arguments': args or '{}'}}]}))
            fr = 'tool_calls'
        else:
            self.chunk(delta({'role': 'assistant', 'reasoning_content': 'Thinking about it.'}))
            self.chunk(delta({'content': 'Hello from mock. '}))
            self.chunk(delta({'content': 'You said: ' + lc[-40:]}))
            fr = 'stop'
        self.chunk(delta({}, fr))
        self.chunk(dict(base, choices=[], usage={'prompt_tokens': 10, 'completion_tokens': 5, 'total_tokens': 15}))
        self.chunk('[DONE]')
        self.wfile.write(b'0\r\n\r\n'); self.wfile.flush()
ThreadingHTTPServer(('127.0.0.1', int(sys.argv[1])), H).serve_forever()
