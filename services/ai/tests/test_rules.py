import unittest

from app.agents.impact.rules import risk, seconds


class RuleTests(unittest.TestCase):
    def test_time_boundary(self):
        self.assertEqual(seconds("1 天 5 分钟 2 秒"), 86702)
        change = "邀请链接 2 小时后失效。"
        self.assertIsNone(risk(change, "新链接 1 小时 59 分 59 秒后应能使用。"))
        self.assertEqual(risk(change, "新链接 2 小时后应能使用。")[0], "CONFLICT")
        self.assertIsNone(risk(change, "3 小时后重发邀请并生成新链接。"))

    def test_quota_scope(self):
        change = "企业版每年含 300 次分析。"
        self.assertIsNone(risk(change, "企业版每月含 10 次分析。"))
        self.assertIsNone(risk(change, "基础版每年含 10 次分析。"))
        self.assertEqual(risk(change, "企业版每年含 100 次分析。")[0], "CONFLICT")
