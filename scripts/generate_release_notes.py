#!/usr/bin/env python3
"""Generates structured Chinese GitHub Release Notes for ssh_mobile_cloud_agent."""

from __future__ import annotations

import argparse
import re
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable

CONVENTIONAL_RE = re.compile(r"^([a-zA-Z]+)(?:\(([^)]+)\))?!?:\s*(.+)$")


@dataclass(frozen=True)
class ReleaseNotesMetadata:
    """Release metadata rendered in the generated Markdown notes."""

    tag: str
    version: str
    build_number: int
    target_sha: str
    previous_tag: str | None = None
    pr_number: str | None = None
    pr_title: str | None = None


def classify_commit(subject: str) -> tuple[str, str]:
    """Classifies a commit subject into `(bucket, formatted_label)`."""
    trimmed = subject.strip()
    match = CONVENTIONAL_RE.fullmatch(trimmed)
    if match is None:
        return "other", trimmed
    commit_type = match.group(1).lower()
    scope = (match.group(2) or "").strip()
    summary = match.group(3).strip()
    label = f"**{scope}**: {summary}" if scope else summary
    if commit_type == "feat":
        return "added", label
    if commit_type == "fix":
        return "fixed", label
    return "other", label


def _is_merge_subject(subject: str) -> bool:
    """Returns True for Git-generated merge titles omitted from notes."""
    return subject.startswith("Merge pull request #") or subject.startswith("Merge branch ")


def _append_section(lines: list[str], heading: str, items: list[str]) -> None:
    """Appends a Markdown section when `items` is non-empty."""
    if not items:
        return
    lines.extend(["", heading, *items])


def build_release_notes(
    meta: ReleaseNotesMetadata,
    commits: Iterable[tuple[str, str]],
) -> str:
    """Formats Chinese release notes summarizing commits, binaries, and GHCR images."""
    added: list[str] = []
    fixed: list[str] = []
    other: list[str] = []
    seen: set[str] = set()

    def record(sha: str, subject: str) -> None:
        clean = subject.strip()
        if not clean or _is_merge_subject(clean) or clean in seen:
            return
        seen.add(clean)
        bucket, label = classify_commit(clean)
        bullet = f"- {label} (`{sha[:8]}`)"
        if bucket == "added":
            added.append(bullet)
        elif bucket == "fixed":
            fixed.append(bullet)
        else:
            other.append(bullet)

    for sha, subject in commits:
        record(sha, subject)
    if not (added or fixed or other) and (meta.pr_title or "").strip():
        record(meta.target_sha, meta.pr_title or "")

    lines = [f"## ssh_mobile_cloud_agent {meta.tag}"]
    _append_section(lines, "### 新增内容", added)
    _append_section(lines, "### 问题修复", fixed)
    _append_section(lines, "### 其他变更", other)

    pr_number = (meta.pr_number or "").strip()
    pr_title = (meta.pr_title or "").strip()
    if pr_number and pr_title:
        _append_section(lines, "### 关联 PR", [f"- #{pr_number} {pr_title}"])

    info = [
        f"- 版本：`{meta.version}+{meta.build_number}`",
        f"- 提交：`{meta.target_sha}`",
    ]
    if (meta.previous_tag or "").strip():
        info.append(f"- 基线版本：`{meta.previous_tag.strip()}`")
    info.extend([
        f"- 二进制产物：`ssh_mobile_cloud_agent-{meta.tag}-linux-amd64.tar.gz`、`ssh_mobile_cloud_agent-{meta.tag}-linux-arm64.tar.gz`（含 `agent-gateway`、`sandbox-orchestrator`，校验：`sha256sum -c SHA256SUMS.txt`）",
        f"- 容器镜像：`ghcr.io/hejulian2004/ssh_mobile_cloud_agent_gateway:{meta.tag}`、`ghcr.io/hejulian2004/ssh_mobile_cloud_agent_orchestrator:{meta.tag}`、`ghcr.io/hejulian2004/ssh_mobile_cloud_agent_sandbox:{meta.tag}`（另同步 `:latest`）",
    ])
    _append_section(lines, "### 构建与产物说明", info)
    return "\n".join(lines) + "\n"


def _find_previous_tag(target_sha: str) -> str | None:
    """Finds the latest reachable `v*` tag before `target_sha`."""
    result = subprocess.run(
        ["git", "describe", "--tags", "--abbrev=0", "--match", "v*", f"{target_sha}^"],
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        return None
    return result.stdout.strip() or None


def _parse_commit_lines(lines: Iterable[str]) -> list[tuple[str, str]]:
    """Parses tab-separated `<sha>\\t<subject>` commit lines."""
    commits: list[tuple[str, str]] = []
    for raw in lines:
        line = raw.rstrip("\r\n")
        if "\t" not in line:
            continue
        sha, subject = line.split("\t", 1)
        if sha:
            commits.append((sha, subject))
    return commits


def _load_commits(
    target_sha: str,
    pr_base_sha: str,
    commits_file: str | None,
) -> tuple[str | None, list[tuple[str, str]]]:
    """Loads release commits from a fixture file or Git log."""
    if commits_file:
        return None, _parse_commit_lines(Path(commits_file).read_text(encoding="utf-8").splitlines())
    previous_tag = _find_previous_tag(target_sha)
    base = previous_tag or pr_base_sha.strip()
    cmd = (
        ["git", "log", "--no-merges", "--format=%H\t%s", f"{base}..{target_sha}"]
        if base
        else ["git", "log", "--no-merges", "-n", "20", "--format=%H\t%s", target_sha]
    )
    result = subprocess.run(cmd, check=True, capture_output=True, text=True)
    return previous_tag, _parse_commit_lines(result.stdout.splitlines())


def main(argv: list[str] | None = None) -> int:
    """CLI entrypoint used by `.github/workflows/release.yml`."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build-number", type=int, required=True)
    parser.add_argument("--target-sha", required=True)
    parser.add_argument("--pr-number", default="")
    parser.add_argument("--pr-title", default="")
    parser.add_argument("--pr-base-sha", default="")
    parser.add_argument("--commits-file", default=None)
    parser.add_argument("--output", default="")
    args = parser.parse_args(argv)

    previous_tag, commits = _load_commits(args.target_sha, args.pr_base_sha, args.commits_file)
    notes = build_release_notes(
        ReleaseNotesMetadata(
            tag=args.tag,
            version=args.version,
            build_number=args.build_number,
            target_sha=args.target_sha,
            previous_tag=previous_tag,
            pr_number=args.pr_number,
            pr_title=args.pr_title,
        ),
        commits,
    )
    if args.output:
        Path(args.output).write_text(notes, encoding="utf-8")
    else:
        sys.stdout.write(notes)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
