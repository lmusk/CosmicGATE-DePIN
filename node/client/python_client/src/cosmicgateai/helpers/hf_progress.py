# helpers/hf_progress.py  – Python 3.9 friendly
from typing import Any, Callable, Optional

from huggingface_hub.utils.tqdm import tqdm


def tqdm_factory(
    ui_cb: Callable[[int, int, Optional[str]], None],
    *,
    tag: Optional[str] = None,
):
    """
    Build a ``tqdm`` subclass that pushes progress updates to *ui_cb*.

    Parameters
    ----------
    ui_cb
        Callback that receives ``(downloaded, total, tag)`` after each
        progress update. *tag* may be ``None``.
    tag
        Optional identifier (e.g. model name). Forwarded unchanged to
        the callback so the UI can differentiate concurrent downloads.
    """

    class _TQDM(tqdm):
        # remember the tag on the instance
        _tag: Optional[str] = tag

        def __init__(self, *args: Any, **kwargs: Any):
            super().__init__(*args, **kwargs)
            if self.total:  # at construction → 0 %
                ui_cb(0, int(self.total), self._tag)

        # called by HF every time new bytes are written
        def update(self, n: int = 1):  # type: ignore[override]
            super().update(n)
            if self.total:
                ui_cb(int(self.n), int(self.total), self._tag)

        # make sure we emit one last event at 100 %
        def close(self):
            if self.total:
                ui_cb(int(self.total), int(self.total), self._tag)
            super().close()

    return _TQDM