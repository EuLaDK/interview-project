import unittest

from app.agents.planning.planning import suggest_plan


class PlanningTest(unittest.TestCase):
    def test_each_check_keeps_source(self):
        plan = suggest_plan("邀请", "发送邮件", ["无权访问", "过期后提示", "超时后重试"])
        self.assertEqual([check["index"] for check in plan["checks"]], [0, 1, 2])
        self.assertEqual([check["title"].split(" · ")[0] for check in plan["checks"]],
                         ["验证权限", "验证边界", "验证异常处理"])

    def test_description_fallback_and_length(self):
        plan = suggest_plan("标题" * 80, "中文很长" * 300, [])
        self.assertEqual(len(plan["checks"]), 1)
        self.assertEqual(len(plan["implementation"]), 160)
        self.assertEqual(len(plan["checks"][0]["title"]), 160)
