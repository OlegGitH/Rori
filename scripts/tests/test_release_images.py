"""Security boundaries for the production image and credential-free test image."""
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]


class RuntimeImageTests(unittest.TestCase):
    def test_external_bases_are_digest_pinned(self):
        dockerfile = (ROOT / 'Dockerfile').read_text()
        for base in re.findall(r'^FROM (?:--platform=\S+ )?(\S+)', dockerfile, re.M):
            if base in {'build', 'source', 'runtime-base'}:
                continue
            self.assertRegex(base, r'@sha256:[a-f0-9]{64}$')

    def test_mock_is_only_in_the_explicit_test_target(self):
        dockerfile = (ROOT / 'Dockerfile').read_text()
        production = dockerfile.split('FROM runtime-base AS production\n')[1]
        self.assertNotIn('mockopenai', production)
        self.assertNotIn('FROM ', production)  # Default target remains production.
        self.assertIn('COPY --from=mock-build /out/mockopenai /app/mockopenai', dockerfile)
        self.assertIn('FROM runtime-base AS integration-test', dockerfile)
        compose = (ROOT / 'compose.test.yaml').read_text()
        self.assertIn('image: rori-integration-mock:${RORI_TEST_IMAGE_TAG:-local}', compose)
        self.assertIn('target: integration-test', compose)
        self.assertIn('entrypoint: [/app/mockopenai]', compose)


if __name__ == '__main__':
    unittest.main()
