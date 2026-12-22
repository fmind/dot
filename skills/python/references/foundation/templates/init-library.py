"""<description>."""

import logging
from importlib.metadata import version
from typing import TYPE_CHECKING

__all__ = ["__version__"]

if TYPE_CHECKING:
    __version__: str

logging.getLogger(__name__).addHandler(logging.NullHandler())


def __getattr__(name: str) -> str:
    """Resolve package version lazily so normal imports skip importlib.metadata."""
    if name == "__version__":
        return version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")
