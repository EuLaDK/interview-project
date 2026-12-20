import unittest

from app.agents.impact.analyze import analyze
from app.schemas.impact import Proposal


class ImpactTest(unittest.TestCase):
    def test_sources(self):
        sources = {
            "REQ-012": "此链接 7 天内有效",
            "REQ-015": "48 小时后重发原链接",
            "REQ-018": "72 小时后管理员可重新发送邀请",
            "REQ-022": "每 7 天发送项目报表",
        }
        findings = analyze(Proposal(proposedDescription="新发邀请链接有效期为 24 小时。", sources=sources))
        self.assertEqual({item['sourceId']: item['kind'] for item in findings}, {
            'REQ-012': 'CONFLICT', 'REQ-015': 'CONFLICT', 'REQ-018': 'UNCERTAIN',
        })
        for item in findings:
            self.assertEqual(item['quote'], sources[item['sourceId']])

    def test_unsupported_proposal(self):
        with self.assertRaises(ValueError):
            analyze(Proposal(proposedDescription="取消邀请限制", sources={}))

    def test_extension_keeps_confirmed_rules(self):
        sources = {"REQ-012": "此链接 12 小时内有效", "REQ-015": "48 小时后生成并发送新链接"}
        changes = analyze(Proposal(proposedDescription="新发邀请链接有效期为 24 小时。", sources=sources))
        self.assertIn("延长", changes[0]["reason"])
        self.assertEqual(changes[1]["kind"], "CLARIFIED")
