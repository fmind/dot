"""Input loading, MIME detection, spec path containment, and question validation for `decision`."""

from __future__ import annotations

import base64
import json
import mimetypes
import os
import re
import stat
from collections.abc import Callable, Mapping, Sequence
from pathlib import Path
from typing import Any, Literal

MAX_QUESTIONS = 1000
MAX_OPTIONS = 255
MAX_INLINE_BYTES = 20 * 1024 * 1024

_QUESTION_ID_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_-]*$")
_STDLIB_MIMETYPES = mimetypes.MimeTypes(filenames=())

_TEXT_MIME_TYPES: frozenset[str] = frozenset(
    [
        "application/javascript",
        "application/json",
        "application/toml",
        "application/x-javascript",
        "application/x-sh",
        "application/x-yaml",
        "application/xml",
        "application/yaml",
    ]
)
_IMAGE_MIME_TYPES: frozenset[str] = frozenset(
    ["image/bmp", "image/gif", "image/heic", "image/heif", "image/jpeg", "image/png", "image/tiff", "image/webp"]
)
_DOCUMENT_MIME_TYPES: frozenset[str] = frozenset(
    [
        "application/msword",
        "application/pdf",
        "application/vnd.ms-excel",
        "application/vnd.ms-powerpoint",
        "application/vnd.oasis.opendocument.presentation",
        "application/vnd.oasis.opendocument.spreadsheet",
        "application/vnd.oasis.opendocument.text",
        "application/vnd.openxmlformats-officedocument.presentationml.presentation",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        "application/vnd.openxmlformats-officedocument.wordprocessingml.template",
        "text/csv",
    ]
)
_AUDIO_MIME_TYPES: frozenset[str] = frozenset(
    [
        "audio/aac",
        "audio/aiff",
        "audio/alaw",
        "audio/flac",
        "audio/l16",
        "audio/m4a",
        "audio/mp3",
        "audio/mpeg",
        "audio/mulaw",
        "audio/ogg",
        "audio/opus",
        "audio/wav",
        "audio/webm",
    ]
)
_VIDEO_MIME_TYPES: frozenset[str] = frozenset(
    [
        "video/3gpp",
        "video/avi",
        "video/mov",
        "video/mp4",
        "video/mpeg",
        "video/mpg",
        "video/webm",
        "video/wmv",
        "video/x-flv",
    ]
)
_EXTENSION_MIME_MAP: dict[str, str] = {
    ".3gp": "video/3gpp",
    ".dotx": "application/vnd.openxmlformats-officedocument.wordprocessingml.template",
    ".flv": "video/x-flv",
    ".m4a": "audio/m4a",
    ".mp3": "audio/mp3",
    ".mpg": "video/mpg",
    ".opus": "audio/opus",
    ".toml": "application/toml",
}
_MIME_ALIASES: dict[str, str] = {
    "audio/vnd.wave": "audio/wav",
    "audio/x-aiff": "audio/aiff",
    "audio/x-flac": "audio/flac",
    "audio/x-m4a": "audio/m4a",
    "audio/x-wav": "audio/wav",
    "image/jpg": "image/jpeg",
    "video/quicktime": "video/mov",
    "video/vnd.avi": "video/avi",
    "video/x-ms-wmv": "video/wmv",
    "video/x-msvideo": "video/avi",
}
_MAGIC_PREFIXES: tuple[tuple[bytes | tuple[bytes, ...], str], ...] = (
    (b"%PDF-", "application/pdf"),
    (b"\x89PNG\r\n\x1a\n", "image/png"),
    (b"\xff\xd8\xff", "image/jpeg"),
    ((b"GIF87a", b"GIF89a"), "image/gif"),
    (b"BM", "image/bmp"),
    ((b"II*\x00", b"MM\x00*"), "image/tiff"),
    (b"fLaC", "audio/flac"),
    (b"OggS", "audio/ogg"),
    (b"\x1a\x45\xdf\xa3", "video/webm"),
)
_RIFF_MIMES: dict[bytes, str] = {b"WEBP": "image/webp", b"WAVE": "audio/wav", b"AVI ": "video/avi"}
_FTYP_MIMES: dict[bytes, str] = {
    b"heic": "image/heic",
    b"heix": "image/heic",
    b"hevc": "image/heic",
    b"hevx": "image/heic",
    b"mif1": "image/heif",
    b"msf1": "image/heif",
    b"M4A ": "audio/m4a",
    b"qt  ": "video/mov",
}
_QUESTION_KEYS: frozenset[str] = frozenset({"type", "instructions", "criteria"})
REQUEST_KEYS: frozenset[str] = frozenset(
    {"input", "input_file", "input_files", "questions", "project", "model", "location"}
)

Modality = Literal["text", "image", "document", "audio", "video"]


class UsageError(Exception):
    """Invalid CLI invocation, question specification, or input."""


class OperationalError(Exception):
    """Runtime, authentication, project resolution, or API error."""


def _normalize_mime_type(mime_type: str) -> str:
    cleaned = mime_type.split(";", 1)[0].strip().lower()
    return _MIME_ALIASES.get(cleaned, cleaned)


def _is_mp3_frame_sync(data: bytes) -> bool:
    return (
        len(data) >= 3
        and data[0] == 0xFF
        and (data[1] & 0xE0) == 0xE0
        and (data[1] & 0x18) != 0x08
        and (data[1] & 0x06) == 0x02
        and (data[2] & 0xF0) != 0xF0
        and (data[2] & 0x0C) != 0x0C
    )


def _sniff_magic_mime(data: bytes) -> str | None:
    for prefix, mime in _MAGIC_PREFIXES:
        if data.startswith(prefix):
            return mime
    if len(data) >= 12 and data[:4] == b"RIFF":
        return _RIFF_MIMES.get(data[8:12])
    if data.startswith(b"ID3") or _is_mp3_frame_sync(data):
        return "audio/mp3"
    if len(data) >= 12 and data[4:8] == b"ftyp":
        return _FTYP_MIMES.get(data[8:12], "video/mp4")
    return None


def _classify_mime(mime_type: str) -> Modality | None:
    normalized = _normalize_mime_type(mime_type)
    if normalized in _DOCUMENT_MIME_TYPES:
        return "document"
    if normalized in _IMAGE_MIME_TYPES:
        return "image"
    if normalized in _AUDIO_MIME_TYPES:
        return "audio"
    if normalized in _VIDEO_MIME_TYPES:
        return "video"
    if normalized.startswith("text/") or normalized in _TEXT_MIME_TYPES:
        return "text"
    return None


def _detect_mime_type(path: Path, data: bytes, override: str | None) -> tuple[Modality, str]:
    if override is not None:
        normalized = _normalize_mime_type(override)
        modality = _classify_mime(normalized)
        if modality is None:
            raise UsageError(f"unsupported --mime-type {override!r}")
        return modality, normalized

    for resolver in (
        lambda: _EXTENSION_MIME_MAP.get(path.suffix.lower()),
        lambda: _STDLIB_MIMETYPES.guess_type(path.name)[0],
        lambda: _sniff_magic_mime(data),
        lambda: mimetypes.guess_type(path.name)[0],
    ):
        if (raw_mime := resolver()) is not None:
            normalized = _normalize_mime_type(raw_mime)
            if (modality := _classify_mime(normalized)) is not None:
                return modality, normalized

    if b"\x00" not in data:
        try:
            data.decode("utf-8")
        except UnicodeDecodeError as error:
            raise UsageError(
                f"{path}: unrecognized binary file; pass --mime-type if it is a supported media format"
            ) from error
        return "text", "text/plain"
    raise UsageError(f"{path}: unrecognized binary file; pass --mime-type if it is a supported media format")


def resolve_spec_file_path(raw_path: Any, *, base_dir: Path | None, field_name: str) -> Path:
    """Resolve a relative file path inside a --request spec, rejecting absolute paths, symlinks, and escapes."""
    if not isinstance(raw_path, str) or not raw_path.strip() or "\x00" in raw_path:
        raise UsageError(f"{field_name} entries must be non-empty relative file path strings")
    rel = Path(raw_path)
    if rel.is_absolute() or raw_path.startswith("~") or ".." in rel.parts:
        raise UsageError(f"{field_name} must stay within the request directory (no absolute or '..' paths): {raw_path}")
    root = (Path.cwd() if base_dir is None else base_dir).resolve()
    current = root
    for part in rel.parts:
        if part in ("", "."):
            continue
        current = current / part
        try:
            info = current.lstat()
        except OSError as error:
            raise UsageError(f"cannot read input file {current}: {error.strerror or error}") from error
        if stat.S_ISLNK(info.st_mode):
            raise UsageError(f"{field_name} refuses symlinked path: {raw_path}")
    try:
        resolved = current.resolve(strict=True)
    except OSError as error:
        raise UsageError(f"cannot read input file {current}: {error.strerror or error}") from error
    if not resolved.is_relative_to(root):
        raise UsageError(f"{field_name} escapes request directory: {raw_path}")
    return resolved


def read_regular_file(path: Path, *, max_bytes: int | None = None, no_follow: bool = False) -> bytes:
    limit = MAX_INLINE_BYTES if max_bytes is None else max_bytes
    flags = os.O_RDONLY | getattr(os, "O_NONBLOCK", 0)
    if no_follow:
        flags |= getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
    except OSError as error:
        raise UsageError(f"cannot read input file {path}: {error.strerror or error}") from error
    try:
        with os.fdopen(fd, "rb") as handle:
            st = os.fstat(handle.fileno())
            if not stat.S_ISREG(st.st_mode):
                raise UsageError(f"input path is not a regular file: {path}")
            if st.st_size > limit:
                limit_mib = limit // (1024 * 1024)
                raise UsageError(f"input file exceeds {limit_mib} MiB inline limit: {path}")
            data = handle.read(limit + 1)
    except OSError as error:
        raise UsageError(f"cannot read input file {path}: {error.strerror or error}") from error
    if len(data) > limit:
        limit_mib = limit // (1024 * 1024)
        raise UsageError(f"input file exceeds {limit_mib} MiB inline limit: {path}")
    if not data:
        raise UsageError(f"input file is empty: {path}")
    return data


def read_stdin_bytes(stdin: Any, *, max_bytes: int | None = None) -> bytes:
    limit = MAX_INLINE_BYTES if max_bytes is None else max_bytes
    isatty = getattr(stdin, "isatty", None)
    if callable(isatty):
        try:
            if isatty():
                raise UsageError("no input provided on stdin; pass FILE, '-', or --request PATH")
        except OSError, ValueError:
            pass
    buffer = getattr(stdin, "buffer", None)
    if buffer is not None:
        raw = buffer.read(limit + 1)
        data = raw if isinstance(raw, bytes) else bytes(raw)
    else:
        text = stdin.read(limit + 1)
        data = text.encode("utf-8") if isinstance(text, str) else bytes(text)
    if len(data) > limit:
        limit_mib = limit // (1024 * 1024)
        raise UsageError(f"stdin exceeds {limit_mib} MiB inline limit")
    if not data:
        raise UsageError("stdin is empty")
    return data


def _bytes_to_block(data: bytes, *, source_label: str, modality: Modality, mime_type: str) -> dict[str, Any]:
    if modality == "text":
        if b"\x00" in data:
            raise UsageError(f"{source_label}: text input contains NUL bytes")
        try:
            text = data.decode("utf-8")
        except UnicodeDecodeError as error:
            raise UsageError(f"{source_label}: input is not valid UTF-8 text") from error
        if not text.strip():
            raise UsageError(f"{source_label}: text input is empty")
        return {"type": "text", "text": text}
    return {"type": modality, "mime_type": mime_type, "data": base64.b64encode(data).decode("ascii")}


def _check_inline_budget(total_bytes: int, added: int, *, label: str = "combined inputs") -> int:
    total_bytes += added
    if total_bytes > MAX_INLINE_BYTES:
        limit_mib = MAX_INLINE_BYTES // (1024 * 1024)
        raise UsageError(f"{label} exceed {limit_mib} MiB inline limit")
    return total_bytes


def single_block_to_input(block: dict[str, Any]) -> str | list[dict[str, Any]]:
    return str(block["text"]) if block["type"] == "text" else [block]


def collect_blocks(
    items: Sequence[Any], loader: Callable[[Any], tuple[dict[str, Any], int]], *, label: str = "combined inputs"
) -> list[dict[str, Any]]:
    blocks: list[dict[str, Any]] = []
    total_bytes = 0
    for item in items:
        block, size = loader(item)
        total_bytes = _check_inline_budget(total_bytes, size, label=label)
        blocks.append(block)
    return blocks


def load_file_block(
    path: Path, *, mime_override: str | None, max_bytes: int | None = None, no_follow: bool = False
) -> tuple[dict[str, Any], int]:
    data = read_regular_file(path, max_bytes=max_bytes, no_follow=no_follow)
    modality, mime_type = _detect_mime_type(path, data, mime_override)
    return _bytes_to_block(data, source_label=str(path), modality=modality, mime_type=mime_type), len(data)


def load_stdin_block(
    stdin: Any, *, mime_override: str | None, max_bytes: int | None = None
) -> tuple[dict[str, Any], int]:
    data = read_stdin_bytes(stdin, max_bytes=max_bytes)
    if mime_override is not None:
        normalized = _normalize_mime_type(mime_override)
        modality = _classify_mime(normalized)
        if modality is None:
            raise UsageError(f"unsupported --mime-type {mime_override!r}")
        return _bytes_to_block(data, source_label="stdin", modality=modality, mime_type=normalized), len(data)
    return _bytes_to_block(data, source_label="stdin", modality="text", mime_type="text/plain"), len(data)


def load_structured_source(path_spec: str, *, stdin: Any) -> Any:
    raw = read_stdin_bytes(stdin) if path_spec == "-" else read_regular_file(Path(path_spec))
    label = "stdin" if path_spec == "-" else path_spec
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError as error:
        raise UsageError(f"{label}: spec is not valid UTF-8") from error
    try:
        return json.loads(text)
    except json.JSONDecodeError:
        pass
    except RecursionError as error:
        raise UsageError(f"{label}: invalid JSON/YAML document") from error
    import yaml

    try:
        return yaml.safe_load(text)
    except (yaml.YAMLError, RecursionError) as error:
        raise UsageError(f"{label}: invalid JSON/YAML document") from error


def _split_optional_id(spec: str, *, fallback_id_fn: Callable[[], str]) -> tuple[str, str]:
    if "=" in spec:
        prefix, rest = spec.split("=", 1)
        candidate = prefix.strip()
        if candidate and _QUESTION_ID_RE.fullmatch(candidate):
            return candidate, rest.strip()
    return fallback_id_fn(), spec.strip()


def parse_yes_no_flag(spec: str, *, fallback_id_fn: Callable[[], str]) -> tuple[str, dict[str, Any]]:
    qid, instructions = _split_optional_id(spec, fallback_id_fn=fallback_id_fn)
    return qid, validate_question(qid, {"type": "noul", "instructions": instructions})


def parse_choice_flag(spec: str, *, fallback_id_fn: Callable[[], str]) -> tuple[str, dict[str, Any]]:
    if "::" not in spec:
        raise UsageError("--choice: expected '[ID=]QUESTION::OPT[=DESC]|OPT[=DESC]...'")
    head, tail = spec.split("::", 1)
    qid, instructions = _split_optional_id(head, fallback_id_fn=fallback_id_fn)
    criteria: dict[str, str] = {}
    for entry in (part.strip() for part in tail.split("|") if part.strip()):
        label, sep, description = entry.partition("=")
        label, description = label.strip(), description.strip() if sep else ""
        if not label:
            raise UsageError(f"--choice {qid!r}: option label cannot be empty")
        if label in criteria:
            raise UsageError(f"--choice {qid!r}: duplicate option label {label!r}")
        criteria[label] = description
    return qid, validate_question(qid, {"type": "choice", "instructions": instructions, "criteria": criteria})


def parse_score_flag(spec: str, *, fallback_id_fn: Callable[[], str]) -> tuple[str, dict[str, Any]]:
    if "::" not in spec:
        raise UsageError("--score: expected '[ID=]QUESTION::LEVEL|LEVEL...'")
    head, tail = spec.split("::", 1)
    qid, instructions = _split_optional_id(head, fallback_id_fn=fallback_id_fn)
    levels = [part.strip() for part in tail.split("|") if part.strip()]
    return qid, validate_question(qid, {"type": "score", "instructions": instructions, "criteria": levels})


def _validate_noul_criteria(qid: str, criteria: Any) -> dict[str, str] | None:
    if criteria is None:
        return None
    if not isinstance(criteria, Mapping):
        raise UsageError(f"question {qid!r}: noul criteria must be a mapping")
    if unknown := set(criteria) - {"true_description", "false_description"}:
        raise UsageError(f"question {qid!r}: unknown noul criteria keys {sorted(unknown)}")
    cleaned: dict[str, str] = {}
    for key, val in criteria.items():
        if not isinstance(val, str):
            raise UsageError(f"question {qid!r}: noul criteria {key!r} must be a string")
        cleaned[key] = val
    return cleaned


def _validate_choice_criteria(qid: str, criteria: Any) -> dict[str, str]:
    if not isinstance(criteria, Mapping) or len(criteria) < 2:
        raise UsageError(f"question {qid!r}: choice criteria must map at least 2 option labels to descriptions")
    if len(criteria) > MAX_OPTIONS:
        raise UsageError(f"question {qid!r}: choice criteria cannot exceed {MAX_OPTIONS} options")
    cleaned: dict[str, str] = {}
    for label, desc in criteria.items():
        if not isinstance(label, str) or not label.strip():
            raise UsageError(f"question {qid!r}: choice option labels must be non-empty strings")
        if desc is not None and not isinstance(desc, str):
            raise UsageError(f"question {qid!r}: choice option {label!r} description must be a string")
        cleaned[label] = "" if desc is None else desc
    return cleaned


def _validate_score_criteria(qid: str, criteria: Any) -> list[str]:
    if not isinstance(criteria, list) or len(criteria) < 2:
        raise UsageError(f"question {qid!r}: score criteria must be a list of at least 2 ordered levels")
    if len(criteria) > MAX_OPTIONS:
        raise UsageError(f"question {qid!r}: score criteria cannot exceed {MAX_OPTIONS} levels")
    cleaned: list[str] = []
    for item in criteria:
        if not isinstance(item, str) or not item.strip():
            raise UsageError(f"question {qid!r}: score levels must be non-empty strings")
        cleaned.append(item)
    return cleaned


def validate_question(qid: str, raw: Any) -> dict[str, Any]:
    if not isinstance(qid, str) or not qid.strip():
        raise UsageError("question identifier must be a non-empty string")
    if not isinstance(raw, Mapping):
        raise UsageError(f"question {qid!r}: expected a mapping")
    if unknown := sorted(str(k) for k in raw if k not in _QUESTION_KEYS):
        raise UsageError(f"question {qid!r}: unknown keys {', '.join(unknown)}")
    qtype = "noul" if raw.get("type") == "yes_no" else raw.get("type")
    if qtype not in {"noul", "choice", "score"}:
        raise UsageError(f"question {qid!r}: unsupported type {qtype!r} (expected 'noul', 'choice', or 'score')")
    instructions = raw.get("instructions")
    if isinstance(instructions, str):
        if not instructions.strip():
            raise UsageError(f"question {qid!r}: instructions cannot be empty")
    elif not isinstance(instructions, (Mapping, list)) or not instructions:
        raise UsageError(
            f"question {qid!r}: instructions cannot be empty"
            if isinstance(instructions, (Mapping, list))
            else f"question {qid!r}: instructions must be a non-empty string or content block(s)"
        )
    validated: dict[str, Any] = {"type": qtype, "instructions": instructions}
    if qtype == "noul":
        if (cleaned := _validate_noul_criteria(qid, raw.get("criteria"))) is not None:
            validated["criteria"] = cleaned
    elif qtype == "choice":
        validated["criteria"] = _validate_choice_criteria(qid, raw.get("criteria"))
    else:
        validated["criteria"] = _validate_score_criteria(qid, raw.get("criteria"))
    return validated


def validate_questions_mapping(raw_questions: Any) -> dict[str, dict[str, Any]]:
    if not isinstance(raw_questions, Mapping) or not raw_questions:
        raise UsageError("questions must be a non-empty mapping of question IDs to question specs")
    if len(raw_questions) > MAX_QUESTIONS:
        raise UsageError(f"too many questions ({len(raw_questions)}); maximum is {MAX_QUESTIONS}")
    validated: dict[str, dict[str, Any]] = {}
    for qid, spec in raw_questions.items():
        if not isinstance(qid, str) or not qid.strip():
            raise UsageError("question identifier must be a non-empty string")
        validated[qid] = validate_question(qid, spec)
    return validated


def _normalize_input_block(entry: Mapping[str, Any], *, base_dir: Path | None) -> tuple[dict[str, Any], int]:
    if "file" in entry:
        path = resolve_spec_file_path(entry["file"], base_dir=base_dir, field_name="input block 'file'")
        mime_override = entry.get("mime_type")
        if mime_override is not None and not isinstance(mime_override, str):
            raise UsageError("input block 'mime_type' must be a string")
        return load_file_block(path, mime_override=mime_override, no_follow=True)
    block_type = entry.get("type")
    if block_type not in {"text", "image", "document", "audio", "video"}:
        raise UsageError(f"unsupported input block type {block_type!r}")
    payload = dict(entry)
    text_val, data_val = payload.get("text"), payload.get("data")
    size = (
        len(text_val.encode("utf-8"))
        if isinstance(text_val, str)
        else (len(data_val) if isinstance(data_val, str) else 0)
    )
    return payload, size


def _resolve_inline_spec_input(raw_input: Any, *, base_dir: Path | None) -> str | list[dict[str, Any]]:
    if isinstance(raw_input, str):
        if not raw_input.strip():
            raise UsageError("request 'input' string cannot be empty")
        return raw_input
    if isinstance(raw_input, Mapping):
        block, _ = _normalize_input_block(raw_input, base_dir=base_dir)
        return [block]
    if isinstance(raw_input, list) and raw_input:

        def load_entry(entry: Any) -> tuple[dict[str, Any], int]:
            if isinstance(entry, str):
                if not entry.strip():
                    raise UsageError("request 'input' list cannot contain empty strings")
                return {"type": "text", "text": entry}, len(entry.encode("utf-8"))
            if isinstance(entry, Mapping):
                return _normalize_input_block(entry, base_dir=base_dir)
            raise UsageError("request 'input' list items must be strings or content block mappings")

        return collect_blocks(raw_input, load_entry)
    raise UsageError("request 'input' must be a non-empty string, content block, or list of content blocks")


def resolve_request_input(
    spec: Mapping[str, Any], *, base_dir: Path | None, mime_override: str | None
) -> str | list[dict[str, Any]]:
    has_input = "input" in spec and spec["input"] is not None
    has_file = "input_file" in spec and spec["input_file"] is not None
    has_files = "input_files" in spec and spec["input_files"] is not None
    if sum((has_input, has_file, has_files)) != 1:
        raise UsageError("request spec must define exactly one of 'input', 'input_file', or 'input_files'")
    if has_file:
        path = resolve_spec_file_path(spec["input_file"], base_dir=base_dir, field_name="input_file")
        block, _ = load_file_block(path, mime_override=mime_override, no_follow=True)
        return single_block_to_input(block)
    if has_files:
        raw_files = spec["input_files"]
        if not isinstance(raw_files, list) or not raw_files:
            raise UsageError("input_files must be a non-empty list of file paths")
        if mime_override is not None and len(raw_files) > 1:
            raise UsageError("--mime-type cannot be used with multiple input files")
        return collect_blocks(
            raw_files,
            lambda item: load_file_block(
                resolve_spec_file_path(item, base_dir=base_dir, field_name="input_files"),
                mime_override=mime_override,
                no_follow=True,
            ),
            label="combined input files",
        )
    if mime_override is not None:
        raise UsageError("--mime-type cannot be used with a request spec that defines 'input'")
    return _resolve_inline_spec_input(spec["input"], base_dir=base_dir)
