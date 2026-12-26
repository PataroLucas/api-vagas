import unittest
from urllib.parse import parse_qs, urlparse
from assistant import answer, fetch_openings, retrieve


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

    def test_missing_values_do_not_create_search_terms(self):
        self.assertEqual([], retrieve("none", [{"ID": 4, "Location": None, "Remote": None}]))

    def test_fetch_openings_follows_cursor_until_null(self):
        requests = []

        def fetch(url):
            requests.append(url)
            if "cursor=" not in url:
                return {"data": [{"ID": 9, "Role": "Go"}], "next_cursor": "9"}
            return {"data": [{"ID": 6, "Role": "Engineer"}], "next_cursor": None}

        jobs = fetch_openings("http://api.example", fetch)
        self.assertEqual([9, 6], [job["ID"] for job in jobs])
        self.assertEqual(2, len(requests))

    def test_fetch_openings_stops_for_legacy_response_without_cursor(self):
        calls = []

        def fetch(url):
            calls.append(url)
            return {"data": [{"ID": 1}]}

        self.assertEqual([{"ID": 1}], fetch_openings("http://api.example", fetch))
        self.assertEqual(1, len(calls))

    def test_fetch_openings_rejects_cursor_cycle(self):
        calls = []

        def fetch(url):
            calls.append(url)
            return {"data": [], "next_cursor": "9"}

        with self.assertRaisesRegex(ValueError, "cursor cycle"):
            fetch_openings("http://api.example", fetch)
        self.assertEqual(2, len(calls))

    def test_fetch_openings_preserves_search_filters_on_every_page(self):
        requests = []

        def fetch(url):
            requests.append(url)
            if len(requests) == 1:
                return {"data": [{"ID": 9}], "next_cursor": "9"}
            return {"data": [{"ID": 6}], "next_cursor": None}

        jobs = fetch_openings("http://api.example", fetch, q="go & platform", match="all", source="greenhouse")
        self.assertEqual([9, 6], [job["ID"] for job in jobs])
        first = parse_qs(urlparse(requests[0]).query)
        second = parse_qs(urlparse(requests[1]).query)
        expected = {"limit": ["100"], "q": ["go & platform"], "match": ["all"], "source": ["greenhouse"]}
        self.assertEqual(expected, first)
        self.assertEqual({**expected, "cursor": ["9"]}, second)
        self.assertIn("q=go+%26+platform", requests[0])

    def test_fetch_openings_rejects_match_without_q_before_fetch(self):
        calls = []
        with self.assertRaisesRegex(ValueError, "requires --q"):
            fetch_openings("http://api.example", lambda url: calls.append(url), match="all")
        self.assertEqual([], calls)


if __name__ == "__main__":
    unittest.main()
