import unittest

from app import answer


class Answers(unittest.TestCase):
    def test_answers(self):
        self.assertEqual([answer(p)[0] for p in ("/", "/health", "/x")], [200, 200, 404])
