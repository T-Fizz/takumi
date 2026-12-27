import json
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
import tempfile
import os
import subprocess
from pathlib import Path
import benchmark as b


class Pilot(unittest.TestCase):
    def setUp(self):
        self.meta = dict(schema=2, source="a"*40, harness="b"*40, run="1", cache="cold")
        self.models = [next(iter(b.MODELS))]
        self.rows = [dict(self.meta, model=m, scenario=s, language=l, repetition=i, arm=a,
                          fixture=b.digest(s, l), elapsed_ms=10, setup_ms=1, calls=1, correct=True,
                          status="pass", error=None, input_tokens=10, output_tokens=1, mcp=False)
                     for m, s, l, i, a in b.plan(self.models, 1)]

    def render(self):
        return b.report(self.rows, self.meta, self.models, 1)

    def test_matrix(self):
        self.assertIn("n=25", self.render())
        self.rows[1].update(correct=False, status="incorrect")
        self.assertIn("n=24", self.render())
        for change in [dict(source="bad"), dict(harness="bad"), dict(input_tokens=0),
                       dict(output_tokens=-1), dict(input_tokens=True), dict(elapsed_ms=0),
                       dict(status="excluded", error="timeout")]:
            with self.subTest(change=change), self.assertRaises(ValueError):
                self.rows[0] = dict(self.rows[0], **change)
                self.render()
            self.setUp()
        self.rows.pop()
        with self.assertRaises(ValueError):
            self.render()
        self.rows.append(self.rows[0])
        with self.assertRaises(ValueError):
            self.render()

    def test_missing_release(self):
        with self.assertRaises((ValueError, subprocess.CalledProcessError)):
            b.release("v999999.0.0")

    def test_abort(self):
        with patch.dict(os.environ, dict(ANTHROPIC_API_KEY="PRIVATE", TAG="v1.0.3", SOURCE="a"*40,
                                        GITHUB_SHA="b"*40, MODELS=self.models[0], TRIALS="1",
                                        CENTS="500", GITHUB_RUN_ID="42", GITHUB_RUN_ATTEMPT="1")):
            for failure in [HTTPError("private", 400, "PRIVATE", {}, None), TimeoutError("PRIVATE")]:
                with tempfile.TemporaryDirectory() as tmp, patch("benchmark.release", return_value="a"*40), \
                     patch("subprocess.check_output", side_effect=["b"*40,"image","c"*64]), \
                     patch("subprocess.run") as proc, patch("urllib.request.urlopen", side_effect=failure) as client:
                    proc.return_value.stdout = "task"
                    cwd = os.getcwd()
                    os.chdir(tmp)
                    self.addCleanup(os.chdir, cwd)
                    try:
                        Path("published.md").write_text("previous")
                        with self.assertRaises(SystemExit):
                            b.main()
                        self.assertEqual(client.call_count, 1)
                        self.assertFalse(Path("observations/proposal.md").exists())
                        self.assertEqual(Path("published.md").read_text(), "previous")
                        data = Path("observations/diagnostics.json").read_text()
                        self.assertNotIn("PRIVATE", data)
                        self.assertIn(json.loads(data)["error"], ["credit", "timeout"])
                    finally:
                        os.chdir(cwd)
        with self.assertRaisesRegex(ValueError, "budget"):
            b.Provider(1).call(self.models[0], [])
