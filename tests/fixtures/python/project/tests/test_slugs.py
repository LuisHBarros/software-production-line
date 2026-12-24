import unittest

import slugs


class SlugifyTest(unittest.TestCase):
    def test_joins_words_with_dashes(self):
        self.assertEqual(slugs.slugify("Hello,  big World"), "hello-big-world")


if __name__ == "__main__":
    unittest.main()
