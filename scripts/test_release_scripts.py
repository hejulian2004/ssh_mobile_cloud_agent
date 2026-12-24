#!/usr/bin/env python3
"""Unit tests for Cloud Agent SemVer release version and Chinese release notes scripts."""

from __future__ import annotations

import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

from generate_release_notes import ReleaseNotesMetadata, build_release_notes
from next_release_version import parse_version_file, resolve_next_release_version


class CloudAgentReleaseScriptsTest(unittest.TestCase):
    """Covers SemVer progression, overrides, validation errors, and release note content."""

    def test_parse_and_increment(self) -> None:
        self.assertEqual(parse_version_file("0.1.0\n"), (0, 1, 0))
        resolved = resolve_next_release_version("0.1.0", ["v0.1.1", "v0.1.9"], build_number=3)
        self.assertEqual(resolved.tag, "v0.1.10")
        self.assertEqual(resolved.build_number, 3)

    def test_override_validation(self) -> None:
        self.assertEqual(
            resolve_next_release_version("0.1.0", [], override_version="v0.2.0").tag, "v0.2.0"
        )
        with self.assertRaises(ValueError):
            resolve_next_release_version("0.1.0", ["v0.2.0"], override_version="0.2.0")

    def test_release_notes_include_binaries_and_ghcr(self) -> None:
        notes = build_release_notes(
            ReleaseNotesMetadata(
                tag="v0.1.1",
                version="0.1.1",
                build_number=2,
                target_sha="abcdef1234567890",
                pr_number="1",
                pr_title="chore: split cloud agent",
            ),
            [("1234567890ab", "fix(agentgw): harden nonce expiry")],
        )
        self.assertIn("ssh_mobile_cloud_agent-v0.1.1-linux-amd64.tar.gz", notes)
        self.assertIn("ghcr.io/hejulian2004/ssh_mobile_cloud_agent_gateway:v0.1.1", notes)
        self.assertIn("ghcr.io/hejulian2004/ssh_mobile_cloud_agent_orchestrator:v0.1.1", notes)
        self.assertIn("ghcr.io/hejulian2004/ssh_mobile_cloud_agent_sandbox:v0.1.1", notes)
        self.assertIn("**agentgw**: harden nonce expiry", notes)


if __name__ == "__main__":
    unittest.main()
