"""Stdlib OOXML 16:9 .pptx builder for rendered slide PNGs and notes."""

from __future__ import annotations

import os
import tempfile
import zipfile
from contextlib import suppress
from pathlib import Path
from xml.sax.saxutils import escape as xml_escape

SLIDE_CX, SLIDE_CY = 9144000, 5143500  # 10 in x 5.625 in at 914400 EMU/in (16:9)
_NS_CT = "http://schemas.openxmlformats.org/package/2006/content-types"
_NS_REL = "http://schemas.openxmlformats.org/package/2006/relationships"
_NS_OD = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
_NS_P = "http://schemas.openxmlformats.org/presentationml/2006/main"
_NS_A = "http://schemas.openxmlformats.org/drawingml/2006/main"
_XML_HDR = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
_P_NS = f'xmlns:a="{_NS_A}" xmlns:r="{_NS_OD}" xmlns:p="{_NS_P}"'
_GRP_HDR = (
    '<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>'
    '<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>'
)
_CLR_MAP = (
    '<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" '
    'accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>'
)


def _xml_attr(value: str) -> str:
    return xml_escape(value, {'"': "&quot;"})


def _rels_xml(entries: list[tuple[str, str, str]]) -> bytes:
    items = "".join(
        f'<Relationship Id="{xml_escape(rid)}" Type="{xml_escape(rt)}" Target="{xml_escape(t)}"/>'
        for rid, rt, t in entries
    )
    return f'{_XML_HDR}<Relationships xmlns="{_NS_REL}">{items}</Relationships>'.encode()


def _notes_slide_xml(note_text: str, *, lang: str = "en-US") -> bytes:
    esc_lang = _xml_attr(lang.strip() or "en-US")
    paras = note_text.splitlines() if note_text else []
    p_xml = (
        "".join(
            f'<a:p><a:r><a:rPr lang="{esc_lang}"/><a:t>{xml_escape(ln)}</a:t></a:r></a:p>'
            if ln
            else f'<a:p><a:endParaRPr lang="{esc_lang}"/></a:p>'
            for ln in paras
        )
        if paras
        else f'<a:p><a:endParaRPr lang="{esc_lang}"/></a:p>'
    )
    return (
        f"{_XML_HDR}<p:notes {_P_NS}><p:cSld><p:spTree>{_GRP_HDR}"
        '<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr>'
        '<p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>'
        '<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>'
        f'<p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>{p_xml}</p:txBody></p:sp>'
        "</p:spTree></p:cSld></p:notes>"
    ).encode()


def _slide_xml(index: int) -> bytes:
    return (
        f"{_XML_HDR}<p:sld {_P_NS}><p:cSld><p:spTree>{_GRP_HDR}"
        f'<p:pic><p:nvPicPr><p:cNvPr id="2" name="Slide {index}"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>'
        '<p:blipFill><a:blip r:embed="rId2" cstate="print"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>'
        f'<p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="{SLIDE_CX}" cy="{SLIDE_CY}"/></a:xfrm>'
        '<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic></p:spTree></p:cSld></p:sld>'
    ).encode()


def theme_xml(theme_name: str) -> bytes:
    """Build the OpenXML theme1.xml document for Fmind or client neutral styling."""
    cleaned = theme_name.strip() or "Fmind"
    is_fmind = cleaned.lower() == "fmind"
    name = _xml_attr("Fmind" if is_fmind else cleaned)
    font, a1, a2 = ("Google Sans", "174EA6", "00636D") if is_fmind else ("Arial", "2F3542", "57606F")
    return (
        f'{_XML_HDR}<a:theme xmlns:a="{_NS_A}" name="{name}"><a:themeElements><a:clrScheme name="{name}">'
        '<a:dk1><a:srgbClr val="202124"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>'
        '<a:dk2><a:srgbClr val="595D62"/></a:dk2><a:lt2><a:srgbClr val="F1F3F4"/></a:lt2>'
        f'<a:accent1><a:srgbClr val="{a1}"/></a:accent1><a:accent2><a:srgbClr val="{a2}"/></a:accent2>'
        '<a:accent3><a:srgbClr val="934900"/></a:accent3><a:accent4><a:srgbClr val="0D652D"/></a:accent4>'
        '<a:accent5><a:srgbClr val="681DA8"/></a:accent5><a:accent6><a:srgbClr val="A50E0E"/></a:accent6>'
        f'<a:hlink><a:srgbClr val="{a1}"/></a:hlink><a:folHlink><a:srgbClr val="681DA8"/></a:folHlink>'
        f'</a:clrScheme><a:fontScheme name="{name}">'
        f'<a:majorFont><a:latin typeface="{font}"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>'
        f'<a:minorFont><a:latin typeface="{font}"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont>'
        f'</a:fontScheme><a:fmtScheme name="{name}">'
        "<a:fillStyleLst>"
        '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>'
        '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>'
        '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>'
        "</a:fillStyleLst>"
        "<a:lnStyleLst>"
        '<a:ln w="6350"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>'
        '<a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>'
        '<a:ln w="12700"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>'
        "</a:lnStyleLst>"
        "<a:effectStyleLst>"
        "<a:effectStyle><a:effectLst/></a:effectStyle>"
        "<a:effectStyle><a:effectLst/></a:effectStyle>"
        "<a:effectStyle><a:effectLst/></a:effectStyle>"
        "</a:effectStyleLst>"
        "<a:bgFillStyleLst>"
        '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>'
        '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>'
        '<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>'
        "</a:bgFillStyleLst>"
        "</a:fmtScheme></a:themeElements></a:theme>"
    ).encode()


def _static_parts(n: int, title: str, theme_name: str) -> dict[str, bytes]:
    ct_base = "application/vnd.openxmlformats-officedocument"
    overrides = [
        ("/ppt/presentation.xml", f"{ct_base}.presentationml.presentation.main+xml"),
        ("/ppt/slideMasters/slideMaster1.xml", f"{ct_base}.presentationml.slideMaster+xml"),
        ("/ppt/slideLayouts/slideLayout1.xml", f"{ct_base}.presentationml.slideLayout+xml"),
        ("/ppt/notesMasters/notesMaster1.xml", f"{ct_base}.presentationml.notesMaster+xml"),
        ("/ppt/theme/theme1.xml", f"{ct_base}.theme+xml"),
        ("/docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml"),
        *[
            part
            for i in range(1, n + 1)
            for part in (
                (f"/ppt/slides/slide{i}.xml", f"{ct_base}.presentationml.slide+xml"),
                (f"/ppt/notesSlides/notesSlide{i}.xml", f"{ct_base}.presentationml.notesSlide+xml"),
            )
        ],
    ]
    pres_rels = [
        ("rId1", f"{_NS_OD}/slideMaster", "slideMasters/slideMaster1.xml"),
        *[(f"rId{i + 1}", f"{_NS_OD}/slide", f"slides/slide{i}.xml") for i in range(1, n + 1)],
        (f"rId{n + 2}", f"{_NS_OD}/notesMaster", "notesMasters/notesMaster1.xml"),
        (f"rId{n + 3}", f"{_NS_OD}/theme", "theme/theme1.xml"),
    ]
    sld_ids = "".join(f'<p:sldId id="{255 + i}" r:id="rId{i + 1}"/>' for i in range(1, n + 1))
    return {
        "[Content_Types].xml": (
            f'{_XML_HDR}<Types xmlns="{_NS_CT}">'
            '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
            '<Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>'
            + "".join(f'<Override PartName="{p}" ContentType="{ct}"/>' for p, ct in overrides)
            + "</Types>"
        ).encode(),
        "_rels/.rels": _rels_xml(
            [
                ("rId1", f"{_NS_OD}/officeDocument", "ppt/presentation.xml"),
                (
                    "rId2",
                    "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties",
                    "docProps/core.xml",
                ),
            ]
        ),
        "docProps/core.xml": (
            f'{_XML_HDR}<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" '
            f'xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>{xml_escape(title)}</dc:title></cp:coreProperties>'
        ).encode(),
        "ppt/presentation.xml": (
            f'{_XML_HDR}<p:presentation {_P_NS}><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>'
            f'<p:notesMasterIdLst><p:notesMasterId r:id="rId{n + 2}"/></p:notesMasterIdLst><p:sldIdLst>{sld_ids}</p:sldIdLst>'
            f'<p:sldSz cx="{SLIDE_CX}" cy="{SLIDE_CY}" type="screen16x9"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>'
        ).encode(),
        "ppt/_rels/presentation.xml.rels": _rels_xml(pres_rels),
        "ppt/theme/theme1.xml": theme_xml(theme_name),
        "ppt/slideMasters/slideMaster1.xml": (
            f'{_XML_HDR}<p:sldMaster {_P_NS}><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg>'
            f'<p:spTree>{_GRP_HDR}</p:spTree></p:cSld>{_CLR_MAP}<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>'
            "<p:txStyles><p:titleStyle/><p:bodyStyle/><p:otherStyle/></p:txStyles></p:sldMaster>"
        ).encode(),
        "ppt/slideMasters/_rels/slideMaster1.xml.rels": _rels_xml(
            [
                ("rId1", f"{_NS_OD}/slideLayout", "../slideLayouts/slideLayout1.xml"),
                ("rId2", f"{_NS_OD}/theme", "../theme/theme1.xml"),
            ]
        ),
        "ppt/slideLayouts/slideLayout1.xml": (
            f'{_XML_HDR}<p:sldLayout {_P_NS} type="blank" preserve="1"><p:cSld name="Blank"><p:spTree>{_GRP_HDR}</p:spTree></p:cSld></p:sldLayout>'
        ).encode(),
        "ppt/slideLayouts/_rels/slideLayout1.xml.rels": _rels_xml(
            [("rId1", f"{_NS_OD}/slideMaster", "../slideMasters/slideMaster1.xml")]
        ),
        "ppt/notesMasters/notesMaster1.xml": (
            f"{_XML_HDR}<p:notesMaster {_P_NS}><p:cSld><p:spTree>{_GRP_HDR}</p:spTree></p:cSld>{_CLR_MAP}</p:notesMaster>"
        ).encode(),
        "ppt/notesMasters/_rels/notesMaster1.xml.rels": _rels_xml([("rId1", f"{_NS_OD}/theme", "../theme/theme1.xml")]),
    }


def build_pptx(
    slide_pngs: list[Path],
    output_pptx: Path,
    *,
    title: str,
    speaker_notes: dict[int, str] | None = None,
    lang: str = "en-US",
    theme_name: str = "Fmind",
) -> Path:
    """Pack rendered 16:9 PNG slides and optional speaker notes into a stdlib OOXML .pptx."""
    if not slide_pngs:
        raise ValueError("Cannot build .pptx with zero slide PNGs.")
    if output_pptx.is_symlink():
        raise ValueError(f"Refusing to overwrite symlinked PPTX path: {output_pptx}")
    notes = speaker_notes or {}
    output_pptx.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{output_pptx.name}.", suffix=".tmp", dir=output_pptx.parent)
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as handle:
            with zipfile.ZipFile(handle, "w", compression=zipfile.ZIP_DEFLATED) as zf:
                for name, data in _static_parts(len(slide_pngs), title, theme_name).items():
                    zf.writestr(name, data)
                for idx, png_path in enumerate(slide_pngs, start=1):
                    media = f"slide-{idx:02d}.png"
                    zf.writestr(f"ppt/media/{media}", png_path.read_bytes(), compress_type=zipfile.ZIP_STORED)
                    zf.writestr(f"ppt/slides/slide{idx}.xml", _slide_xml(idx))
                    zf.writestr(
                        f"ppt/slides/_rels/slide{idx}.xml.rels",
                        _rels_xml(
                            [
                                ("rId1", f"{_NS_OD}/slideLayout", "../slideLayouts/slideLayout1.xml"),
                                ("rId2", f"{_NS_OD}/image", f"../media/{media}"),
                                ("rId3", f"{_NS_OD}/notesSlide", f"../notesSlides/notesSlide{idx}.xml"),
                            ]
                        ),
                    )
                    zf.writestr(f"ppt/notesSlides/notesSlide{idx}.xml", _notes_slide_xml(notes.get(idx, ""), lang=lang))
                    zf.writestr(
                        f"ppt/notesSlides/_rels/notesSlide{idx}.xml.rels",
                        _rels_xml(
                            [
                                ("rId1", f"{_NS_OD}/slide", f"../slides/slide{idx}.xml"),
                                ("rId2", f"{_NS_OD}/notesMaster", "../notesMasters/notesMaster1.xml"),
                            ]
                        ),
                    )
            handle.flush()
            os.fchmod(handle.fileno(), 0o600)
            os.fsync(handle.fileno())
        tmp_path.replace(output_pptx)
    except BaseException:
        with suppress(OSError):
            tmp_path.unlink()
        raise
    return output_pptx
