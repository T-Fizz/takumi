import os
import subprocess
import tempfile
import unittest
from unittest.mock import patch
from pathlib import Path
import release as r


class Fake:
    def __init__(self):
        self.tags={}
        self.assets={}
        self.formulas=set()
        self.calls=[]
        self.fail=""

    def check(self, sha):
        self.calls.append(("check",sha))
        if self.fail=="checks":
            raise ValueError("CI failed")

    def target(self,tag):
        return self.tags.get(tag)

    def tag(self,tag,sha):
        assert tag not in self.tags
        self.tags[tag]=sha

    def complete(self,tag,sha):
        return self.assets.get(tag)==5

    def resume(self,tag,sha):
        self.calls.append(("upload",tag))
        self.assets[tag]=2 if self.fail=="partial" else 5

    def tap(self,tag):
        if self.fail=="tap":
            raise ValueError("tap failed")
        self.formulas.add(tag)


class TestPlanner(unittest.TestCase):
    def setUp(self):
        temp=tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        before=Path.cwd()
        os.chdir(temp.name)
        self.addCleanup(os.chdir,before)
        r.git("init","-b","main")
        r.git("config","user.name","Fixture")
        r.git("config","user.email","test@example.invalid")
        r.git("config","commit.gpgsign","false")
        self.base=self.commit("base")
        r.git("tag","v1.0.3")

    def commit(self,title):
        r.git("commit","--allow-empty","-m",title)
        return r.git("rev-parse","HEAD")

    def test_unrecognized_snapshot(self):
        r.git("tag", "-d", "v1.0.3")
        copy = self.commit("Release v1.0.3")
        tip = self.commit("feat: add pipelines (v1.1.0)")
        with self.assertRaises(ValueError):
            r.plan(None, tip)
        with self.assertRaises(ValueError):
            r.plan(copy, tip)

    def test_tagless_rewrite(self):
        r.git("tag", "-d", "v1.0.3")
        tip = self.commit("feat: add pipelines (v1.1.0)")
        with patch.object(r, "REWRITTEN_CUTOVER", self.base):
            self.assertEqual(r.plan(None, self.base), [])
            row, = r.plan(None, tip)
            self.assertEqual((row["target"], row["next"]), (tip, "v1.1.0"))
            self.assertEqual(r.git("tag"), "")
            r.git("tag", "v1.1.0", tip)
            later = self.commit("fix: repair cache (v1.1.1)")
            self.assertEqual([item["next"] for item in r.plan(None, later)],
                             ["v1.1.0", "v1.1.1"])
            self.assertEqual(r.plan(tip, later)[0]["next"], "v1.1.1")

    def test_rewrite_with_historical_tags(self):
        r.git("switch", "--orphan", "rewritten")
        rewritten = self.commit("Release v1.0.3")
        tip = self.commit("feat: add pipelines (v1.1.0)")
        with patch.object(r, "REWRITTEN_CUTOVER", rewritten):
            with self.assertRaisesRegex(ValueError, "conflicting historical tag"):
                r.plan(None, tip)
            with patch.object(r, "ORIGINAL_V103", self.base):
                self.assertEqual(r.plan(None, tip)[0]["next"], "v1.1.0")
                r.git("tag", "v1.0.4", rewritten)
                with self.assertRaisesRegex(ValueError, "unexpected version"):
                    r.plan(None, tip)

    def test_release_pr(self):
        title = "fix(cache): preserve paths (v1.0.4)"
        tip = self.commit(title)
        with patch.object(r, "REWRITTEN_CUTOVER", self.base):
            self.assertEqual(r.check_release_pr(self.base, tip, title, ""), "v1.0.4")
            for other, body in [(title + " edited", ""), (title, "BREAKING CHANGE: new CLI")]:
                with self.assertRaises(ValueError):
                    r.check_release_pr(self.base, tip, other, body)
            extra = self.commit("feat: add status (v1.1.0)")
            with self.assertRaisesRegex(ValueError, "one commit"):
                r.check_release_pr(self.base, extra, "feat: add status (v1.1.0)", "")

    def test_release_subject(self):
        with patch.object(r, "REWRITTEN_CUTOVER", self.base):
            for title in ("feat: add graph", "feat: add graph (v1.0.4)", "docs: guide (v1.0.4)"):
                with self.subTest(title=title), self.assertRaises(ValueError):
                    r.plan(None, self.commit(title))
                r.git("switch", "--quiet", "--detach", self.base)
            tip = self.commit("feat: add graph (v1.1.0) (#17)")
            self.assertEqual(r.plan(None, tip)[0]["next"], "v1.1.0")

    def test_bumps(self):
        for title,expected in [("docs: explain",None),("fix: broken","v1.0.4"),("feat(ui): color","v1.1.0"),
                               ("chore!: replace","v2.0.0"),("docs: change\n\nBREAKING CHANGE: removed flag","v2.0.0")]:
            with self.subTest(title=title):
                self.assertEqual(r.plan(self.base,self.commit(title))[0]["next"],expected)
                self.base=r.git("rev-parse","HEAD")
        for bad in ["unknown: change","feat()!: no","fix: ","Feature"]:
            with self.assertRaises(ValueError):
                r.bump(bad,"")

    def test_conflicts(self):
        r.git("switch","-c","side")
        other=self.commit("feat: unrelated")
        r.git("tag","v9.0.0")
        r.git("switch","main")
        tip=self.commit("fix: patch")
        self.assertEqual(r.plan(self.base,tip)[0]["next"],"v1.0.4")
        r.git("tag","v1.0.4",other)
        with self.assertRaises(ValueError):
            r.plan(self.base,tip)
        r.git("tag","-d","v1.0.3")
        with self.assertRaises(ValueError):
            r.plan(self.base,tip)

    def test_resume(self):
        first=self.commit("fix: first")
        last=self.commit("feat: second")
        before=r.git("rev-list","HEAD")
        rows=r.plan(self.base,last)
        self.assertEqual([x["next"] for x in rows],["v1.0.4","v1.1.0"])
        fake=Fake()
        for error in ["checks","partial","tap"]:
            fake.fail=error
            with self.assertRaises(ValueError):
                r.reconcile(rows,fake)
            self.assertNotIn("v1.1.0",fake.tags)
            if error=="checks":
                self.assertFalse(fake.tags)
                fake.tags["v1.0.4"]=first
                r.git("tag","v1.0.4",first)
                self.assertEqual(r.plan(self.base,last)[0]["pending"],"verify-assets-and-tap")
        fake.fail=""
        r.reconcile(rows,fake)
        calls=fake.calls.copy()
        r.reconcile(rows,fake)
        self.assertEqual(calls,fake.calls)
        self.assertEqual(fake.formulas,{"v1.0.4","v1.1.0"})
        self.assertEqual(before,r.git("rev-list","HEAD"))
        fake.tags["v1.0.4"]=last
        with self.assertRaises(ValueError):
            r.reconcile(rows,fake)
