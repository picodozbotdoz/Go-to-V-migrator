# Mock OpenAI chat-completions server: deterministic replies, logs requests.
import json, os, sys
from http.server import BaseHTTPRequestHandler, HTTPServer, ThreadingHTTPServer
LOG = sys.argv[2]
class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        body = b'<html><head><title>Mock page</title></head><body><h1>Hi</h1><p>Static text.</p></body></html>'
        self.send_response(200); self.send_header('Content-Type', 'text/html')
        self.send_header('Content-Length', str(len(body))); self.end_headers(); self.wfile.write(body)
    def do_POST(self):
        n = int(self.headers.get('Content-Length', 0))
        req = json.loads(self.rfile.read(n) or b'{}')
        with open(LOG, 'a') as f:
            f.write(json.dumps({'path': self.path, 'model': req.get('model'),
                'roles': [m.get('role') for m in req.get('messages', [])],
                'last': (req.get('messages') or [{}])[-1].get('content'),
                'ntools': len(req.get('tools') or []), 'stream': req.get('stream'), 'keys': sorted(req.keys())}) + '\n')
        msgs = req.get('messages', [])
        last = msgs[-1] if msgs else {}
        if last.get('role') == 'tool':
            msg = {'role': 'assistant', 'content': 'tool said: ' + str(last.get('content'))[:200]}
            fr = 'stop'
        elif 'CALL ' in str(last.get('content')):
            # "CALL name {json args}"
            c = str(last.get('content'))
            rest = c[c.index('CALL ') + 5:]
            name, _, args = rest.partition(' ')
            msg = {'role': 'assistant', 'content': None, 'tool_calls': [{'id': 'call_1', 'type': 'function',
                'function': {'name': name, 'arguments': args or '{}'}}]}
            fr = 'tool_calls'
        elif 'USE_TOOL' in str(last.get('content')):
            msg = {'role': 'assistant', 'content': None, 'tool_calls': [{'id': 'call_1', 'type': 'function',
                'function': {'name': 'list_dir', 'arguments': json.dumps({'path': '.'})}}]}
            fr = 'tool_calls'
        else:
            msg = {'role': 'assistant', 'content': 'Hello from mock. You said: ' + str(last.get('content'))[-40:]}
            fr = 'stop'
        body = json.dumps({'id': 'cmpl-1', 'object': 'chat.completion', 'created': 1, 'model': req.get('model'),
            'choices': [{'index': 0, 'message': msg, 'finish_reason': fr}],
            'usage': {'prompt_tokens': 10, 'completion_tokens': 5, 'total_tokens': 15}}).encode()
        self.send_response(200); self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(body))); self.end_headers(); self.wfile.write(body)
# MOCK_THREADED=1 (benchmarks): serve concurrent requests
Srv = ThreadingHTTPServer if os.environ.get('MOCK_THREADED') else HTTPServer
Srv(('127.0.0.1', int(sys.argv[1])), H).serve_forever()
