import tempfile
import unittest
from pathlib import Path
import importlib.util

spec=importlib.util.spec_from_file_location("takumi_site",Path(__file__).with_name("site.py"))
site=importlib.util.module_from_spec(spec)
spec.loader.exec_module(site)


class SiteTests(unittest.TestCase):
    def test_navigation(self):
        wiki = site.generate()
        linked = set(site.LINK.findall(wiki["Home.md"]))
        for path in (site.ROOT / "docs").glob("*/*.md"):
            self.assertIn(site.title(path.relative_to(site.ROOT)), linked)
        self.assertIn("Examples-Quickstart-Readme", linked)
        self.assertNotIn("docs/user/", wiki["Home.md"])
        self.assertIn("[`takumi mcp serve`](Docs-User-Commands-Takumi-Mcp-Serve)",
                      wiki["Docs-User-Commands.md"])
        self.assertEqual(wiki["AI-Agent-Setup.md"], wiki["Docs-User-Ai-Skills.md"])

    def test_sync(self):
        with tempfile.TemporaryDirectory() as tmp:
            wiki=Path(tmp)
            manual=wiki/"Notes.md"
            manual.write_text("owner")
            site.sync(wiki,{"Old.md":"a","Kept.md":"b"})
            first=(wiki/site.MANIFEST).read_bytes()
            site.sync(wiki,{"Old.md":"a","Kept.md":"b"})
            self.assertEqual(first,(wiki/site.MANIFEST).read_bytes())
            site.sync(wiki,{"New.md":"a"})
            self.assertFalse((wiki/"Old.md").exists())
            self.assertFalse((wiki/"Kept.md").exists())
            self.assertEqual(manual.read_text(),"owner")
            for changes in [{"notes.md":"b"},{"Notes.md":"b"},{"New.md":"a","new.md":"b"},{"../bad.md":"a"}]:
                with self.assertRaises(ValueError):
                    site.sync(wiki,changes)
            (wiki/"New.md").write_text("manual edit")
            with self.assertRaises(ValueError):
                site.sync(wiki,{})
            self.assertEqual((wiki/"New.md").read_text(),"manual edit")

    def test_source(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            paths=["README.md","examples/quickstart/README.md"]
            paths.extend(str(p.relative_to(site.ROOT)) for p in (site.ROOT/"docs").rglob("*.md"))
            for name in paths:
                path=root/name
                path.parent.mkdir(exist_ok=True,parents=True)
                path.write_text("# Local\n\nFixture.\n")
            site.generate(root)
            for fragment in ("missing.md","#no-heading","../escape"):
                (root/"README.md").write_text(f"[bad]({fragment})")
                with self.assertRaises(ValueError):
                    site.generate(root)
            (root/"README.md").write_text("# OK\n\nFixture.\n")
            (root/"docs/user/commands/takumi-affected.md").write_text("# Conflict")
            with self.assertRaises(ValueError):
                site.generate(root)

    def test_site(self):
        html=site.landing()
        from html.parser import HTMLParser
        from urllib.parse import urljoin
        class Links(HTMLParser):
            def handle_starttag(self,tag,attrs):
                for k,v in attrs:
                    if k == "property" and v == "og:description":
                        self.description = dict(attrs)["content"]
                    if k=="href":
                        resolved=urljoin("https://example.org/takumi/",v)
                        if not (resolved.startswith(site.REPO) or resolved=="https://example.org/takumi/#demo"):
                            raise ValueError(v)
                        if "/main/" in resolved:
                            assert (site.ROOT/resolved.partition("/main/")[2]).exists(),resolved
        page = Links()
        page.feed(html)
        self.assertTrue(page.description)
        self.assertNotIn("**", page.description)
        self.assertNotIn("`", page.description)
        self.assertIn("sh examples/quickstart/demo.sh", html)
        self.assertIn("With Takumi installed", html)
        self.assertNotIn("go build", html)
        self.assertIn("other stayed cached", html)
        for expected in ("viewport","focus-visible","og:title","og:description","og:image","id=\"demo\"","<h1>"):
            self.assertIn(expected,html)
