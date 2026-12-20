import unittest

from app.agents.impact.references import references
from app.schemas.impact import Proposal


class ReferenceTests(unittest.TestCase):
    def test_bidirectional_references(self):
        proposal = Proposal(
            invitation=False, target="REQ-001", proposedDescription="引用 [REQ-002] 和 [REQ-003]",
            sources={"REQ-002": "回指 [REQ-001]", "REQ-003": "原文", "REQ-004": "[REQ-001]", "REQ-005": "[REQ-0010]"},
        )
        items = references(proposal)
        self.assertEqual([item["sourceId"] for item in items], ["REQ-002", "REQ-003", "REQ-004"])
        self.assertEqual(items[0]["quote"], "回指 [REQ-001]")
        self.assertTrue(all(item["kind"] == "REFERENCE" for item in items))
