import unittest

from pydantic import ValidationError

from app.api.routes.acceptance import AcceptanceInput, summarize
from app.workflows.acceptance import Evidence, assess


class AcceptanceTest(unittest.TestCase):
    def test_business_coverage(self):
        code = Evidence(kind="CODE", outcome="")
        test = Evidence(kind="TEST", outcome="SUCCESS")
        ci = Evidence(kind="CI", outcome="SUCCESS")
        self.assertEqual(assess([[ci]]), "CI_ONLY")
        self.assertEqual(assess([[code, ci]]), "CODE_ONLY")
        self.assertEqual(assess([[test, ci], [code]]), "PARTIAL")
        self.assertEqual(assess([[test, ci], [test]]), "TESTED")
        self.assertEqual(assess([[test], [Evidence(kind="CI", outcome="FAILURE")]]), "FAILED_CHECK")

    def test_unresolved_and_manual_records(self):
        data = AcceptanceInput(criteria=[[], [[Evidence(kind="TEST", outcome="")]],
                                         [[Evidence(kind="MANUAL", outcome="SUCCESS")]]])
        self.assertEqual(summarize(data), [{"index": 0, "signal": "EMPTY"},
                                           {"index": 1, "signal": "UNCERTAIN"},
                                           {"index": 2, "signal": "MANUAL_REVIEW"}])

    def test_private_fields_and_decisions_rejected(self):
        for entry in [{"kind": "PASS", "outcome": ""},
                      {"kind": "TEST", "outcome": "SUCCESS", "note": "敏感备注"}]:
            with self.assertRaises(ValidationError):
                AcceptanceInput(criteria=[[[entry]]])
