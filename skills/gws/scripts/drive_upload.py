#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.15"
# dependencies = []
# ///
"""Upload or upsert a local file to Google Drive via isolated gws with read-back verification."""

import argparse
import contextlib
import dataclasses
import hashlib
import json
import mimetypes
import os
import re
import shutil
import subprocess
import sys
import tempfile
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Any

GOOGLE_DOC_MIME = "application/vnd.google-apps.document"
GOOGLE_NATIVE_PREFIX = "application/vnd.google-apps."
MAX_LIST_PAGES = 100
DEFAULT_TIMEOUT_S = 120.0

DRIVE_ID_RE = re.compile(r"^[A-Za-z0-9_-]{8,128}$")
MIME_TYPE_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]{0,126}$")
SAFE_SUFFIX_RE = re.compile(r"^\.[A-Za-z0-9]{1,10}$")

MIME_OVERRIDES: dict[str, str] = {
    ".csv": "text/csv",
    ".gz": "application/gzip",
    ".htm": "text/html",
    ".html": "text/html",
    ".md": "text/markdown",
    ".pdf": "application/pdf",
    ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
    ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}


class UploadError(RuntimeError):
    """Operational or verification error during Drive upload."""


class UsageError(ValueError):
    """CLI validation error (maps to exit code 2)."""


@dataclasses.dataclass(frozen=True)
class UploadPlan:
    """Validated upload inputs and derived Drive metadata."""

    source: Path
    size: int
    folder_id: str | None
    existing_id: str | None
    upload_mime: str
    target_mime: str | None
    final_mime: str
    is_native: bool
    explicit_name: str | None
    derived_name: str
    protect_copy: bool
    create_only: bool = False


def guess_mime(path: Path) -> str:
    """Return media type using Office/Markdown overrides before stdlib lookup."""
    ext = path.suffix.lower()
    if ext in MIME_OVERRIDES:
        return MIME_OVERRIDES[ext]
    guessed, _ = mimetypes.guess_type(path.name)
    return guessed or "application/octet-stream"


def _validate_drive_id(value: str, label: str) -> str:
    cleaned = value.strip()
    if not DRIVE_ID_RE.match(cleaned):
        msg = f"invalid {label}: expected 8-128 characters from [A-Za-z0-9_-]"
        raise UsageError(msg)
    return cleaned


def _validate_mime(value: str, label: str) -> str:
    cleaned = value.strip()
    if not MIME_TYPE_RE.match(cleaned):
        msg = f"invalid {label}: expected a valid RFC 6838 type/subtype"
        raise UsageError(msg)
    return cleaned


def _validate_name(value: str, label: str) -> str:
    cleaned = value.strip()
    if (
        not cleaned
        or cleaned in {".", ".."}
        or "/" in cleaned
        or "\\" in cleaned
        or any(ord(ch) < 0x20 or ord(ch) == 0x7F for ch in cleaned)
    ):
        msg = f"invalid {label}: must be a single filename without slashes or control characters"
        raise UsageError(msg)
    return cleaned


def _escape_drive_query(value: str) -> str:
    return value.replace("\\", "\\\\").replace("'", "\\'")


_GWS_STDERR_NOISE_PREFIXES = (
    "Using keyring backend:",
    "This is not an officially supported Google product.",
)


def _resolve_gws_env(caller_dir: Path) -> dict[str, str]:
    """Preserve repo-scoped mise GOOGLE_WORKSPACE_CLI_* vars before entering a temp cwd."""
    env = dict(os.environ)
    if env.get("GOOGLE_WORKSPACE_CLI_CONFIG_DIR"):
        return env
    mise_bin = shutil.which("mise")
    if not mise_bin:
        return env
    try:
        proc = subprocess.run(
            [mise_bin, "env", "--json"],
            cwd=caller_dir,
            capture_output=True,
            text=True,
            timeout=15.0,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired) as err:
        msg = (
            f"failed to resolve mise env for GOOGLE_WORKSPACE_CLI_CONFIG_DIR: {err}; "
            "export GOOGLE_WORKSPACE_CLI_CONFIG_DIR explicitly or fix mise.toml"
        )
        raise UploadError(msg) from err
    if proc.returncode != 0:
        detail = _extract_gws_error(proc.stdout, proc.stderr)
        suffix = f": {detail}" if detail else ""
        msg = (
            f"mise env --json failed (exit {proc.returncode}){suffix}; "
            "export GOOGLE_WORKSPACE_CLI_CONFIG_DIR explicitly or trust/fix mise.toml"
        )
        raise UploadError(msg)
    try:
        resolved = json.loads(proc.stdout)
    except json.JSONDecodeError as err:
        msg = (
            f"mise env --json returned invalid JSON: {err}; "
            "export GOOGLE_WORKSPACE_CLI_CONFIG_DIR explicitly or fix mise.toml"
        )
        raise UploadError(msg) from err
    if not isinstance(resolved, dict):
        msg = (
            "mise env --json response was not a JSON object; "
            "export GOOGLE_WORKSPACE_CLI_CONFIG_DIR explicitly or fix mise.toml"
        )
        raise UploadError(msg)
    for key, value in resolved.items():
        if isinstance(key, str) and key.startswith("GOOGLE_WORKSPACE_CLI_") and isinstance(value, str) and value:
            env.setdefault(key, value)
    return env


def _extract_gws_error(stdout: str, stderr: str) -> str:
    """Return the actionable gws error message instead of keyring startup banners."""
    if stdout.strip():
        with contextlib.suppress(json.JSONDecodeError):
            parsed = json.loads(stdout)
            if isinstance(parsed, dict) and parsed.get("error") is not None:
                err = parsed["error"]
                if isinstance(err, dict):
                    code = err.get("code")
                    message = err.get("message") or str(err)
                    return f"{code}: {message}" if code is not None else str(message)
                return str(err)
    for line in stderr.splitlines():
        cleaned = line.strip()
        if cleaned and not cleaned.startswith(_GWS_STDERR_NOISE_PREFIXES):
            return cleaned
    for line in stdout.splitlines():
        cleaned = line.strip()
        if cleaned:
            return cleaned
    return ""


def _run_gws_json(
    gws_bin: str,
    args: Sequence[str],
    cwd: Path,
    *,
    env: Mapping[str, str] | None = None,
) -> dict[str, Any]:
    proc = subprocess.run(
        [gws_bin, *args, "--format", "json"],
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        timeout=DEFAULT_TIMEOUT_S,
        check=False,
    )
    if proc.returncode != 0:
        cmd_label = " ".join(args[:3]) if args else "gws"
        detail = _extract_gws_error(proc.stdout, proc.stderr)
        suffix = f": {detail}" if detail else ""
        msg = f"gws {cmd_label} failed (exit {proc.returncode}){suffix}"
        raise UploadError(msg)
    try:
        parsed = json.loads(proc.stdout)
    except json.JSONDecodeError as err:
        msg = f"gws returned invalid JSON: {err}"
        raise UploadError(msg) from err
    if not isinstance(parsed, dict):
        msg = "gws response was not a JSON object"
        raise UploadError(msg)
    if parsed.get("error") is not None:
        msg = f"gws API error: {parsed['error']}"
        raise UploadError(msg)
    return parsed


def _find_existing_in_folder(
    gws_bin: str,
    cwd: Path,
    plan: UploadPlan,
    *,
    env: Mapping[str, str] | None = None,
) -> dict[str, Any] | None:
    folder_id = plan.folder_id or ""
    clauses = [
        f"'{folder_id}' in parents",
        f"name = '{_escape_drive_query(plan.derived_name)}'",
        "trashed = false",
        f"mimeType = '{_escape_drive_query(plan.final_mime)}'",
    ]
    query = " and ".join(clauses)
    matches: list[dict[str, Any]] = []
    seen_tokens: set[str] = set()
    page_token = ""
    for _ in range(MAX_LIST_PAGES):
        params: dict[str, Any] = {
            "q": query,
            "fields": "nextPageToken,incompleteSearch,files(id,name,mimeType,webViewLink)",
            "pageSize": 20,
            "supportsAllDrives": True,
            "includeItemsFromAllDrives": True,
        }
        if page_token:
            params["pageToken"] = page_token
        data = _run_gws_json(gws_bin, ["drive", "files", "list", "--params", json.dumps(params)], cwd, env=env)
        if data.get("incompleteSearch") is True:
            msg = f"drive search for '{plan.derived_name}' in folder {folder_id} was incomplete; specify --file-id"
            raise UploadError(msg)
        files = data.get("files") or []
        if isinstance(files, list):
            matches.extend(f for f in files if isinstance(f, dict))
        if len(matches) > 1:
            msg = (
                f"multiple Drive files ({len(matches)}+) match '{plan.derived_name}' "
                f"in folder {folder_id}; specify --file-id"
            )
            raise UploadError(msg)
        next_tok = data.get("nextPageToken")
        if not next_tok:
            return matches[0] if len(matches) == 1 else None
        if not isinstance(next_tok, str) or next_tok in seen_tokens:
            msg = f"drive pagination failed for '{plan.derived_name}' in folder {folder_id}; specify --file-id"
            raise UploadError(msg)
        seen_tokens.add(next_tok)
        page_token = next_tok
    msg = f"drive pagination exceeded {MAX_LIST_PAGES} pages; specify --file-id"
    raise UploadError(msg)


def _check_existing_by_id(
    gws_bin: str,
    cwd: Path,
    plan: UploadPlan,
    *,
    env: Mapping[str, str] | None = None,
) -> str:
    existing_id = plan.existing_id or ""
    params = {"fileId": existing_id, "supportsAllDrives": True, "fields": "id,mimeType,trashed"}
    cur = _run_gws_json(gws_bin, ["drive", "files", "get", "--params", json.dumps(params)], cwd, env=env)
    if cur.get("trashed") is True:
        msg = f"refusing drive.files.update on trashed file {existing_id}"
        raise UploadError(msg)
    cur_mime = str(cur.get("mimeType") or "")
    if not cur_mime:
        msg = f"existing file {existing_id} metadata missing mimeType"
        raise UploadError(msg)
    if cur_mime == GOOGLE_DOC_MIME:
        msg = (
            f"refusing drive.files.update on existing Google Doc {existing_id} "
            "(drops comments/suggestions); patch via documents.batchUpdate or create a sibling file"
        )
        raise UploadError(msg)
    if not plan.target_mime and cur_mime.startswith(GOOGLE_NATIVE_PREFIX):
        msg = f"existing file {existing_id} is Google-native ('{cur_mime}'); pass matching --target-mime"
        raise UploadError(msg)
    if cur_mime != plan.final_mime:
        msg = f"existing file {existing_id} has mimeType '{cur_mime}', expected '{plan.final_mime}'"
        raise UploadError(msg)
    return existing_id


def _resolve_target_id(
    gws_bin: str,
    cwd: Path,
    plan: UploadPlan,
    *,
    env: Mapping[str, str] | None = None,
) -> str | None:
    if plan.existing_id:
        return _check_existing_by_id(gws_bin, cwd, plan, env=env)
    if not plan.folder_id:
        return None
    found = _find_existing_in_folder(gws_bin, cwd, plan, env=env)
    if found is None:
        return None
    found_id = str(found.get("id") or "")
    if not found_id:
        msg = f"existing Drive match for '{plan.derived_name}' is missing a valid file id"
        raise UploadError(msg)
    if plan.create_only:
        msg = f"file '{plan.derived_name}' already exists in folder {plan.folder_id} (id={found_id}); refusing overwrite under --create-only"
        raise UploadError(msg)
    if plan.final_mime == GOOGLE_DOC_MIME:
        msg = (
            f"google Doc '{plan.derived_name}' already exists (id={found_id}); refusing drive.files.update "
            "(drops comments/suggestions): patch via documents.batchUpdate or choose a distinct --name"
        )
        raise UploadError(msg)
    return found_id


def _parse_remote_size(raw: Any) -> int:
    if isinstance(raw, int) and not isinstance(raw, bool):
        return raw
    if isinstance(raw, str) and raw.isdigit():
        return int(raw)
    return -1


def _verify_readback(
    verified: Mapping[str, Any],
    file_id: str,
    local_md5: str,
    local_size: int,
    plan: UploadPlan,
) -> None:
    if verified.get("trashed") is True:
        msg = f"read-back failed: file {file_id} is trashed"
        raise UploadError(msg)
    if verified.get("mimeType") != plan.final_mime:
        msg = f"read-back mimeType mismatch: expected {plan.final_mime}, got {verified.get('mimeType')}"
        raise UploadError(msg)
    if plan.protect_copy and verified.get("copyRequiresWriterPermission") is not True:
        msg = f"read-back failed: copyRequiresWriterPermission not enabled for {file_id}"
        raise UploadError(msg)
    if plan.is_native:
        return
    if verified.get("md5Checksum") != local_md5:
        msg = f"read-back MD5 missing or mismatch for {file_id}"
        raise UploadError(msg)
    if _parse_remote_size(verified.get("size")) != local_size:
        msg = f"read-back size missing or mismatch for {file_id}"
        raise UploadError(msg)


def _stage_and_hash(src: Path, dst: Path) -> tuple[str, int]:
    digest = hashlib.md5(usedforsecurity=False)
    total = 0
    with src.open("rb") as inp, os.fdopen(os.open(dst, os.O_CREAT | os.O_WRONLY | os.O_TRUNC, 0o600), "wb") as out:
        while chunk := inp.read(65536):
            digest.update(chunk)
            out.write(chunk)
            total += len(chunk)
    return digest.hexdigest(), total


def build_plan(args: argparse.Namespace) -> UploadPlan:
    """Validate flags and source file, returning a normalized UploadPlan."""
    raw_src = Path(args.source)
    if raw_src.is_symlink():
        msg = f"refusing symlink source file: {args.source}"
        raise UploadError(msg)
    if not raw_src.is_file() or (size := raw_src.stat().st_size) == 0:
        msg = f"source file must exist and be non-empty: {args.source}"
        raise UploadError(msg)
    if bool(args.drive_folder) == bool(args.file_id):
        msg = "provide exactly one of --drive-folder or --file-id"
        raise UsageError(msg)
    folder_id = _validate_drive_id(args.drive_folder, "--drive-folder") if args.drive_folder else None
    existing_id = _validate_drive_id(args.file_id, "--file-id") if args.file_id else None
    upload_mime = _validate_mime(args.content_type, "--content-type") if args.content_type else guess_mime(raw_src)
    target_mime = _validate_mime(args.target_mime, "--target-mime") if args.target_mime else None
    final_mime = target_mime or upload_mime
    is_native = final_mime.startswith(GOOGLE_NATIVE_PREFIX)
    explicit_name = _validate_name(args.name, "--name") if args.name is not None else None
    derived_name = (
        explicit_name
        if explicit_name is not None
        else _validate_name(raw_src.stem if is_native else raw_src.name, "--name")
    )
    if existing_id and final_mime == GOOGLE_DOC_MIME:
        msg = (
            "refusing drive.files.update on an existing Google Doc (drops comments/suggestions); "
            "patch via documents.batchUpdate or create a sibling file"
        )
        raise UploadError(msg)
    if args.create_only and existing_id:
        msg = "--create-only cannot be combined with --file-id"
        raise UsageError(msg)
    return UploadPlan(
        source=raw_src.resolve(),
        size=size,
        folder_id=folder_id,
        existing_id=existing_id,
        upload_mime=upload_mime,
        target_mime=target_mime,
        final_mime=final_mime,
        is_native=is_native,
        explicit_name=explicit_name,
        derived_name=derived_name,
        protect_copy=bool(args.protect_copy),
        create_only=bool(args.create_only),
    )


def _dry_run_report(plan: UploadPlan) -> dict[str, Any]:
    remote_name = plan.explicit_name if plan.existing_id else plan.derived_name
    out: dict[str, Any] = {
        "ok": True,
        "dry_run": True,
        "source": str(plan.source),
        "remote_name": remote_name or "",
        "upload_content_type": plan.upload_mime,
        "target_mime": plan.final_mime,
        "size": plan.size,
    }
    if plan.folder_id:
        out["drive_folder"] = plan.folder_id
    if plan.existing_id:
        out["file_id"] = plan.existing_id
    if plan.protect_copy:
        out["protect_copy"] = True
    if plan.create_only:
        out["create_only"] = True
    return out


def _build_upload_cmd(plan: UploadPlan, target_id: str | None, staged_name: str, fields: str) -> list[str]:
    meta: dict[str, Any] = {}
    if target_id is None:
        meta["name"] = plan.derived_name
        meta["parents"] = [plan.folder_id]
        if plan.target_mime:
            meta["mimeType"] = plan.target_mime
    elif plan.explicit_name is not None:
        meta["name"] = plan.explicit_name
    if plan.protect_copy:
        meta["copyRequiresWriterPermission"] = True
    params: dict[str, Any] = {"supportsAllDrives": True, "fields": fields}
    op = "update" if target_id else "create"
    if target_id:
        params["fileId"] = target_id
    cmd = ["drive", "files", op, "--params", json.dumps(params)]
    if meta:
        cmd.extend(["--json", json.dumps(meta)])
    cmd.extend(["--upload", staged_name, "--upload-content-type", plan.upload_mime])
    return cmd


def run_upload(plan: UploadPlan, *, dry_run: bool) -> dict[str, Any]:
    """Execute or dry-run the validated Drive upload plan."""
    if dry_run:
        return _dry_run_report(plan)
    gws_bin = shutil.which("gws")
    if not gws_bin:
        msg = "gws executable not found on PATH"
        raise UploadError(msg)
    gws_env = _resolve_gws_env(Path.cwd())
    suffix = plan.source.suffix if SAFE_SUFFIX_RE.match(plan.source.suffix) else ""
    with tempfile.TemporaryDirectory(prefix="gws-upload-") as tmp_str:
        tmp_dir = Path(tmp_str)
        tmp_dir.chmod(0o700)
        os.close(os.open(tmp_dir / ".env", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
        staged = tmp_dir / f"upload{suffix}"
        local_md5, local_size = _stage_and_hash(plan.source, staged)
        if local_size == 0:
            msg = f"source file must exist and be non-empty: {plan.source}"
            raise UploadError(msg)
        target_id = _resolve_target_id(gws_bin, tmp_dir, plan, env=gws_env)
        fields = "id,name,mimeType,webViewLink,trashed,md5Checksum,size"
        if plan.protect_copy:
            fields += ",copyRequiresWriterPermission"
        uploaded = _run_gws_json(gws_bin, _build_upload_cmd(plan, target_id, staged.name, fields), tmp_dir, env=gws_env)
        uploaded_id = str(uploaded.get("id") or "")
        if not uploaded_id:
            msg = "drive upload response missing file id"
            raise UploadError(msg)
        action = "updated" if target_id else "created"
        get_params = {"fileId": uploaded_id, "supportsAllDrives": True, "fields": fields}
        try:
            verified = _run_gws_json(
                gws_bin,
                ["drive", "files", "get", "--params", json.dumps(get_params)],
                tmp_dir,
                env=gws_env,
            )
            _verify_readback(verified, uploaded_id, local_md5, local_size, plan)
        except (UploadError, OSError, subprocess.TimeoutExpired) as err:
            msg = f"drive file {uploaded_id} was {action}, but read-back failed: {err}"
            raise UploadError(msg) from err
        reported_size = _parse_remote_size(verified.get("size"))
        if reported_size < 0:
            reported_size = 0 if plan.is_native else local_size
        return {
            "ok": True,
            "action": action,
            "id": uploaded_id,
            "name": verified.get("name", ""),
            "mimeType": verified.get("mimeType", ""),
            "webViewLink": verified.get("webViewLink", ""),
            "size": reported_size,
            "protect_copy": bool(verified.get("copyRequiresWriterPermission", False)),
        }


def main(argv: Sequence[str] | None = None) -> int:
    """Parse arguments, execute Drive upload, and print text or JSON report."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("source", metavar="SOURCE", help="Local file path to upload")
    parser.add_argument(
        "--drive-folder",
        help="Target Drive folder ID (upserts same-name non-Doc files unless --create-only is set)",
    )
    parser.add_argument("--file-id", help="Existing Drive file ID to update in place")
    parser.add_argument("--name", help="Remote Drive filename")
    parser.add_argument("--content-type", help="Source MIME type override")
    parser.add_argument("--target-mime", help="Target Drive MIME type")
    parser.add_argument("--protect-copy", action="store_true", help="Set copyRequiresWriterPermission=true")
    parser.add_argument(
        "--create-only", action="store_true", help="Fail instead of overwriting an existing file in --drive-folder"
    )
    parser.add_argument("-n", "--dry-run", action="store_true", help="Validate inputs and print upload plan")
    parser.add_argument("-j", "--json", action="store_true", help="Emit deterministic structured JSON")
    as_json = False
    try:
        args = parser.parse_args(argv)
        as_json = bool(args.json)
        report = run_upload(build_plan(args), dry_run=bool(args.dry_run))
        if as_json:
            sys.stdout.write(json.dumps(report, indent=2, ensure_ascii=False) + "\n")
        else:
            for key, value in report.items():
                sys.stdout.write(f"{key}: {value}\n")
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except UsageError as err:
        if as_json:
            sys.stderr.write(json.dumps({"error_code": "usage_error", "message": str(err)}) + "\n")
        else:
            sys.stderr.write(f"drive_upload: {err}\n")
        return 2
    except (UploadError, OSError, subprocess.TimeoutExpired) as err:
        if as_json:
            sys.stderr.write(json.dumps({"error_code": "runtime_error", "message": str(err)}) + "\n")
        else:
            sys.stderr.write(f"drive_upload: {err}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
