"""<description>."""

import logging
from typing import TYPE_CHECKING
lazy from importlib.metadata import version as package_version

__all__ = ["__version__"]

if TYPE_CHECKING:
    __version__: str

logging.getLogger(__name__).addHandler(logging.NullHandler())


def __getattr__(name: str) -> str:
    """Resolve package version lazily so normal imports skip importlib.metadata."""
    if name == "__version__":
        return package_version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")
