import base64
import json
import os
import unittest
from unittest.mock import patch

import publisher


class Homebrew(unittest.TestCase):
    def setUp(self):
        self.files = {
            f"takumi_1.1.0_{platform}.tar.gz": str(index) * 64
            for index, platform in enumerate(("darwin_arm64", "darwin_amd64", "linux_arm64", "linux_amd64"))
        }

    def test_one_formula(self):
        recipe = publisher.homebrew_formula("v1.1.0", self.files).decode()
        self.assertIn('version "1.1.0"', recipe)
        for name, digest in self.files.items():
            self.assertIn(f'/download/v1.1.0/{name}"\n      sha256 "{digest}"', recipe)
        self.assertEqual(recipe.count("depends_on"), 1)
        self.assertIn('head do\n    url "https://github.com/T-Fizz/takumi.git", branch: "dev"\n'
                      '    depends_on "go" => :build\n  end', recipe)
        self.assertIn('if head?', recipe)
        self.assertIn('bin.install "takumi"', recipe)
        self.assertNotIn("takumi-beta", recipe)
        self.assertNotIn("install_symlink", recipe)

    def test_bad_release(self):
        with self.assertRaises(ValueError):
            publisher.homebrew_formula("v1.1.0-beta.1", self.files)
        name = next(iter(self.files))
        for digest in ("", "g" * 64, "a" * 63):
            with self.assertRaisesRegex(RuntimeError, "checksum"):
                publisher.homebrew_formula("v1.1.0", {**self.files, name: digest})
        del self.files[name]
        with self.assertRaisesRegex(RuntimeError, "checksum"):
            publisher.homebrew_formula("v1.1.0", self.files)

    @patch.dict(os.environ, GITHUB_REF="refs/heads/main", GITHUB_ACTIONS="true", GITHUB_REPOSITORY="T-Fizz/takumi")
    @patch("publisher.gh")
    def test_tap_update_and_retry(self, gh):
        api = publisher.GitHub()
        api.files["v1.1.0"] = self.files
        def response(content):
            return json.dumps(dict(sha="old", content=base64.b64encode(content).decode()))

        old = response(b'  version "1.0.3"')
        desired = publisher.homebrew_formula("v1.1.0", self.files)
        current = response(desired)
        gh.side_effect = [old, b"", current, current]
        api.tap("v1.1.0")
        api.tap("v1.1.0")
        writes = [call for call in gh.call_args_list if "PUT" in call.args]
        self.assertEqual(len(writes), 1)
        self.assertIn("repos/T-Fizz/homebrew-tap/contents/Formula/takumi.rb", writes[0].args)
        payload = json.loads(writes[0].kwargs["data"])
        self.assertEqual(payload["sha"], "old")
        self.assertEqual(base64.b64decode(payload["content"]), desired)
