import copy
import json
from pathlib import Path
import tempfile
import unittest
import uuid

from import_samples import ImportFailure, MCP, load_samples, read_token, safe_url, transfer

META = dict(name="试验", profile_url="https://example.org/u/test", device="editor-A")


def sample(n):
    return dict(video_id=str(n), url=f"https://example.org/v/{n}", likes=n,
                signals={"opening": "商品特写"})


class Service:
    """Model immutable receipts separately from the current project."""
    def __init__(self):
        self.project = None
        self.receipts = {}
        self.drop = False

    def __call__(self, name, data, key=None):
        if key in self.receipts:
            original, response = self.receipts[key]
            if original != data:
                raise ImportFailure("request_conflict")
            return response
        if name == "get_project":
            return self.project
        if name == "start_research":
            assert data["authorized"] is True and self.project is None
            self.project = dict(kind="research", project_id=str(uuid.uuid4()), revision=1,
                                status="collecting", samples=[], checkpoint="", **data)
        elif name == "append_research_page":
            p = self.project
            assert data["checkpoint"] == p["checkpoint"] and data["expected_revision"] == p["revision"]
            assert data["device"] == p["device"] and 1 <= len(data["samples"]) <= 50
            p["samples"].extend(data["samples"])
            p["checkpoint"] = data.get("next", "")
            p["revision"] += 1
            if not p["checkpoint"]:
                p["status"] = "collected"
        else:
            raise AssertionError(name)
        self.receipts[key] = (data, copy.deepcopy(self.project))
        if self.drop and name == "append_research_page":
            self.drop = False
            raise ImportFailure("lost response")
        return self.project


class ImportTest(unittest.TestCase):
    def test_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp, "rows.json")
            path.write_text(json.dumps([sample(3), sample(3)]))
            self.assertEqual(load_samples(path), [sample(3)])
            for bad in [dict(sample(3), likes=5), dict(sample(4), cookie="secret"),
                        dict(sample(5), url="https://example.org/v/5?token=secret"),
                        dict(sample(4), signals={"other": "secret"}), dict(sample(4), likes=True)]:
                path.write_text(json.dumps([sample(3), bad]))
                with self.assertRaises(ImportFailure):
                    load_samples(path)
            csv = Path(tmp, "rows.csv")
            csv.write_text("video_id,url,likes,opening\n3,https://example.org/v/3,3,商品特写\n")
            self.assertEqual(load_samples(csv), [sample(3)])

    def test_credential_and_source_boundary(self):
        with tempfile.TemporaryDirectory() as tmp:
            token = Path(tmp, "token")
            token.write_text("x" * 48 + "\n")
            token.chmod(0o644)
            with self.assertRaises(ImportFailure):
                read_token(token)
            token.chmod(0o600)
            self.assertEqual(read_token(token), "x" * 48)
            with self.assertRaises(ImportFailure):
                MCP("http://untrusted.example/mcp", read_token(token))
            for url in ["https://user:pw@example.org/", "https://example.org/v/a#key",
                        "file:///tmp/data", "https://example.org/v/a?cookie=1"]:
                self.assertFalse(safe_url(url))

    def test_resume_after_lost_reply(self):
        rows = [sample(n) for n in range(117)]
        server = Service()
        server.drop = True
        with self.assertRaises(ImportFailure):
            transfer(server, rows, **META)
        self.assertEqual(len(server.project["samples"]), 50)
        self.assertEqual(transfer(server, rows, max_pages=1, **META)[2], 100)
        done = transfer(server, rows, **META)
        self.assertEqual(done[1:], ("collected", 117))
        self.assertEqual(transfer(server, rows, **META), done)
        self.assertEqual(server.project["revision"], 4)

    def test_reject_wrong_device_changed_rows_and_pause(self):
        rows = [sample(n) for n in range(5)]
        server = Service()
        pid, _, _ = transfer(server, rows, page_size=2, max_pages=1, **META)
        with self.assertRaises(ImportFailure):
            transfer(server, rows, project_id=pid, **dict(META, device="editor-B"))
        with self.assertRaises(ImportFailure):
            transfer(server, rows, **dict(META, device="editor-B"))
        with self.assertRaises(ImportFailure):
            transfer(server, rows[:-1], **META)
        server.project["status"] = "paused"
        with self.assertRaises(ImportFailure):
            transfer(server, rows, **META)
        self.assertEqual(len(server.project["samples"]), 2)


if __name__ == "__main__":
    unittest.main()
