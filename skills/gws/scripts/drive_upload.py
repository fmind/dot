#!/usr/bin/env python3
"""Upload or upsert a local file to Google Drive via gws in an isolated temp dir with read-back verification."""

from __future__ import annotations

import argparse
import hashlib
import json
import mimetypes
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
from collections.abc import Generator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

sys.dont_write_bytecode = True

GOOGLE_DOC_MIME = "application/vnd.google-apps.document"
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


def validate_drive_id(value: str, label: str = "Drive ID") -> str:
    cleaned = value.strip()
    if not _DRIVE_ID_RE.fullmatch(cleaned):
        raise ValueError(f"Invalid {label}: expected 8-128 characters from [A-Za-z0-9_-].")
    return cleaned


def validate_mime_type(value: str, label: str = "MIME type") -> str:
    cleaned = value.strip()
    if not _MIME_TYPE_RE.fullmatch(cleaned):
        raise ValueError(f"Invalid {label}: expected a valid RFC 6838 type/subtype.")
    return cleaned


def validate_name(value: str, label: str = "name") -> str:
    cleaned = value.strip()
    if not cleaned or cleaned in {".", ".."} or "/" in cleaned or "\\" in cleaned or _CONTROL_CHAR_RE.search(cleaned):
        raise ValueError(f"Invalid {label}: must be a single filename without slashes or control characters.")
    return cleaned


@contextmanager
def gws_session(prefix: str = "gws-upload-") -> Generator[Path, None, None]:
    """Yield a temporary directory with an empty 0600 .env sentinel so gws never reads project .env files."""
    with tempfile.TemporaryDirectory(prefix=prefix) as tmp:
        session_dir = Path(tmp)
        os.close(os.open(session_dir / ".env", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
        yield session_dir


def parse_gws_json(raw: str, *, context: str = "gws") -> dict[str, Any]:
    """Extract the trailing JSON object from gws stdout (skipping non-JSON status lines) and reject API errors."""
    text = raw.strip()
    decoder = json.JSONDecoder()
    for pos, ch in enumerate(text):
        if (pos == 0 or text[pos - 1] == "\n") and ch == "{":
            try:
                parsed, end = decoder.raw_decode(text, pos)
            except json.JSONDecodeError:
                break
            if end == len(text) and isinstance(parsed, dict):
                if "error" in parsed:
                    raise RuntimeError(
                        f"{context}: Google API error: {json.dumps(parsed['error'], ensure_ascii=False)[:300]}"
                    )
                return parsed
            break
    raise RuntimeError(f"{context}: expected valid JSON object on stdout, got: {text[:200]}")


def _summarize_gws_error(stderr: str, stdout: str, returncode: int) -> tuple[str, str]:
    raw = stderr.strip() or stdout.strip()
    if not raw:
        return "", f"exit code {returncode}"
    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError:
        return raw, " ".join(line.strip() for line in raw.splitlines() if line.strip())[:300]
    payload = parsed.get("error", parsed) if isinstance(parsed, dict) else parsed
    return raw, json.dumps(payload, ensure_ascii=False)[:300]


def run_gws(
    args: list[str], *, cwd: Path, context: str | None = None, timeout: int = 120, retry_transient: bool = False
) -> dict[str, Any]:
    """Run `gws` with `--format json` in an isolated working directory and parse its JSON response."""
    gws_bin = shutil.which("gws")
    if not gws_bin:
        raise RuntimeError("`gws` not found on PATH; install github:googleworkspace/cli and run `dot login workspace`.")
    label = context or f"gws {' '.join(args[:3])}"
    cmd = [gws_bin, *args, *([] if "--format" in args else ["--format", "json"])]
    last_msg = ""
    for attempt in range(2 if retry_transient else 1):
        try:
            proc = subprocess.run(
                cmd, cwd=cwd, stdin=subprocess.DEVNULL, capture_output=True, text=True, check=False, timeout=timeout
            )
        except subprocess.TimeoutExpired as exc:
            raise RuntimeError(f"{label} timed out after {timeout} s; check its state before rerunning.") from exc
        if proc.returncode == 0:
            return parse_gws_json(proc.stdout, context=label)
        raw_err, last_msg = _summarize_gws_error(proc.stderr, proc.stdout, proc.returncode)
        if attempt == 0 and retry_transient and "HTTP request failed" in raw_err:
            time.sleep(1.0)
            continue
        break
    raise RuntimeError(f"{label} failed: {last_msg}")


def find_existing(folder_id: str, name: str, *, target_mime: str | None, cwd: Path) -> dict[str, Any] | None:
    esc = lambda s: s.replace("\\", "\\\\").replace("'", "\\'")  # noqa: E731
    clauses = [f"'{folder_id}' in parents", f"name = '{esc(name)}'", "trashed = false"]
    if target_mime:
        clauses.append(f"mimeType = '{esc(target_mime)}'")
    query, matches, page_token = " and ".join(clauses), [], None
    while True:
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
        if not (page_token := data.get("nextPageToken")):
            return matches[0] if matches else None


def _file_md5_and_size(path: Path) -> tuple[str, int]:
    digest, total = hashlib.md5(usedforsecurity=False), 0
    with path.open("rb") as handle:
        while chunk := handle.read(65536):
            digest.update(chunk)
            total += len(chunk)
    return digest.hexdigest(), total


def _resolve_target(
    existing_id: str | None,
    folder_id: str | None,
    *,
    derived_name: str,
    final_mime: str,
    target_mime: str | None,
    cwd: Path,
) -> str | None:
    if existing_id is not None:
        cur = run_gws(
            [
                "drive",
                "files",
                "get",
                "--params",
                json.dumps({"fileId": existing_id, "supportsAllDrives": True, "fields": "id,mimeType,trashed"}),
            ],
            cwd=cwd,
            retry_transient=True,
        )
        if cur.get("trashed") is True:
            raise ValueError(f"Refusing drive.files.update on trashed file {existing_id}.")
        cur_mime = cur.get("mimeType")
        if not isinstance(cur_mime, str) or not cur_mime:
            raise RuntimeError(f"Existing file {existing_id} metadata missing mimeType.")
        if cur_mime == GOOGLE_DOC_MIME:
            raise ValueError(
                f"Refusing drive.files.update on existing Google Doc {existing_id} (drops comments/suggestions); "
                "patch via documents.batchUpdate or create a new sibling file."
            )
        if target_mime and cur_mime != target_mime:
            raise ValueError(f"Existing file {existing_id} has mimeType {cur_mime!r}, expected {target_mime!r}.")
        if not target_mime and cur_mime.startswith("application/vnd.google-apps."):
            raise ValueError(
                f"Existing file {existing_id} is Google-native ({cur_mime!r}); pass matching --target-mime."
            )
        return existing_id
    if (
        folder_id
        and (found := find_existing(folder_id, derived_name, target_mime=final_mime, cwd=cwd))
        and isinstance(found.get("id"), str)
    ):
        if final_mime == GOOGLE_DOC_MIME:
            raise ValueError(
                f"Google Doc {derived_name!r} already exists (id={found['id']}); refusing drive.files.update "
                "(drops comments/suggestions). Patch via documents.batchUpdate or choose a distinct --name."
            )
        return found["id"]
    return None


def verify_readback(
    uploaded_id: str,
    fields: str,
    *,
    target_mime: str | None,
    protect_copy: bool,
    is_native: bool,
    local_md5: str,
    local_size: int,
    cwd: Path,
) -> dict[str, Any]:
    """Read back an uploaded Drive file and verify non-trashed state, MIME, copy lock, MD5, and size."""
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
    if target_mime and verified.get("mimeType") != target_mime:
        raise RuntimeError(f"Read-back mimeType mismatch: expected {target_mime}, got {verified.get('mimeType')}.")
    if protect_copy and verified.get("copyRequiresWriterPermission") is not True:
        raise RuntimeError(f"Read-back failed: copyRequiresWriterPermission not enabled for {uploaded_id}.")
    if not is_native:
        if verified.get("md5Checksum") != local_md5:
            raise RuntimeError(f"Read-back MD5 missing or mismatch for {uploaded_id}.")
        raw_size = verified.get("size")
        try:
            parsed_size = -1 if isinstance(raw_size, bool) or not isinstance(raw_size, (int, str)) else int(raw_size)
        except ValueError:
            parsed_size = -1
        if parsed_size != local_size:
            raise RuntimeError(f"Read-back size missing or mismatch for {uploaded_id}.")
    return verified


def upload_file(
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
    src = source.resolve()
    if not src.is_file() or src.stat().st_size == 0:
        raise ValueError(f"Source file must exist and be non-empty: {source}")
    if bool(drive_folder) == bool(file_id):
        raise ValueError("Provide exactly one of --drive-folder or --file-id.")
    folder_id = validate_drive_id(drive_folder, "--drive-folder") if drive_folder else None
    existing_id = validate_drive_id(file_id, "--file-id") if file_id else None
    val_ct = validate_mime_type(content_type, "--content-type") if content_type else None
    val_tm = validate_mime_type(target_mime, "--target-mime") if target_mime else None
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
        shutil.copy2(src, staged)
        local_md5, local_size = _file_md5_and_size(staged)
        target_id = _resolve_target(
            existing_id,
            folder_id,
            derived_name=derived_name,
            final_mime=final_mime,
            target_mime=val_tm,
            cwd=tmp_dir,
        )
        fields = "id,name,mimeType,webViewLink,trashed,md5Checksum,size" + (
            ",copyRequiresWriterPermission" if protect_copy else ""
        )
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
        cmd = [
            "drive",
            "files",
            "update" if target_id else "create",
            "--params",
            json.dumps(params),
            *(["--json", json.dumps(metadata)] if metadata else []),
            "--upload",
            staged.name,
            "--upload-content-type",
            upload_mime,
        ]
        uploaded_id = run_gws(cmd, cwd=tmp_dir).get("id")
        if not isinstance(uploaded_id, str) or not uploaded_id:
            raise RuntimeError("Drive upload response missing file id.")
        verified = verify_readback(
            uploaded_id,
            fields,
            target_mime=val_tm,
            protect_copy=protect_copy,
            is_native=is_native,
            local_md5=local_md5,
            local_size=local_size,
            cwd=tmp_dir,
        )
        return {
            "ok": True,
            "action": "updated" if target_id else "created",
            "id": uploaded_id,
            "name": verified.get("name"),
            "mimeType": verified.get("mimeType"),
            "webViewLink": verified.get("webViewLink"),
        }


def main(argv: list[str] | None = None) -> int:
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
        sys.stderr.write((json.dumps({"error": str(exc)}) if args.json_output else f"Error: {exc}") + "\n")
        return 1
    if args.json_output:
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    else:
        for key, value in payload.items():
            sys.stdout.write(f"{key}: {value}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
