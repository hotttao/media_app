"""Offline adapters use synthetic bytes. They never contact a platform."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

from collect_profile import ImportFailure, collect, observations, page_data

META = {"profile_url": "https://example.org/profile/1", "name": "试验", "device": "demo"}

FAKE = '''
import json, os, sys
from pathlib import Path
assert "APP_TOKEN" not in os.environ
q = json.load(sys.stdin)
op = q["op"]
video = q.get("video_id", "")
with open("events","a") as f:
    f.write(op + ":" + video + "\\n")
if op == "analyze":
    assert set(q) == {"op", "video_id", "media_file"}
    assert Path(q["media_file"]).read_bytes() == ("synthetic:" + video).encode()
    if video == "v2" and not Path("analysis-ready").exists():
        Path("analysis-ready").touch()
        sys.exit(1)
    print(json.dumps({"signals":{"opening":"observation " + video}}))
else:
    assert q["device"] == "demo" and q["profile_url"] == "https://example.org/profile/1"
    if op == "list":
        first = q["cursor"] == ""
        assert first or q["cursor"] == "next-page"
        videos = ["v1", "v2"] if first else ["v2", "v3"]
        print(json.dumps({"items":[{"video_id":v,"url":"https://example.org/video/"+v,"likes":4} for v in videos],
                          "next":"next-page" if first else ""}))
    else:
        assert op == "download" and "url" not in q
        if video == "v2" and not Path("signed-in").exists():
            Path("signed-in").touch()
            print("token=not-for-project", file=sys.stderr)
            print("partial download")
            sys.exit(75)
        sys.stdout.buffer.write(("synthetic:" + video).encode())
'''


class ProfileTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = Path(tmp.name) / "work"
        self.exe = Path(tmp.name) / "adapter"
        self.exe.write_text("#!" + sys.executable + "\n" + FAKE)
        self.exe.chmod(0o700)
        self.options = dict(**META, collector=self.exe, analyzer=self.exe)

    def test_auth_pause_resume_with_cached_download_and_page(self):
        cli = [sys.executable, "-IB", str(Path(__file__).with_name("collect_profile.py")),
               "--directory", str(self.folder), "--authorized"]
        for k, v in self.options.items():
            cli.extend(["--" + k.replace("_", "-"), str(v)])
        proc = subprocess.run(cli, capture_output=True, env=dict(os.environ, APP_TOKEN="private"))
        self.assertEqual(proc.returncode, 75, proc.stderr)
        self.assertNotIn(b"not-for-project", proc.stderr)
        self.assertEqual(len(list(self.folder.glob("*.media"))), 1)
        with self.assertRaises(ImportFailure):
            collect(self.folder, **dict(self.options, device="different"))
        with self.assertRaises(ImportFailure):
            collect(self.folder, **self.options)
        rows = collect(self.folder, **self.options)
        self.assertEqual([r["video_id"] for r in rows], ["v1", "v2", "v3"])
        self.assertEqual(collect(self.folder, **self.options), rows)
        events = (self.folder / "events").read_text().splitlines()
        self.assertEqual(events.count("list:"), 2)
        self.assertEqual(events.count("download:v2"), 2)
        self.assertEqual(events.count("analyze:v2"), 2)
        self.assertEqual(events.count("download:v1"), 1)
        self.assertEqual(len(list(self.folder.glob("*.media"))), 3)
        for path in self.folder.iterdir():
            self.assertFalse(path.stat().st_mode & 0o077)
        manifest = (self.folder / "samples.json").read_text()
        self.assertEqual(json.loads(manifest), rows)
        self.assertNotIn("next-page", manifest)
        self.assertNotIn("media_file", manifest)
        self.assertNotIn("not-for-project", manifest)

    def test_stop_at_page_boundary_and_transfer(self):
        self.folder.mkdir(mode=0o700)
        # Simulate both adapters being ready immediately.
        ready = FAKE.replace('if video == "v2" and', 'if False and')
        self.exe.write_text("#!" + sys.executable + "\n" + ready)
        self.assertIsNone(collect(self.folder, **self.options, max_pages=1))
        self.assertFalse((self.folder / "samples.json").exists())
        import collect_profile
        from test_import_samples import Service
        service = Service()
        token_file = self.exe.parent / "private"
        token_file.write_text("x" * 48)
        token_file.chmod(0o600)
        args = ["collect_profile", "--directory", str(self.folder), "--authorized", "--submit",
                "--token-file", str(token_file)]
        for k, v in self.options.items():
            args.extend(["--" + k.replace("_", "-"), str(v)])
        with patch.object(sys, "argv", args), patch("import_samples.MCP", return_value=service):
            self.assertEqual(collect_profile.main(), 0)
            self.assertEqual(collect_profile.main(), 0)
        self.assertEqual(service.project["revision"], 2)
        self.assertEqual(len(service.project["samples"]), 3)

    def test_reject_bad_adapters_paths_and_sensitive_fields(self):
        video = dict(video_id="v1", likes=5, url="https://example.org/video/1")
        for bad in [dict(video, video_id="../../outside"), dict(video, token="x"),
                    dict(video, url=video["url"] + "?key=private"),
                    dict(video, url="https://example.org/token/private"),
                    dict(video, url="https://example.org/file.mp4")]:
            with self.assertRaises(ImportFailure):
                page_data({"items": [bad]}, [])
        with self.assertRaises(ImportFailure):
            page_data({"items": [], "next": "again"}, ["again"])
        for signals in [{"opening": "Bearer secret"}, {"cookie": "value"},
                        {"opening": "https://example.org/token"}]:
            with self.assertRaises(ImportFailure):
                observations({"signals": signals})
        self.exe.chmod(0o777)
        with self.assertRaises(ImportFailure):
            collect(self.folder, **self.options)
