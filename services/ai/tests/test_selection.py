import unittest

from pydantic import ValidationError

from app.api.routes.documents import Selection, preview


class SelectionTest(unittest.TestCase):
    def test_polish_preserves_constraints(self):
        result = preview(Selection(action="polish", text="  [REQ-008]  不得超过  24 小时 "))
        self.assertEqual(result["description"], "[REQ-008] 不得超过 24 小时。")
        self.assertEqual(result["acceptanceCriteria"], [])

    def test_explicit_checks_only(self):
        result = preview(Selection(action="extract", text="允许重试。验收标准：次数不超过 3 次；失败时提示原因"))
        self.assertEqual(result["title"], "允许重试")
        self.assertEqual(result["description"], "允许重试。")
        self.assertEqual(result["acceptanceCriteria"], ["次数不超过 3 次。", "失败时提示原因。"])
        self.assertEqual(preview(Selection(action="extract", text="允许重试"))["acceptanceCriteria"], [])

    def test_input_boundaries(self):
        for text in ("   ", "字" * 4001):
            with self.assertRaises(ValidationError):
                Selection(action="propose", text=text)
        with self.assertRaises(ValidationError):
            Selection(action="extract", text="内容", document="整份文档")
