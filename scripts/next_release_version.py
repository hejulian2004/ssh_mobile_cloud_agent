#!/usr/bin/env python3
"""Resolves the next monotonically increasing SemVer tag for Cloud Agent releases.

Reads the base `major.minor.patch` version from `VERSION` and increments the
patch component above the highest matching `v*` Git tag.
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable

STRICT_SEMVER_RE = re.compile(
    r"^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$"
)


@dataclass(frozen=True)
class ReleaseVersion:
    """Resolved SemVer release coordinates exported to CI jobs."""

    tag: str
    version: str
    build_number: int


def parse_version_file(content: str) -> tuple[int, int, int]:
    """Parses `(major, minor, patch)` from the VERSION file."""
    raw = content.strip()
    match = STRICT_SEMVER_RE.fullmatch(raw)
    if match is None:
        raise ValueError(f'Missing or invalid SemVer version in VERSION: "{raw}".')
    return int(match.group(1)), int(match.group(2)), int(match.group(3))


def resolve_next_release_version(
    version_text: str,
    existing_tags: Iterable[str],
    build_number: int = 1,
    override_version: str | None = None,
) -> ReleaseVersion:
    """Computes the next `v<major>.<minor>.<patch>` tag without mutating Git state."""
    if build_number < 1:
        raise ValueError(f"build_number must be at least 1, got {build_number}.")
    trimmed_tags = {tag.strip() for tag in existing_tags if tag.strip()}
    trimmed_override = (override_version or "").strip()
    if trimmed_override:
        match = STRICT_SEMVER_RE.fullmatch(trimmed_override)
        if match is None:
            raise ValueError(f'Invalid SemVer override: "{trimmed_override}".')
        version = f"{match.group(1)}.{match.group(2)}.{match.group(3)}"
        tag = f"v{version}"
        if tag in trimmed_tags:
            raise ValueError(f"Release tag {tag} already exists.")
        return ReleaseVersion(tag=tag, version=version, build_number=build_number)

    major, minor, patch = parse_version_file(version_text)
    line_re = re.compile(rf"^v{major}\.{minor}\.(0|[1-9][0-9]*)$")
    highest_patch = patch
    for tag in trimmed_tags:
        match = line_re.fullmatch(tag)
        if match is not None:
            highest_patch = max(highest_patch, int(match.group(1)))
    version = f"{major}.{minor}.{highest_patch + 1}"
    return ReleaseVersion(tag=f"v{version}", version=version, build_number=build_number)


def _load_tags(tags_file: str | None) -> list[str]:
    """Loads existing `v*` tags from a file or via `git tag -l v*`."""
    if tags_file:
        return Path(tags_file).read_text(encoding="utf-8").splitlines()
    result = subprocess.run(
        ["git", "tag", "-l", "v*"],
        check=True,
        capture_output=True,
        text=True,
    )
    return result.stdout.splitlines()


def main(argv: list[str] | None = None) -> int:
    """CLI entrypoint used by `.github/workflows/release.yml`."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version-file", default="VERSION")
    parser.add_argument("--tags-file", default=None)
    parser.add_argument("--build-number", type=int, default=1)
    parser.add_argument("--override", default="")
    parser.add_argument("--github-output", default="")
    args = parser.parse_args(argv)

    try:
        resolved = resolve_next_release_version(
            version_text=Path(args.version_file).read_text(encoding="utf-8"),
            existing_tags=_load_tags(args.tags_file),
            build_number=args.build_number,
            override_version=args.override,
        )
    except ValueError as exc:
        print(str(exc), file=sys.stderr)
        return 64

    lines = [
        f"tag={resolved.tag}",
        f"version={resolved.version}",
        f"build_number={resolved.build_number}",
    ]
    for line in lines:
        print(line)
    if args.github_output:
        with open(args.github_output, "a", encoding="utf-8") as handle:
            handle.write("\n".join(lines) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
