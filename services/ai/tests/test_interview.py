import unittest

from pydantic import ValidationError

from app.api.routes.interviews import InterviewInput, next_question


class InterviewTest(unittest.TestCase):
    def test_single_missing_field(self):
        self.assertEqual(next_question(InterviewInput(goal="  ", rule="限制", test="结果"))["field"], "goal")
        result = next_question(InterviewInput(goal="导出报表", rule="", test="无权限时拒绝"))
        self.assertEqual(result["field"], "rule")
        self.assertIn("导出", result["question"])
        self.assertNotIn("preview", result)

    def test_numeric_boundary_is_only_a_hint(self):
        result = next_question(InterviewInput(goal="邀请", rule="最多 20 人", test=""))
        self.assertIn("21 人", result["hint"])
        result = next_question(InterviewInput(goal="邀请", rule="最多 20 人", test="超限时提示"))
        self.assertEqual(result["preview"]["criterion"], "超限时提示")
        self.assertNotIn("21 人", result["preview"]["decision"])

    def test_private_context_is_rejected(self):
        with self.assertRaises(ValidationError):
            InterviewInput(goal="规则", rule="", test="", notes="私人备注")
