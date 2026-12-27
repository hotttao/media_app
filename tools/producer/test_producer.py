"""Protocol simulation. No sockets, platform, credential files or model needed."""
import base64
import contextlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import producer


class Transport:
    def __init__(self, test):
        self.test = test
        self.calls = []
        self.workspaces = [
            {"agent": role, "workspace_id": "ws-" + role, "status": "stopped",
             "up_to_date": True, "blocked": None, "template_version": 1}
            for role in producer.ROLES
        ]
        self.reply = {"session_id": "session-1", "final_message": "计划待确认",
                      "pending_agent_calls": 0, "reason": "ended", "error": None}
        self.session = {"id": "session-1", "chat_status": "idle", "pending_agent_calls": 0}
        self.fail = None

    def request(self, method, path, data, headers):
        self.calls.append((method, path, json.loads(data) if data else None))
        if path.startswith("/apps/v1/"):
            self.test.assertEqual(headers["Authorization"], "Basic " + self.test.basic)
        else:
            self.test.assertEqual(headers["Authorization"], "Bearer temporary-test-bearer")
        self.status = 200
        if path.startswith("/apps/v1/users/test%2B1"):
            if path.endswith("/agents"):
                self.response = self.workspaces
            elif "/agents/" in path:
                self.status = 201
                self.response = next(x for x in self.workspaces if path.endswith("/" + x["agent"]))
            elif path.endswith("/token"):
                self.response = {"access_token": "temporary-test-bearer",
                                 "token_type": "Bearer", "expires_in": 3600}
            else:
                self.status = 201
                self.response = {"external_id": "test+1"}
        elif path == "/api/workspaces/ws-producer/chat":
            if self.fail == "timeout":
                raise TimeoutError("private-test-secret")
            if self.fail:
                self.status = self.fail
            self.response = self.reply
        elif path == "/api/workspaces/ws-producer/sessions/session-1":
            self.response = self.session
        elif path == "/api/workspaces/ws-producer/messages?session_id=session-1&limit=50&offset=0":
            self.response = [{"role": "assistant", "content": "已收到角色反馈"}]
        else:
            self.test.fail("unexpected endpoint")

    def getresponse(self):
        return self

    def read(self, _):
        return json.dumps(self.response).encode()

    def close(self):
        pass


class TestProducer(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.path = Path(temp.name) / "config.json"
        self.cfg = dict(platform_url="https://platform.invalid", client_id="media-app",
                        client_secret="private-test-secret", external_id="test+1", display_name="样例")
        self.path.write_text(json.dumps(self.cfg))
        self.path.chmod(0o600)
        self.basic = base64.b64encode(b"media-app:private-test-secret").decode()
        self.fake = Transport(self)
        self.transport = patch.object(producer.http.client, "HTTPSConnection", return_value=self.fake)
        self.open = self.transport.start()
        self.addCleanup(self.transport.stop)
        plain = patch.object(producer.http.client, "HTTPConnection", side_effect=AssertionError)
        plain.start()
        self.addCleanup(plain.stop)

    def invoke(self, *flags, expected=0):
        stdin = io.TextIOWrapper(io.BytesIO("请预览双镜头方案".encode()))
        output, errors = io.StringIO(), io.StringIO()
        with patch.object(sys, "stdin", stdin), contextlib.redirect_stdout(output), contextlib.redirect_stderr(errors):
            code = producer.main(["--config", str(self.path), *flags])
        self.assertEqual(code, expected, errors.getvalue())
        for secret in [self.basic, self.cfg["client_secret"], "temporary-test-bearer"]:
            self.assertNotIn(secret, output.getvalue() + errors.getvalue())
        return json.loads(output.getvalue()) if not expected else None

    def test_default_is_offline_and_protected(self):
        self.assertTrue(self.invoke()["offline"])
        self.path.chmod(0o644)
        self.invoke("--send", expected=1)
        self.path.chmod(0o600)
        for origin in ["http://example.test", "https://user@host", "https://host/path"]:
            self.path.write_text(json.dumps(dict(self.cfg, platform_url=origin)))
            self.invoke("--send", expected=1)
        self.open.assert_not_called()

    def test_provision_and_read_only_check_do_not_chat(self):
        self.invoke("--ensure")
        self.assertEqual([c[0] for c in self.fake.calls], ["PUT"] * 9 + ["GET"])
        self.assertEqual(self.fake.calls[0][2], {"display_name": "样例"})
        self.invoke("--status")
        self.assertEqual(self.fake.calls[-1][:2], ("GET", "/apps/v1/users/test%2B1/agents"))

    def test_sync_and_continue(self):
        self.assertEqual(self.invoke("--send")["final_message"], "计划待确认")
        self.fake.reply["pending_agent_calls"] = 2
        response = self.invoke("--send", "--session-id", "session-1")
        self.assertTrue(response["interim"])
        method, path, body = self.fake.calls[-1]
        self.assertEqual((method, path), ("POST", "/api/workspaces/ws-producer/chat"))
        self.assertEqual(body["mode"], "sync")
        self.assertEqual(body["session_id"], "session-1")
        self.assertIn("预览双镜头", body["message"])
        self.assertIn("不构成", body["message"])
        self.fake.session["pending_agent_calls"] = 2
        self.invoke("--send", "--session-id", "session-1", expected=1)
        self.assertTrue(self.invoke("--check-session", "--session-id", "session-1")["busy"])
        self.fake.session["pending_agent_calls"] = 0
        self.assertEqual(self.invoke("--check-session", "--session-id", "session-1")["final_message"],
                         "已收到角色反馈")
        self.assertEqual(sum(c[1].endswith("/chat") for c in self.fake.calls), 2)

    def test_blocked_stale_or_ambiguous_workspace(self):
        for change in [{"blocked": "private-test-secret"}, {"up_to_date": False},
                       {"workspace_id": "../unsafe"}, {"agent": "producer"}]:
            before = self.fake.workspaces[0]
            self.fake.workspaces[0] = dict(before, **change)
            self.invoke("--send", expected=1)
            self.fake.workspaces[0] = before
        self.assertTrue(all(c[0] == "GET" for c in self.fake.calls))

    def test_no_retry_redirect_or_secret_echo(self):
        for status in [307, 401, 503, "timeout", None]:
            self.fake.calls.clear()
            self.fake.fail = status
            self.fake.reply["final_message"] = "temporary-test-bearer"
            self.invoke("--send", expected=1)
            self.assertEqual([c[0] for c in self.fake.calls], ["GET", "POST", "POST"])


if __name__ == "__main__":
    unittest.main()
