import logging
import re
import threading
import traceback
import sys

from helpers.queues import log_queue  # queue that the Toga GUI consumes

__all__ = [
    "TogaLogHandler",
    "ExcludeLibrariesFilter",
    "setup_logging",
]


class TogaLogHandler(logging.Handler):
    """Forward formatted log records to *log_queue* for the GUI."""

    def emit(self, record: logging.LogRecord):
        try:
            log_queue.put(self.format(record))
        except Exception:  # pragma: no cover
            self.handleError(record)


class ExcludeLibrariesFilter(logging.Filter):
    """Silence chatty third-party download / HTTP chatter.

    ▸ Skip any record whose *logger name* starts with a known prefix.
    ▸ Skip any record whose **message text** matches one of the compiled
      regex patterns (file-lock, connection noise, etc.).
    """

    _NAME_PREFIXES = (
        "requests",          # requests.packages.urllib3 …
        "urllib3",           # connectionpool debug
        "huggingface_hub",   # HF hub / filelock progress
    )

    _MSG_PATTERNS = (
        re.compile(r"^Attempting to acquire lock"),
        re.compile(r"^Lock \d+ acquired"),
        re.compile(r"^Starting new HTTPS connection"),
        # raw HTTP request lines emitted by urllib3
        re.compile(r"^https?://.* \"[A-Z]+ /.+ HTTP/1"),
    )

    def filter(self, record: logging.LogRecord) -> bool:  # True == keep
        # fast path – filter by logger name prefix
        for prefix in self._NAME_PREFIXES:
            if record.name.startswith(prefix):
                return False

        # filter by message content
        msg = record.getMessage()
        for pat in self._MSG_PATTERNS:
            if pat.match(msg):
                return False

        return True  # keep everything else


# ---------------------------------------------------------------------------
# Public helper to install our handler & filter on the root logger
# ---------------------------------------------------------------------------

def setup_logging(to_console: bool = True):
    """Configure root logger for both console **and** Toga GUI.

    Parameters
    ----------
    to_console : bool, default=True
        If *True*, also emit logs to *stderr* so developers can see them in
        the terminal. Set *False* in production if the GUI is the only target.
    """

    root = logging.getLogger()
    root.setLevel(logging.DEBUG)

    # wipe any default handlers installed by third-party libs / stdlib
    root.handlers.clear()

    # — console handler ------------------------------------------------------
    if to_console:
        con = logging.StreamHandler()
        con.setLevel(logging.DEBUG)
        con.setFormatter(logging.Formatter("%(asctime)s [%(levelname)s] %(name)s: %(message)s"))
        root.addHandler(con)

    # — GUI handler ----------------------------------------------------------
    gui = TogaLogHandler()
    gui.setLevel(logging.DEBUG)
    gui.setFormatter(logging.Formatter("%(asctime)s [%(levelname)s] %(message)s"))
    gui.addFilter(ExcludeLibrariesFilter())
    root.addHandler(gui)


def _log_uncaught(exc_type, exc_value, exc_tb):
    """Hook for sys.excepthook → log + still print to stderr."""
    logging.critical(
        "Uncaught exception %s: %s\n%s",
        exc_type.__name__,
        exc_value,
        "".join(traceback.format_tb(exc_tb)),
    )
    # pass through to default handler (prints to stderr)
    sys.__excepthook__(exc_type, exc_value, exc_tb)

def _thread_hook(args: threading.ExceptHookArgs):
    logging.critical(
        "Uncaught exception in thread %s: %s\n%s",
        args.thread.name,
        args.exc_value,
        "".join(traceback.format_tb(args.exc_traceback)),
    )
    # still invoke default behaviour (terminates the thread)
    if args.exc_type:
        sys.__excepthook__(args.exc_type, args.exc_value, args.exc_traceback)

def install_exception_hooks():
    """Call once at startup after setup_logging()."""
    sys.excepthook = _log_uncaught
    if hasattr(threading, "excepthook"):          # Python ≥3.8
        threading.excepthook = _thread_hook