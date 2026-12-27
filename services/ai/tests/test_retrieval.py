import unittest
from unittest.mock import patch
from uuid import uuid4

from app.index import cached, fingerprint
from app.retrieval import Search, rank


class RetrievalTests(unittest.TestCase):
    def test_confirmed_edges_override_text(self):
        data = {"query": "导入", "sources": {"A": "导入 [REQ-002]", "REQ-002": "历史", "B": "邮件", "C": "短信"}}
        self.assertEqual([item["code"] for item in rank(Search(**data, links=[]))], ["A"])
        links = [{"source": source, "target": target, "kind": "SOURCE"}
                 for source, target in [("B", "A"), ("C", "B"), ("D", "A"), ("B", "A")]]
        hits = rank(Search(**data, links=links))
        self.assertEqual([(item["code"], item["via"]) for item in hits], [("A", ""), ("B", "A")])
        self.assertEqual(len(rank(Search(**data, project="scoped"))), 1)

    def test_graph_is_visible_and_one_hop(self):
        sources = {"REQ-001": "导入成员 [REQ-999]", "REQ-002": "依赖 [REQ-001]",
                   "REQ-003": "引用 [REQ-002]"}
        search = Search(query="导入成员", sources=sources)
        self.assertEqual([r["code"] for r in rank(search)], ["REQ-001", "REQ-002"])
        self.assertEqual(rank(search)[1]["via"], "REQ-001")
        for mode in ("keyword", "vector"):
            self.assertEqual(len(rank(Search(query="导入成员", sources=sources, mode=mode))), 1)

    @patch("app.index.configured_dsn", return_value="test")
    @patch("app.index.connect")
    def test_cache_requires_both_version_and_content(self, connect, _dsn):
        search = Search(query="登录", sources={"A": "登录", "B": "新内容", "C": "旧版"},
                        project=str(uuid4()), versions={"A": 2, "B": 1, "C": 3})
        connect.return_value.__enter__.return_value.execute.return_value.fetchall.return_value = [
            ("A", 2, fingerprint("登录"), {"登录": 1}),
            ("B", 1, fingerprint("旧内容"), {"登录": 1}),
            ("C", 2, fingerprint("旧版"), {"登录": 1})]
        self.assertEqual(cached(search), {"A": {"登录": 1}})
        self.assertEqual(rank(search, cached(search)), rank(search))

    def test_empty_and_stable_order(self):
        self.assertEqual(rank(Search(query="  ", sources={"A": "测试"})), [])
        self.assertEqual(rank(Search(query="登录", sources={"B": "登录", "A": "登录"}, limit=1))[0]["code"], "A")
