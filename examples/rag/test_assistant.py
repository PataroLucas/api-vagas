import unittest
from assistant import answer, retrieve


class RagTest(unittest.TestCase):
    def test_retrieval(self):
        jobs = [{"ID": 1, "Role": "Java developer"}, {"ID": 2, "Role": "Go developer"}]
        self.assertEqual(2, retrieve("Go", jobs)[0]["id"])

    def test_generation_with_sources(self):
        def fake(url, body):
            self.assertIn('"id": 2', body["prompt"])
            return {"response": "Vaga 2"}
        result = answer("Go", [{"ID": 2, "Role": "Go developer"}], "demo", fake)
        self.assertEqual("Vaga 2", result["answer"])
        self.assertEqual(2, result["sources"][0]["id"])

    def test_no_match(self):
        self.assertEqual([], answer("Rust", [{"Role": "Java"}], "demo")["sources"])


if __name__ == "__main__":
    unittest.main()
