"""Exercise the installed-shape helpers with local content and no gws executable."""

from __future__ import annotations

import hashlib
import io
import json
import os
import subprocess
import sys
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from types import ModuleType

import pytest

from repo_helpers import ROOT, load_script, run_script

SCRIPTS = ROOT / "skills/gws/scripts"
_MODS: dict[str, ModuleType] = {}


def _mod(name: str) -> ModuleType:
    if name not in _MODS:
        _MODS[name] = load_script(f"gws_helper_{name}", SCRIPTS / f"{name}.py")
    return _MODS[name]


def run_helper(
    tmp_path: Path, name: str, content: str, *args: str, stdin: bool = False, as_subprocess: bool = False
) -> subprocess.CompletedProcess[str]:
    source = tmp_path / "content.txt"
    source.write_text(content, encoding="utf-8")
    argv = ["-" if stdin else str(source), *args]
    if as_subprocess:
        return run_script(
            SCRIPTS / f"{name}.py",
            *argv,
            input_text=content if stdin else None,
            cwd=tmp_path,
            env={**os.environ, "PATH": str(tmp_path)},
        )
    mod = _mod(name)
    out, err = io.StringIO(), io.StringIO()
    orig_argv, orig_stdin = sys.argv, sys.stdin
    try:
        sys.argv = [f"{name}.py", *argv]
        if stdin:
            sys.stdin = io.StringIO(content)
        with redirect_stdout(out), redirect_stderr(err):
            try:
                rc = mod.main(argv) if name == "chat_body" else mod.main()
            except SystemExit as exc:
                rc = exc.code if isinstance(exc.code, int) else 1
    finally:
        sys.argv, sys.stdin = orig_argv, orig_stdin
    return subprocess.CompletedProcess([f"{name}.py", *argv], rc, out.getvalue(), err.getvalue())


def test_chat_preserves_unicode_newlines_shell_text_and_code(tmp_path: Path) -> None:
    text = "*Update*\n- Médéric 😀\n`$(touch SHOULD_NOT_EXIST)` and `**kwargs`\n```\n# literal **code**\n```\n"
    result = run_helper(
        tmp_path, "chat_body", text, "--thread", "spaces/example/threads/topic", stdin=True, as_subprocess=True
    )
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout) == {
        "text": text,
        "markupSyntax": "MARKUP_SYNTAX_CHAT",
        "thread": {"name": "spaces/example/threads/topic"},
    }
    assert not (tmp_path / "SHOULD_NOT_EXIST").exists()
    assert result.stderr == ""


def test_chat_markdown_is_explicit_and_preserves_body(tmp_path: Path) -> None:
    text = "# Title\n\n## Section\n\n### Details\n\n**Ready** [Read](https://example.com)\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
    result = run_helper(tmp_path, "chat_body", text, "--syntax", "markdown")
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout) == {"text": text, "markupSyntax": "MARKUP_SYNTAX_MARKDOWN"}


@pytest.mark.parametrize(
    ("text", "args", "diagnostic"),
    [
        (" \n", (), "empty"),
        ("# Heading\n", (), "bold label"),
        ("#### Deep heading\n", ("--syntax", "markdown"), "3 heading levels"),
        ("| A | B |\n| --- | --- |\n", (), "table"),
        ("**bold**", (), "--syntax markdown"),
        ("[link](https://example.com)", (), "--syntax markdown"),
        ("```python\npass\n```", (), "language label"),
        ("```\npass\n```extra", (), "fence"),
        ("~~~python\npass\n~~~", (), "fence"),
        ("```\nmissing end", (), "Close"),
        ("😀" * 7501, (), "30000-byte"),
        ("Ready", ("--thread", ""), "Thread"),
        ("Ready", ("--thread", "spaces/example/messages/wrong"), "Thread"),
        ("Ready", ("--thread", "spaces/a/threads/b?x=1"), "Thread"),
    ],
)
def test_chat_rejects_broken_requests(tmp_path: Path, text: str, args: tuple[str, ...], diagnostic: str) -> None:
    result = run_helper(tmp_path, "chat_body", text, *args)
    assert result.returncode == 1
    assert result.stdout == ""
    assert diagnostic in result.stderr


def test_pages_preserve_unicode_and_combine_pretty_json(tmp_path: Path) -> None:
    pages = [{"files": [{"name": "a\u2028b"}], "nextPageToken": "next"}, {"files": [{"name": "second"}]}]
    result = run_helper(
        tmp_path,
        "pages",
        "\n".join(json.dumps(p, ensure_ascii=False, indent=2) for p in pages),
        "--items",
        "files",
        as_subprocess=True,
    )
    assert result.returncode == 0, result.stderr
    data = json.loads(result.stdout)
    assert data["items"] == [{"name": "a\u2028b"}, {"name": "second"}]
    assert data["complete"] is True
    assert data["pageCount"] == 2


@pytest.mark.parametrize(
    "text", ["", "not json", "[]", '{"error":{"message":"PRIVATE"}}', '{"files":{}}', '{"nextPageToken":5}', "{}\n{}"]
)
def test_pages_reject_invalid_streams_without_exposing_content(tmp_path: Path, text: str) -> None:
    result = run_helper(tmp_path, "pages", text, "--items", "files")
    assert result.returncode == 1
    assert result.stdout == ""
    assert "PRIVATE" not in result.stderr


@pytest.mark.parametrize("partial", [{"nextPageToken": "next"}, {"incompleteSearch": True}])
def test_pages_partial_data_requires_explicit_choice(tmp_path: Path, partial: dict[str, object]) -> None:
    text = json.dumps({"files": [{"id": "one"}], **partial})
    result = run_helper(tmp_path, "pages", text, "--items", "files")
    assert result.returncode == 1
    assert "incomplete" in result.stderr
    result = run_helper(tmp_path, "pages", text, "--items", "files", "--allow-incomplete")
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout)["complete"] is False


def paragraph(text: str) -> dict[str, object]:
    return {"paragraph": {"elements": [{"textRun": {"content": text}}]}}


def test_docs_extract_nested_tabs_table_and_notes_once(tmp_path: Path) -> None:
    child = {
        "tabProperties": {"tabId": "child", "title": "Child"},
        "documentTab": {"body": {"content": [paragraph("child\n")]}},
    }
    table = {
        "table": {"tableRows": [{"tableCells": [{"content": [paragraph("one\n")]}, {"content": [paragraph("two\n")]}]}]}
    }
    document = {
        "documentId": "doc",
        "body": {"content": [paragraph("legacy duplicate")]},
        "tabs": [
            {
                "tabProperties": {"tabId": "parent", "title": "Parent"},
                "documentTab": {
                    "body": {"content": [paragraph("intro 😀\n"), table]},
                    "headers": {"h": {"content": [paragraph("heading\n")]}},
                    "footers": {"f": {"content": [paragraph("footer\n")]}},
                    "footnotes": {"n": {"content": [paragraph("note\n")]}},
                },
                "childTabs": [child],
            }
        ],
    }
    result = run_helper(tmp_path, "docs_text", json.dumps(document), as_subprocess=True)
    assert result.returncode == 0, result.stderr
    sections = json.loads(result.stdout)["sections"]
    assert [section["text"] for section in sections] == [
        "intro 😀\none\ttwo\n",
        "heading\n",
        "footer\n",
        "note\n",
        "child\n",
    ]
    assert sections[-1]["tabId"] == "child"
    assert "legacy duplicate" not in result.stdout


def test_docs_legacy_labels_first_tab_coverage(tmp_path: Path) -> None:
    result = run_helper(tmp_path, "docs_text", json.dumps({"body": {"content": [paragraph("first")]}}))
    assert result.returncode == 0, result.stderr
    assert "first tab" in json.loads(result.stdout)["coverage"]


def test_docs_smart_chips_become_labeled_placeholders(tmp_path: Path) -> None:
    elements = [
        {"textRun": {"content": "Owner "}},
        {"person": {"personProperties": {"name": "Ada Lovelace", "email": "ada@example.com"}}},
        {"person": {"personProperties": {"email": "grace@example.com"}}},
        {"richLink": {"richLinkProperties": {"title": "Q3 plan", "uri": "https://example.com/q3"}}},
        {"dateElement": {"dateElementProperties": {"displayText": "Oct 2, 2026"}}},
        {"dateElement": {}},
        {"textRun": {"content": "\n"}},
    ]
    document = {"body": {"content": [{"paragraph": {"elements": elements}}]}}
    result = run_helper(tmp_path, "docs_text", json.dumps(document), as_subprocess=True)
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout)["sections"][0]["text"] == (
        "Owner [person: Ada Lovelace][person: grace@example.com][link: Q3 plan][date: Oct 2, 2026][date]\n"
    )


@pytest.mark.parametrize(
    ("properties", "expected"),
    [
        ({"displayValue": "Blocked"}, "Status: [dropdown: Blocked]\n"),
        ({"displayValue": "En cours"}, "Status: [dropdown: En cours]\n"),  # typos: ignore-line
        ({}, "Status: [dropdown]\n"),
        ({"displayValue": ""}, "Status: [dropdown]\n"),
    ],
)
def test_docs_dropdown_preserves_selected_text(tmp_path: Path, properties: dict[str, str], expected: str) -> None:
    elements = [
        {"textRun": {"content": "Status: "}},
        {"dropdown": {"dropdownProperties": properties}},
        {"textRun": {"content": "\n"}},
    ]
    document = {"body": {"content": [{"paragraph": {"elements": elements}}]}}
    result = run_helper(tmp_path, "docs_text", json.dumps(document), as_subprocess=True)
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout)["sections"][0]["text"] == expected


@pytest.mark.parametrize(
    ("text", "recovery"),
    [
        ("[]", "docs_text: Expected a successful documents.get object.\n"),
        ('{"error":{"message":"PRIVATE"}}', "docs_text: Expected a successful documents.get object.\n"),
        ('{"title":"PRIVATE"}', "docs_text: No body or tabs; fetch documents.get with includeTabsContent=true.\n"),
        (
            '{"tabs":[{"tabProperties":{"tabId":"t1","title":"PRIVATE"},"documentTab":{}}]}',
            "docs_text: Body missing; fetch document content without a metadata-only field mask.\n",
        ),
        ('{"title":"PRIVATE"', "docs_text: Invalid JSON near character 18.\n"),
        (
            '{"tabs":[{"title":"PRIVATE"}]}',
            "docs_text: Invalid or unreadable Docs input (KeyError); fetch full tab content.\n",
        ),
    ],
)
def test_docs_failure_prints_its_specific_recovery_without_content(tmp_path: Path, text: str, recovery: str) -> None:
    result = run_helper(tmp_path, "docs_text", text)
    assert result.returncode == 1
    assert result.stdout == ""
    assert "PRIVATE" not in result.stderr
    assert result.stderr == recovery


def test_docs_undecodable_input_keeps_its_bytes_off_stderr(tmp_path: Path) -> None:
    # A UnicodeDecodeError is a ValueError whose text quotes the offending byte: only its type is printed.
    source = tmp_path / "document.json"
    source.write_bytes(b'{"title":"PRIVATE \xe9"}')
    result = subprocess.run(
        [sys.executable, str(SCRIPTS / "docs_text.py"), str(source)],
        text=True,
        capture_output=True,
        check=False,
        timeout=30,
    )
    assert result.returncode == 1
    assert result.stderr == (
        "docs_text: Invalid or unreadable Docs input (UnicodeDecodeError); fetch full tab content.\n"
    )


def test_pages_undecodable_input_keeps_its_bytes_off_stderr(tmp_path: Path) -> None:
    source = tmp_path / "pages.json"
    source.write_bytes(b'{"files":[{"name":"PRIVATE \xe9"}]}')
    result = subprocess.run(
        [sys.executable, str(SCRIPTS / "pages.py"), str(source), "--items", "files"],
        text=True,
        capture_output=True,
        check=False,
        timeout=30,
    )
    assert result.returncode == 1
    assert result.stderr == "pages: Input is not valid UTF-8; retain only UTF-8 gws stdout.\n"


def test_drive_upload_dry_run_and_validation(tmp_path: Path) -> None:
    report = tmp_path / "report.html"
    report.write_text("<h1>Hello</h1>\n", encoding="utf-8")
    result = subprocess.run(
        [
            sys.executable,
            str(SCRIPTS / "drive_upload.py"),
            str(report),
            "--drive-folder",
            "folder_12345678",
            "--target-mime",
            "application/vnd.google-apps.document",
            "--dry-run",
            "--json",
        ],
        capture_output=True,
        text=True,
        check=False,
        timeout=30,
    )
    assert result.returncode == 0, result.stderr
    plan = json.loads(result.stdout)
    assert plan["ok"] is True
    assert plan["dry_run"] is True
    assert plan["remote_name"] == "report"
    assert plan["upload_content_type"] == "text/html"
    assert plan["target_mime"] == "application/vnd.google-apps.document"

    bad = subprocess.run(
        [sys.executable, str(SCRIPTS / "drive_upload.py"), str(report), "--drive-folder", "bad/id", "--dry-run"],
        capture_output=True,
        text=True,
        check=False,
        timeout=30,
    )
    assert bad.returncode == 1
    assert "Invalid --drive-folder" in bad.stderr


@pytest.fixture
def drive_upload_mod() -> ModuleType:
    return _mod("drive_upload")


def _make_upload_file(tmp_path: Path, name: str, content: bytes) -> tuple[Path, str]:
    path = tmp_path / name
    path.write_bytes(content)
    return path, hashlib.md5(content, usedforsecurity=False).hexdigest()


def _stub_drive_gws(monkeypatch: pytest.MonkeyPatch, mod: ModuleType, handler: object) -> None:
    monkeypatch.setattr(mod, "run_gws", handler)


def test_drive_upload_create_and_verify_with_mocked_gws(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, drive_upload_mod: ModuleType, subtests: pytest.Subtests
) -> None:
    mod = drive_upload_mod
    pdf, expected_md5 = _make_upload_file(tmp_path, "deck.pdf", b"%PDF-1.7\nhello\n")

    calls: list[list[str]] = []

    create_responses: dict[tuple[str, ...], dict[str, object]] = {
        ("drive", "files", "list"): {"files": []},
        ("drive", "files", "create"): {"id": "file_12345678"},
        ("drive", "files", "get"): {
            "id": "file_12345678",
            "name": "deck.pdf",
            "mimeType": "application/pdf",
            "webViewLink": "https://drive.google.com/file/d/file_12345678/view",
            "trashed": False,
            "md5Checksum": expected_md5,
            "size": str(pdf.stat().st_size),
        },
    }

    def fake_run_gws(args: list[str], *, cwd: Path, retry_transient: bool = False) -> dict[str, object]:
        del retry_transient
        calls.append(args)
        assert (cwd / "upload.pdf").is_file()
        key = tuple(args[:3])
        if key not in create_responses:
            raise AssertionError(f"Unexpected gws call: {args}")
        return dict(create_responses[key])

    monkeypatch.setattr(mod, "run_gws", fake_run_gws)
    result = mod.upload_file(pdf, drive_folder="folder_12345678")
    assert result["ok"] is True
    assert result["action"] == "created"
    assert result["id"] == "file_12345678"
    assert len(calls) == 3

    # --file-id without --name preserves the remote filename (omits --json metadata patch).
    calls.clear()

    def fake_update_gws(args: list[str], *, cwd: Path, retry_transient: bool = False) -> dict[str, object]:
        del retry_transient
        calls.append(args)
        assert (cwd / "upload.pdf").is_file()
        if args[:3] == ["drive", "files", "update"]:
            assert "--json" not in args
            return {"id": "existing_12345678"}
        return {
            "id": "existing_12345678",
            "name": "Original Remote Title.pdf",
            "mimeType": "application/pdf",
            "trashed": False,
            "md5Checksum": expected_md5,
            "size": str(pdf.stat().st_size),
        }

    monkeypatch.setattr(mod, "run_gws", fake_update_gws)
    updated = mod.upload_file(pdf, file_id="existing_12345678")
    assert updated["action"] == "updated"
    assert updated["name"] == "Original Remote Title.pdf"

    # Existing .gdoc must never be overwritten via drive.files.update (drops comments/suggestions),
    # even when --target-mime is omitted.
    html = tmp_path / "memo.html"
    html.write_text("<h1>Memo</h1>\n", encoding="utf-8")
    with pytest.raises(ValueError, match=r"documents\.batchUpdate"):
        mod.upload_file(html, file_id="existing_12345678", target_mime=mod.GOOGLE_DOC_MIME)
    monkeypatch.setattr(
        mod,
        "run_gws",
        lambda _args, **_kw: {"id": "gdoc_12345678", "mimeType": mod.GOOGLE_DOC_MIME, "trashed": False},
    )
    with pytest.raises(ValueError, match=r"documents\.batchUpdate"):
        mod.upload_file(html, file_id="gdoc_12345678")
    monkeypatch.setattr(
        mod,
        "run_gws",
        lambda _args, **_kw: {"id": "trash_12345678", "mimeType": "text/markdown", "trashed": True},
    )
    with pytest.raises(ValueError, match="trashed"):
        mod.upload_file(html, file_id="trash_12345678")

    # --file-id with mismatched --target-mime must fail closed before calling drive.files.update.
    mismatch_calls: list[list[str]] = []

    def mismatch_gws(args: list[str], **_kw: object) -> dict[str, object]:
        mismatch_calls.append(args)
        return {"id": "pdf_12345678", "mimeType": "application/pdf", "trashed": False}

    monkeypatch.setattr(mod, "run_gws", mismatch_gws)
    with pytest.raises(ValueError, match="expected 'text/markdown'"):
        mod.upload_file(html, file_id="pdf_12345678", target_mime="text/markdown")
    assert [c[:3] for c in mismatch_calls] == [["drive", "files", "get"]]

    # Missing mimeType or Google-native target without --target-mime must also fail closed before update.
    monkeypatch.setattr(mod, "run_gws", lambda _args, **_kw: {"id": "nomime_1234", "trashed": False})
    with pytest.raises(RuntimeError, match="missing mimeType"):
        mod.upload_file(html, file_id="nomime_1234")
    monkeypatch.setattr(
        mod,
        "run_gws",
        lambda _args, **_kw: {
            "id": "slides_1234",
            "mimeType": "application/vnd.google-apps.presentation",
            "trashed": False,
        },
    )
    with pytest.raises(ValueError, match="Google-native"):
        mod.upload_file(html, file_id="slides_1234")
    monkeypatch.setattr(mod, "run_gws", lambda _args, **_kw: {"files": [{"id": "gdoc_12345678", "name": "memo"}]})
    with pytest.raises(ValueError, match=r"documents\.batchUpdate"):
        mod.upload_file(html, drive_folder="folder_12345678", target_mime=mod.GOOGLE_DOC_MIME)

    # Multiple same-named files in a folder fail closed instead of picking files[0].
    monkeypatch.setattr(
        mod,
        "run_gws",
        lambda _args, **_kw: {
            "files": [{"id": "a_12345678", "name": "deck.pdf"}, {"id": "b_12345678", "name": "deck.pdf"}]
        },
    )
    with pytest.raises(RuntimeError, match="Multiple Drive files"):
        mod.upload_file(pdf, drive_folder="folder_12345678")

    # Empty source file fails closed.
    empty = tmp_path / "empty.pdf"
    empty.write_bytes(b"")
    with pytest.raises(ValueError, match="non-empty"):
        mod.upload_file(empty, drive_folder="folder_12345678")

    # Fail closed on missing or mismatched MD5 during read-back and invalid MIME types.
    def missing_md5_gws(args: list[str], *, cwd: Path, retry_transient: bool = False) -> dict[str, object]:
        res = fake_run_gws(args, cwd=cwd, retry_transient=retry_transient)
        if args[:3] == ["drive", "files", "get"]:
            res.pop("md5Checksum", None)
        return res

    monkeypatch.setattr(mod, "run_gws", missing_md5_gws)
    with pytest.raises(RuntimeError, match="MD5 missing or mismatch"):
        mod.upload_file(pdf, drive_folder="folder_12345678")

    with pytest.raises(ValueError, match="Invalid --content-type"):
        mod.upload_file(pdf, drive_folder="folder_12345678", content_type="not a mime", dry_run=True)

    def bad_md5_gws(args: list[str], *, cwd: Path, retry_transient: bool = False) -> dict[str, object]:
        res = fake_run_gws(args, cwd=cwd, retry_transient=retry_transient)
        if args[:3] == ["drive", "files", "get"]:
            res["md5Checksum"] = "0" * 32
        return res

    monkeypatch.setattr(mod, "run_gws", bad_md5_gws)
    with pytest.raises(RuntimeError, match="MD5 missing or mismatch"):
        mod.upload_file(pdf, drive_folder="folder_12345678")

    # parse_gws_json rejects exit-0 API error envelopes, truncated JSON, and non-object payloads; incompleteSearch fails closed.
    assert mod.parse_gws_json('[INFO] using {keyring}\n{"id": "ok_12345678"}\n') == {"id": "ok_12345678"}
    with pytest.raises(RuntimeError, match="Google API error"):
        mod.parse_gws_json('{"error": {"code": 403, "message": "Forbidden"}}')
    for bad_payload in (
        '{"id": "ok"} trailing',
        '{"error": {\n{"code": 403}',
        '{"error": {"code": 403}',
        "",
        "[]",
    ):
        with subtests.test(payload=bad_payload), pytest.raises(RuntimeError, match="expected valid JSON object"):
            mod.parse_gws_json(bad_payload)

    monkeypatch.setattr(
        mod,
        "run_gws",
        lambda _args, **_kw: {"files": [], "incompleteSearch": True},
    )
    with pytest.raises(RuntimeError, match="incomplete"):
        mod.upload_file(pdf, drive_folder="folder_12345678")


def test_docs_text_handles_null_or_empty_text_run(tmp_path: Path) -> None:
    document = {
        "body": {
            "content": [
                {
                    "paragraph": {
                        "elements": [
                            {"textRun": None},
                            {"textRun": {}},
                            {"textRun": {"content": "safe"}},
                            {"footnoteReference": {"footnoteId": "fn1", "footnoteNumber": "1"}},
                            {"textRun": {"content": "\n"}},
                        ]
                    }
                }
            ]
        }
    }
    result = run_helper(tmp_path, "docs_text", json.dumps(document), as_subprocess=True)
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout)["sections"][0]["text"] == "safe[footnote: 1]\n"


def test_docs_text_labels_inline_suggestions_instead_of_concatenating(tmp_path: Path) -> None:
    document = {
        "documentId": "doc1",
        "title": "Proposal",
        "suggestionsViewMode": "SUGGESTIONS_INLINE",
        "body": {
            "content": [
                {
                    "paragraph": {
                        "elements": [
                            {"textRun": {"content": "Price: "}},
                            {"textRun": {"content": "$100", "suggestedDeletionIds": ["s1"]}},
                            {"textRun": {"content": "$200", "suggestedInsertionIds": ["s1"]}},
                            {"textRun": {"content": "\n"}},
                        ]
                    }
                }
            ]
        },
    }
    result = run_helper(tmp_path, "docs_text", json.dumps(document), as_subprocess=True)
    assert result.returncode == 0, result.stderr
    parsed = json.loads(result.stdout)
    assert parsed["suggestionsViewMode"] == "SUGGESTIONS_INLINE"
    assert parsed["sections"][0]["text"] == "Price: [del: $100][ins: $200]\n"


def test_pages_accepts_explicit_json_null_fields(tmp_path: Path) -> None:
    payload = json.dumps({"files": [{"id": "1"}], "nextPageToken": None, "incompleteSearch": None})
    result = run_helper(tmp_path, "pages", payload, "--items", "files")
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout)["complete"] is True


def test_drive_upload_verifies_protect_copy_on_readback(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, drive_upload_mod: ModuleType
) -> None:
    mod = drive_upload_mod
    content = b"%PDF-1.7\nbody\n"
    pdf, digest = _make_upload_file(tmp_path, "brief.pdf", content)

    def fake_gws(args: list[str], *, cwd: Path, retry_transient: bool = False) -> dict[str, object]:
        del retry_transient
        assert cwd.is_dir()
        if args[:3] == ["drive", "files", "list"]:
            return {"files": []}
        if args[:3] == ["drive", "files", "create"]:
            return {"id": "file_12345678"}
        if args[:3] == ["drive", "files", "get"]:
            params = json.loads(args[args.index("--params") + 1])
            assert "copyRequiresWriterPermission" in params["fields"]
            return {
                "id": "file_12345678",
                "name": "brief.pdf",
                "mimeType": "application/pdf",
                "trashed": False,
                "md5Checksum": digest,
                "size": str(len(content)),
                "copyRequiresWriterPermission": False,
            }
        return {}

    _stub_drive_gws(monkeypatch, mod, fake_gws)
    with pytest.raises(RuntimeError, match="copyRequiresWriterPermission"):
        mod.upload_file(pdf, drive_folder="folder_12345678", protect_copy=True)


def test_drive_upload_gws_session_errors_and_transient_retry(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, drive_upload_mod: ModuleType
) -> None:
    mod = drive_upload_mod
    with mod.gws_session("test-gws-") as sess:
        env_file = sess / ".env"
        assert env_file.is_file()
        assert env_file.stat().st_mode & 0o777 == 0o600
    assert not sess.exists()

    monkeypatch.setattr(mod._gws.shutil, "which", lambda name: "/usr/bin/gws" if name == "gws" else None)
    monkeypatch.setattr(mod._gws.time, "sleep", lambda _s: None)

    # Pretty-printed JSON error on stdout with whitespace-only stderr preserves error details instead of "}".
    pretty_err = json.dumps({"error": {"code": 403, "message": "Quota exceeded"}}, indent=2)
    monkeypatch.setattr(
        mod._gws.subprocess,
        "run",
        lambda cmd, **_kw: subprocess.CompletedProcess(cmd, 1, pretty_err, "  \n"),
    )
    with pytest.raises(RuntimeError, match="Quota exceeded"):
        mod.run_gws(["drive", "files", "list"], cwd=tmp_path)

    # Transient "HTTP request failed" on a non-final line triggers one retry when enabled.
    attempts = 0

    def flaky_run(cmd: list[str], **_kw: object) -> subprocess.CompletedProcess[str]:
        nonlocal attempts
        attempts += 1
        if attempts == 1:
            return subprocess.CompletedProcess(cmd, 1, "", "HTTP request failed: reset by peer\ndetail line\n")
        return subprocess.CompletedProcess(cmd, 0, '{"id": "ok_12345678"}\n', "")

    monkeypatch.setattr(mod._gws.subprocess, "run", flaky_run)
    assert mod.run_gws(["drive", "files", "get"], cwd=tmp_path, retry_transient=True) == {"id": "ok_12345678"}
    assert attempts == 2

    # Non-numeric read-back size raises RuntimeError (not ValueError).
    _pdf, digest = _make_upload_file(tmp_path, "doc.pdf", b"%PDF-1.7\n")
    _stub_drive_gws(
        monkeypatch,
        mod,
        lambda _args, **_kw: {
            "id": "file_12345678",
            "name": "doc.pdf",
            "mimeType": "application/pdf",
            "trashed": False,
            "md5Checksum": digest,
            "size": "not-a-number",
        },
    )
    with pytest.raises(RuntimeError, match="size missing or mismatch"):
        mod.verify_readback(
            "file_12345678",
            "id",
            expected_mime=None,
            protect_copy=False,
            is_native=False,
            local_md5=digest,
            local_size=9,
            cwd=tmp_path,
        )

    # Cross-MIME --file-id overwrite fails closed even when --target-mime is omitted.
    monkeypatch.setattr(
        mod,
        "run_gws",
        lambda _args, **_kw: {"id": "file_12345678", "mimeType": "text/plain", "trashed": False},
    )
    with pytest.raises(ValueError, match="expected 'application/pdf'"):
        mod.upload_file(_pdf, file_id="file_12345678")
