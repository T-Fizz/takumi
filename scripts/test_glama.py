import io
import json
import unittest
from pathlib import Path
from unittest.mock import patch

import glama


class GlamaBuild(unittest.TestCase):
    def setUp(self):
        self.asset = {"state": "uploaded", "name": "takumi_1.2.1_linux_amd64.tar.gz",
                      "digest": "sha256:" + "a" * 64}
        self.release = {"tag_name": "v1.2.1", "draft": False, "prerelease": False,
                        "assets": [self.asset]}
        self.api = {"releases/latest": self.release, "commits/v1.2.1": {"sha": "abc"},
                    "commits/main": {"sha": "abc"}}
        mock = patch.object(glama, "github", side_effect=self.api.__getitem__)
        mock.start()
        self.addCleanup(mock.stop)

    def test_versioned_download(self):
        version, url, digest = glama.stable_asset("amd64")
        self.assertEqual(version, "1.2.1")
        self.assertEqual(url, "https://github.com/T-Fizz/takumi/releases/download/v1.2.1/"
                              "takumi_1.2.1_linux_amd64.tar.gz")
        self.assertEqual(digest, self.asset["digest"])

    def test_reject_unreleased_and_off_main(self):
        for change in [{"draft": True}, {"prerelease": True}, {"tag_name": "v1.2.1-rc1"}]:
            with self.subTest(change=change), patch.dict(self.release, change):
                with self.assertRaisesRegex(ValueError, "stable release"):
                    glama.stable_asset("amd64")
        self.api["commits/main"]["sha"] = "def"
        with self.assertRaisesRegex(ValueError, "main commit"):
            glama.stable_asset("amd64")

    def test_reject_missing_or_duplicate_asset(self):
        for assets in [[], [self.asset, self.asset], [dict(self.asset, state="new")]]:
            self.release["assets"] = assets
            with self.assertRaisesRegex(ValueError, "one uploaded"):
                glama.stable_asset("amd64")

    @patch.object(glama, "install")
    def test_bad_digest_stops_before_extraction(self, install):
        with patch.object(glama, "urlopen", return_value=io.BytesIO(b"wrong archive")):
            with self.assertRaisesRegex(ValueError, "Checksum mismatch"):
                glama.install_stable("amd64")
        install.assert_not_called()


class Discovery(unittest.TestCase):
    def setUp(self):
        self.tools = [{"name": name, "description": "Example", "inputSchema": {"type": "object"}}
                      for name in sorted(glama.TOOLS)]

    def check(self, catalog, version="1.2.3"):
        info = {"name": "takumi", "version": version}
        replies = [
            {"id": 1, "result": {"serverInfo": info, "capabilities": {"tools": {}}}},
            {"id": 2, "result": {"tools": catalog}},
        ]
        output = "\n".join(map(json.dumps, replies))
        with patch("subprocess.check_output", return_value=output):
            glama.check_tools(Path("takumi"), "1.2.3")

    def test_server_version_matches_cli(self):
        self.check(self.tools)
        with self.assertRaisesRegex(ValueError, "Expected MCP server"):
            self.check(self.tools, version="0.1.0")

    def test_reject_partial_or_invalid_catalog(self):
        tools = self.tools
        for case, catalog in [
            ("missing", tools[:-1]),
            ("duplicate", tools + tools[:1]),
            ("empty description", [dict(tools[0], description=" ")] + tools[1:]),
            ("wrong schema", [dict(tools[0], inputSchema={"type": "string"})] + tools[1:]),
        ]:
            with self.subTest(case=case), self.assertRaisesRegex(ValueError, "tools:|definition"):
                self.check(catalog)
