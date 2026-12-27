"""Negative controls for required CI gates."""
import hashlib
import tempfile
import unittest
from pathlib import Path

import archives


class Gates(unittest.TestCase):
    def test_native_artifacts(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)
            checks=root/"checksums.txt"
            checks.write_text("")
            with self.assertRaises(ValueError):
                archives.check(root)
            bad=root/"takumi_1.0.3_linux_amd64.tar.gz"
            bad.write_bytes(b"broken")
            checks.write_text("0"*64+"  "+bad.name)
            with self.assertRaises(ValueError):
                archives.check(root)
            checks.write_text(hashlib.sha256(bad.read_bytes()).hexdigest()+"  "+bad.name)
            import tarfile
            with self.assertRaises(tarfile.ReadError):
                archives.check(root)

    def test_required_results(self):
        ci=Path(".github/workflows/ci.yml").read_text()
        self.assertIn("if: always()",ci)
        self.assertIn("needs: [quality, native]",ci)
        self.assertNotIn("secrets.",ci)
        self.assertNotIn("continue-on-error",ci)
        self.assertIn('test "$QUALITY" = success && test "$NATIVE" = success',ci)
        for result in ("failure","cancelled","skipped"):
            import subprocess
            for pair in [(result,"success"),("success",result)]:
                self.assertNotEqual(subprocess.call(["sh","-c",'test "$QUALITY" = success && test "$NATIVE" = success'],
                                                    env=dict(QUALITY=pair[0],NATIVE=pair[1])),0)
