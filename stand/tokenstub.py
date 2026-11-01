"""Local answers for the cloud client's token and template HTTP calls.

The client in environment "test" requests these on http://127.0.0.1:8000.
Request bodies can contain the vehicle identity, so they are not logged.
"""
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TOKEN = {
    "code": 0,
    "data": {
        "access_token": "local-access-token",
        "service_status": "active",
        "authToken": "local-mqtt-pass",
        "msg": "ok",
    },
}

TEMPLATE = {
    "code": 0,
    "data": {
        "mqttConnectionInfos": [
            {
                "clusterName": "local",
                "apnType": 0,
                "clusterInfos": [
                    {
                        "authType": 0,
                        "brokerUrl": "192.168.100.110",
                        "brokerPort": "9961",
                        "qos": 1,
                        "timeOutInterval": 120,
                        "heartTimeInterval": 240,
                    }
                ],
                "topicInfos": [
                    {
                        "msgType": "loginout",
                        "pubTopics": ["login/up"],
                        "subTopics": ["login/down"],
                    },
                    {
                        "msgType": "commands",
                        "pubTopics": ["cmd/up"],
                        "subTopics": ["$vdp/40001"],
                    },
                    {
                        "msgType": "property",
                        "pubTopics": ["prop/up"],
                        "subTopics": ["prop/down"],
                    },
                    {
                        "msgType": "properties",
                        "pubTopics": ["properties/up"],
                        "subTopics": ["properties/down"],
                    },
                    {
                        "msgType": "events",
                        "pubTopics": ["events/up"],
                        "subTopics": ["events/down"],
                    },
                    {
                        "msgType": "msg",
                        "pubTopics": ["msg/up"],
                        "subTopics": ["msg/down"],
                    },
                    {
                        "msgType": "data",
                        "pubTopics": ["data/up"],
                        "subTopics": ["data/down"],
                    },
                    {
                        "msgType": "strategy",
                        "pubTopics": ["strategy/up"],
                        "subTopics": ["strategy/down"],
                    },
                ],
            }
        ]
    },
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.reply()

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        if length:
            self.rfile.read(length)
        self.reply()

    def reply(self):
        path = self.path.split("?", 1)[0]
        if "ConnConf" in path or "templet" in path or "config" in path:
            body = TEMPLATE
            kind = "template"
        else:
            body = TOKEN
            kind = "token"
        raw = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)
        print("http", self.command, path, kind, "bytes", length_of(self), flush=True)

    def log_message(self, fmt, *args):
        return


def length_of(handler):
    return handler.headers.get("Content-Length", "0")


if __name__ == "__main__":
    server = ThreadingHTTPServer(("127.0.0.1", 8000), Handler)
    print("token http 127.0.0.1:8000", flush=True)
    server.serve_forever()
