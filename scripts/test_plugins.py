"""Validate each marketplace path from the repo root to the shared package."""
import json
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]
PLUGIN = ROOT / "plugins/takumi"


class PluginTests(unittest.TestCase):
    def test_marketplace_entries(self):
        catalogs = {
            "codex": ".agents/plugins",
            "claude": ".claude-plugin",
            "cursor": ".cursor-plugin",
        }
        versions = set()
        for client, directory in catalogs.items():
            with self.subTest(client=client):
                catalog = json.loads((ROOT / directory / "marketplace.json").read_text())
                self.assertEqual(catalog["name"], "takumi-plugins")
                entry, = [p for p in catalog["plugins"] if p["name"] == "takumi"]
                source = entry["source"]
                if client == "codex":
                    self.assertEqual(source["source"], "local")
                    source = source["path"]
                self.assertEqual(ROOT / source, PLUGIN)

                path = PLUGIN / f".{client}-plugin/plugin.json"
                manifest = json.loads(path.read_text())
                self.assertEqual(manifest["name"], entry["name"])
                self.assertEqual(PLUGIN / manifest["mcpServers"], PLUGIN / "mcp.json")
                skills = PLUGIN / manifest.get("skills", "./skills")
                self.assertTrue((skills / "takumi/SKILL.md").is_file())
                versions.add(manifest["version"])
        self.assertEqual(len(versions), 1, versions)
