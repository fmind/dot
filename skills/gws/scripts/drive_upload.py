#!/usr/bin/env python3
"""Upload or upsert a local file to Google Drive via gws in an isolated temp dir with read-back verification."""

from __future__ import annotations

import argparse
import hashlib
import json
import mimetypes
import re
import shutil
import subprocess
import sys
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
import _gws as _gws  # noqa: E402, PLC0414 - re-exported for test callers
from _gws import gws_session, run_gws  # noqa: E402
from _gws import parse_gws_json as parse_gws_json  # noqa: E402, PLC0414 - re-exported for test callers

GOOGLE_DOC_MIME = "application/vnd.google-apps.document"
MAX_LIST_PAGES = 100
_DRIVE_ID_RE = re.compile(r"^[A-Za-z0-9_-]{8,128}$")
_MIME_TYPE_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}$")
_CONTROL_CHAR_RE = re.compile(r"[\x00-\x1f\x7f]")
_MIME_OVERRIDES = {
    ".md": "text/markdown",
    ".html": "text/html",
    ".htm": "text/html",
    ".pdf": "application/pdf",
    ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
    ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    ".csv": "text/csv",
}


@dataclass(frozen=True, slots=True)
class UploadTarget:
    """Target identity and MIME constraints for Drive resolution."""

    existing_id: str | None
    folder_id: str | None
    derived_name: str
    final_mime: str
    target_mime: str | None


@dataclass(frozen=True, slots=True)
class ReadbackSpec:
    """Expected attributes verified after uploading a file to Drive."""

    expected_mime: str | None
    protect_copy: bool
    is_native: bool
    local_md5: str
    local_size: int


def validate_drive_id(value: str, label: str = "Drive ID") -> str:
    """Validate and trim a Google Drive file or folder ID."""
    cleaned = value.strip()
    if not _DRIVE_ID_RE.fullmatch(cleaned):
        raise ValueError(f"Invalid {label}: expected 8-128 characters from [A-Za-z0-9_-].")
    return cleaned


def validate_mime_type(value: str, label: str = "MIME type") -> str:
    """Validate and trim an RFC 6838 MIME type string."""
    cleaned = value.strip()
    if not _MIME_TYPE_RE.fullmatch(cleaned):
        raise ValueError(f"Invalid {label}: expected a valid RFC 6838 type/subtype.")
    return cleaned


def validate_name(value: str, label: str = "name") -> str:
    """Validate a single Drive filename without path separators or control characters."""
    cleaned = value.strip()
    if not cleaned or cleaned in {".", ".."} or "/" in cleaned or "\\" in cleaned or _CONTROL_CHAR_RE.search(cleaned):
        raise ValueError(f"Invalid {label}: must be a single filename without slashes or control characters.")
    return cleaned


def _escape_drive_query(value: str) -> str:
    return value.replace("\\", "\\\\").replace("'", "\\'")


def find_existing(folder_id: str, name: str, *, target_mime: str | None, cwd: Path) -> dict[str, Any] | None:
    """Find a unique non-trashed Drive file by folder, name, and optional MIME type."""
    clauses = [f"'{folder_id}' in parents", f"name = '{_escape_drive_query(name)}'", "trashed = false"]
    if target_mime:
        clauses.append(f"mimeType = '{_escape_drive_query(target_mime)}'")
    query = " and ".join(clauses)
    matches: list[dict[str, Any]] = []
    seen_tokens: set[str] = set()
    page_token: str | None = None
    for _ in range(MAX_LIST_PAGES):
        params: dict[str, Any] = {
            "q": query,
            "fields": "nextPageToken,incompleteSearch,files(id,name,mimeType,webViewLink)",
            "pageSize": 20,
            "supportsAllDrives": True,
            "includeItemsFromAllDrives": True,
            **({"pageToken": page_token} if page_token else {}),
        }
        data = run_gws(["drive", "files", "list", "--params", json.dumps(params)], cwd=cwd, retry_transient=True)
        if data.get("incompleteSearch") is True:
            raise RuntimeError(f"Drive search for {name!r} in folder {folder_id} was incomplete; specify --file-id.")
        matches.extend(item for item in (data.get("files") or []) if isinstance(item, dict))
        if len(matches) > 1:
            raise RuntimeError(
                f"Multiple Drive files ({len(matches)}+) match {name!r} in folder {folder_id}; specify --file-id."
            )
        raw_next = data.get("nextPageToken")
        if not raw_next:
            return matches[0] if matches else None
        if not isinstance(raw_next, str) or raw_next in seen_tokens:
            raise RuntimeError(f"Drive pagination failed for {name!r} in folder {folder_id}; specify --file-id.")
        seen_tokens.add(raw_next)
        page_token = raw_next
    raise RuntimeError(
        f"Drive pagination exceeded {MAX_LIST_PAGES} pages for {name!r} in folder {folder_id}; specify --file-id."
    )


def _file_md5_and_size(path: Path) -> tuple[str, int]:
    digest, total = hashlib.md5(usedforsecurity=False), 0
    with path.open("rb") as handle:
        while chunk := handle.read(65536):
            digest.update(chunk)
            total += len(chunk)
    return digest.hexdigest(), total


def _resolve_upload_target(target: UploadTarget, *, cwd: Path) -> str | None:
    if target.existing_id is not None:
        cur = run_gws(
            [
                "drive",
                "files",
                "get",
                "--params",
                json.dumps({"fileId": target.existing_id, "supportsAllDrives": True, "fields": "id,mimeType,trashed"}),
            ],
            cwd=cwd,
            retry_transient=True,
        )
        if cur.get("trashed") is True:
            raise ValueError(f"Refusing drive.files.update on trashed file {target.existing_id}.")
        cur_mime = cur.get("mimeType")
        if not isinstance(cur_mime, str) or not cur_mime:
            raise RuntimeError(f"Existing file {target.existing_id} metadata missing mimeType.")
        if cur_mime == GOOGLE_DOC_MIME:
            raise ValueError(
                f"Refusing drive.files.update on existing Google Doc {target.existing_id} (drops comments/suggestions); "
                "patch via documents.batchUpdate or create a new sibling file."
            )
        if not target.target_mime and cur_mime.startswith("application/vnd.google-apps."):
            raise ValueError(
                f"Existing file {target.existing_id} is Google-native ({cur_mime!r}); pass matching --target-mime."
            )
        if cur_mime != target.final_mime:
            raise ValueError(
                f"Existing file {target.existing_id} has mimeType {cur_mime!r}, expected {target.final_mime!r}."
            )
        return target.existing_id
    if target.folder_id and (
        found := find_existing(target.folder_id, target.derived_name, target_mime=target.final_mime, cwd=cwd)
    ):
        found_id = found.get("id")
        if not isinstance(found_id, str) or not found_id:
            raise RuntimeError(f"Existing Drive match for {target.derived_name!r} is missing a valid file id.")
        if target.final_mime == GOOGLE_DOC_MIME:
            raise ValueError(
                f"Google Doc {target.derived_name!r} already exists (id={found_id}); refusing drive.files.update "
                "(drops comments/suggestions). Patch via documents.batchUpdate or choose a distinct --name."
            )
        return found_id
    return None


def _verify_readback_spec(uploaded_id: str, fields: str, spec: ReadbackSpec, *, cwd: Path) -> dict[str, Any]:
    verified = run_gws(
        [
            "drive",
            "files",
            "get",
            "--params",
            json.dumps({"fileId": uploaded_id, "supportsAllDrives": True, "fields": fields}),
        ],
        cwd=cwd,
        retry_transient=True,
    )
    if verified.get("trashed") is True:
        raise RuntimeError(f"Read-back failed: file {uploaded_id} is trashed.")
    if spec.expected_mime and verified.get("mimeType") != spec.expected_mime:
        raise RuntimeError(
            f"Read-back mimeType mismatch: expected {spec.expected_mime}, got {verified.get('mimeType')}."
        )
    if spec.protect_copy and verified.get("copyRequiresWriterPermission") is not True:
        raise RuntimeError(f"Read-back failed: copyRequiresWriterPermission not enabled for {uploaded_id}.")
    if not spec.is_native:
        if verified.get("md5Checksum") != spec.local_md5:
            raise RuntimeError(f"Read-back MD5 missing or mismatch for {uploaded_id}.")
        raw_size = verified.get("size")
        try:
            parsed_size = -1 if isinstance(raw_size, bool) or not isinstance(raw_size, (int, str)) else int(raw_size)
        except ValueError:
            parsed_size = -1
        if parsed_size != spec.local_size:
            raise RuntimeError(f"Read-back size missing or mismatch for {uploaded_id}.")
    return verified


def _build_upload_command(  # noqa: PLR0913 - internal command assembly mirroring Drive API fields
    *,
    target_id: str | None,
    folder_id: str | None,
    derived_name: str,
    explicit_name: str | None,
    val_tm: str | None,
    upload_mime: str,
    staged_name: str,
    fields: str,
    protect_copy: bool,
) -> list[str]:
    metadata: dict[str, Any] = (
        {"name": derived_name, "parents": [folder_id], **({"mimeType": val_tm} if val_tm else {})}
        if target_id is None
        else ({"name": explicit_name} if explicit_name is not None else {})
    )
    if protect_copy:
        metadata["copyRequiresWriterPermission"] = True
    params: dict[str, Any] = {
        "supportsAllDrives": True,
        "fields": fields,
        **({"fileId": target_id} if target_id else {}),
    }
    return [
        "drive",
        "files",
        "update" if target_id else "create",
        "--params",
        json.dumps(params),
        *(["--json", json.dumps(metadata)] if metadata else []),
        "--upload",
        staged_name,
        "--upload-content-type",
        upload_mime,
    ]


def _is_macos_system_symlink(parent: Path) -> bool:
    return sys.platform == "darwin" and parent.is_symlink() and parent.resolve() == Path(f"/private{parent}")


def _validate_source_file(source: Path) -> Path:
    candidate = source if source.is_absolute() else (Path.cwd() / source)
    if candidate.is_symlink():
        raise ValueError(f"Refusing symlinked source file: {source}")
    for ancestor in candidate.parents:
        if ancestor.is_symlink() and not _is_macos_system_symlink(ancestor):
            raise ValueError(f"Refusing source file under symlinked directory: {source}")
    src = candidate.resolve()
    if not src.is_file() or src.stat().st_size == 0:
        raise ValueError(f"Source file must exist and be non-empty: {source}")
    return src


def upload_file(  # noqa: PLR0913 - public keyword-only CLI entry helper preserved for existing callers
    source: Path,
    *,
    drive_folder: str | None = None,
    file_id: str | None = None,
    name: str | None = None,
    content_type: str | None = None,
    target_mime: str | None = None,
    protect_copy: bool = False,
    dry_run: bool = False,
) -> dict[str, Any]:
    """Validate inputs, stage the file privately, upload or update on Drive, and verify read-back."""
    src = _validate_source_file(source)
    if (drive_folder is not None) == (file_id is not None):
        raise ValueError("Provide exactly one of --drive-folder or --file-id.")
    folder_id = validate_drive_id(drive_folder, "--drive-folder") if drive_folder is not None else None
    existing_id = validate_drive_id(file_id, "--file-id") if file_id is not None else None
    val_ct = validate_mime_type(content_type, "--content-type") if content_type is not None else None
    val_tm = validate_mime_type(target_mime, "--target-mime") if target_mime is not None else None
    upload_mime = (
        val_ct
        or _MIME_OVERRIDES.get(src.suffix.lower())
        or mimetypes.guess_type(src.name)[0]
        or "application/octet-stream"
    )
    final_mime = val_tm or upload_mime
    is_native = final_mime.startswith("application/vnd.google-apps.")
    explicit_name = validate_name(name, "--name") if name is not None else None
    derived_name = explicit_name or validate_name(src.stem if is_native else src.name, "--name")
    if existing_id and final_mime == GOOGLE_DOC_MIME:
        raise ValueError(
            "Refusing drive.files.update on an existing Google Doc (drops comments/suggestions); "
            "patch via documents.batchUpdate or create a new sibling file."
        )
    if dry_run:
        return {
            "ok": True,
            "dry_run": True,
            "source": str(src),
            "remote_name": explicit_name if existing_id else derived_name,
            "upload_content_type": upload_mime,
            "target_mime": final_mime,
            "drive_folder": folder_id,
            "file_id": existing_id,
            "size": src.stat().st_size,
            "protect_copy": protect_copy,
        }
    with gws_session("gws-upload-") as tmp_dir:
        safe_suffix = src.suffix if re.fullmatch(r"\.[A-Za-z0-9]{1,10}", src.suffix) else ""
        staged = tmp_dir / f"upload{safe_suffix}"
        shutil.copyfile(src, staged)
        local_md5, local_size = _file_md5_and_size(staged)
        target = UploadTarget(
            existing_id=existing_id,
            folder_id=folder_id,
            derived_name=derived_name,
            final_mime=final_mime,
            target_mime=val_tm,
        )
        target_id = _resolve_upload_target(target, cwd=tmp_dir)
        fields = "id,name,mimeType,webViewLink,trashed,md5Checksum,size" + (
            ",copyRequiresWriterPermission" if protect_copy else ""
        )
        cmd = _build_upload_command(
            target_id=target_id,
            folder_id=folder_id,
            derived_name=derived_name,
            explicit_name=explicit_name,
            val_tm=val_tm,
            upload_mime=upload_mime,
            staged_name=staged.name,
            fields=fields,
            protect_copy=protect_copy,
        )
        uploaded_id = run_gws(cmd, cwd=tmp_dir).get("id")
        if not isinstance(uploaded_id, str) or not uploaded_id:
            raise RuntimeError("Drive upload response missing file id.")
        spec = ReadbackSpec(
            expected_mime=final_mime,
            protect_copy=protect_copy,
            is_native=is_native,
            local_md5=local_md5,
            local_size=local_size,
        )
        verified = _verify_readback_spec(uploaded_id, fields, spec, cwd=tmp_dir)
        return {
            "ok": True,
            "action": "updated" if target_id else "created",
            "id": uploaded_id,
            "name": verified.get("name"),
            "mimeType": verified.get("mimeType"),
            "webViewLink": verified.get("webViewLink"),
        }


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments, upload or plan a Drive file transfer, and print results."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("source", type=Path, help="Local file to upload.")
    parser.add_argument("--drive-folder", default=None, help="Target Drive folder ID (upserts matching name + MIME).")
    parser.add_argument("--file-id", default=None, help="Existing Drive file ID to update in place.")
    parser.add_argument("--name", default=None, help="Remote Drive filename.")
    parser.add_argument("--content-type", default=None, help="Source MIME type override.")
    parser.add_argument("--target-mime", default=None, help="Target Drive MIME type (e.g. Google Doc/Slides/Sheets).")
    parser.add_argument("--protect-copy", action="store_true", help="Set copyRequiresWriterPermission=true.")
    parser.add_argument("--dry-run", action="store_true", help="Validate inputs and print upload plan without writing.")
    parser.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON output.")
    args = parser.parse_args(argv)
    try:
        payload = upload_file(
            args.source,
            drive_folder=args.drive_folder,
            file_id=args.file_id,
            name=args.name,
            content_type=args.content_type,
            target_mime=args.target_mime,
            protect_copy=args.protect_copy,
            dry_run=args.dry_run,
        )
    except (OSError, RuntimeError, TypeError, ValueError, json.JSONDecodeError, subprocess.SubprocessError) as exc:
        err_out = json.dumps({"ok": False, "error": str(exc)}) if args.json_output else f"Error: {exc}"
        sys.stderr.write(err_out + "\n")
        return 1
    if args.json_output:
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    else:
        for key, value in payload.items():
            sys.stdout.write(f"{key}: {value}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
