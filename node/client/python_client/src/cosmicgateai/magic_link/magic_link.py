from __future__ import annotations

import asyncio
import contextlib
import http
import random
import sys
import threading
import time
from typing import Optional, Any
import http.server
import socketserver

import grpc
import toga
from helpers.secure_storage import SecureStorage
from toga.style import Pack
from pathlib import Path

__all__ = ["MagicLoginManager"]

from helpers.queues import ui_update_queue

from grpc_gen.protoFile_pb2 import RegisterRequest
from grpc_gen.protoFile_pb2_grpc import EnrollServiceStub

from config_utils.config import save_wallet, save_pub_key

from helpers.hardware import node_spec_json
from toga_cocoa.widgets import webview

MAX_RETRIES     = 2
RETRY_BACKOFF_S = 1.5

class MagicLoginManager:
    """Handle Magic Link authentication inside a Toga WebView window."""

    _toga_window: Optional[toga.Window] = None

    def __init__(self, html_filename: str = "index.html", *, window_title: str = "Magic Link Login", width: int = 800,
                 height: int = 600, resizable: bool = False, ) -> None:
        self.did_token: Optional[str] = None
        self.window_title = window_title
        self.width = width
        self.height = height
        self.port = 8080
        self.host = "localhost"
        self.resizable = resizable
        self.html_path = (Path(__file__).parent / html_filename).resolve()

    # ------------------------------------------------------------------

    def login_with_magic(self, app: toga.App) -> None:

        """Schedule creation of the WebView window *after* the event loop starts.

        Calling this inside `startup()` now queues the UI work for the first
        iteration of the event loop, ensuring everything is fully initialized
        before the window (and WebView) are created.
        """

        def _create_window_windows():
            # --- prepare HTML ----------------------------------------------------
            html_path = Path(__file__).parent / "index.html"
            html = html_path.read_text()

            magic_key = "pk_live_F141BACBE465D0AB"  # TODO: load securely
            html = html.replace("{{MAGIC_KEY}}", magic_key).replace("{{NODE_SPEC}}", node_spec_json())

            # --- start a one-file HTTP server on 127.0.0.1 -----------------------
            # choose an unused port
            origin = f"http://localhost:{self.port}"
            url = f"{origin}/index.html"

            class Handler(http.server.SimpleHTTPRequestHandler):
                def do_GET(self):
                    if self.path == "/index.html":
                        self.send_response(200)
                        self.send_header("Content-Type", "text/html; charset=utf-8")
                        self.end_headers()
                        self.wfile.write(html.encode("utf-8"))
                    else:
                        self.send_error(404)

                # silence console spam
                def log_message(self, fmt, *args):
                    pass

            httpd = socketserver.TCPServer(("localhost", self.port), Handler)
            httpd.allow_reuse_address = True
            threading.Thread(target=httpd.serve_forever, daemon=True).start()

            # --- WebView window ---------------------------------------------------
            web_view = toga.WebView(style=Pack(flex=1))
            win = toga.Window(title=self.window_title, size=(self.width, self.height), resizable=self.resizable, )

            def _on_close(window, **kwargs):
                if self.did_token is None:
                    # Show a warning dialog on the window itself
                    window.info_dialog(title="Warning", message="Please complete the login process")
                    return False  # veto the close
                return True  # allow the close once we have a token

            win.on_close = _on_close
            win.content = web_view
            win.show()

            # navigate after show(); now passes Toga URL validation
            web_view.url = url

            self._toga_window = win
            app.loop.create_task(self._poll_for_token(web_view))

        _create_window_windows()

    async def _poll_for_token(self, webview: toga.WebView) -> None:
        """Polls the hidden <input id="didToken"> every 100ms until it’s set."""
        while True:
            try:
                token = await webview.evaluate_javascript("document.getElementById('didToken').value")
            except Exception:
                token = None

            if token:
                # Got it!
                self.did_token = token
                #split token into parts
                parts = self.did_token.split("§")
                if len(parts) != 3:
                    self._toga_window.error_dialog(
                        title="Invalid Token",
                        message="The token format is invalid. Please try again.",
                    )
                    return

                try:
                    res = register_with_server(
                        director_addr=f"api.cosmicgate.ai:8889",
                        did_token=parts[0],
                        address=parts[1],
                    )
                    save_pub_key(parts[2])
                except Exception as e:
                    self._toga_window.error_dialog(
                        title="Registration Failed",
                        message=str(e),
                    )
                    return
                SecureStorage.save_token(res.jwt)
                save_wallet(res.public_address)
                ui_update_queue.put(("disconnected", "Initialising…"))
                # Close the window
                loop = self._toga_window.app.loop
                loop.call_soon_threadsafe(self._toga_window.close)
                return

            await asyncio.sleep(0.1)

def register_with_server(
    director_addr: str,
    did_token: str,
    address: str,
    timeout: float = 10.0,
) -> Any | None:
    """
    Exchange a Magic DID token for an app JWT via gRPC.

    • Closes the channel no matter what.
    • Retries UNAVAILABLE/DEADLINE_EXCEEDED up to MAX_RETRIES times.
    • Raises RuntimeError for any definitive failure.
    """
    attempt = 0
    while True:
        attempt += 1
        with contextlib.closing(grpc.insecure_channel(director_addr)) as channel:
            client = EnrollServiceStub(channel)
            try:
                resp = client.Register(
                    RegisterRequest(did_token=did_token, address=address),
                    timeout=timeout,
                )
                if not resp.jwt:
                    raise RuntimeError("server returned empty JWT")
                return resp                               # <-- success

            except grpc.RpcError as e:
                # transient?
                if e.code() in (
                    grpc.StatusCode.UNAVAILABLE,
                    grpc.StatusCode.DEADLINE_EXCEEDED,
                ) and attempt <= MAX_RETRIES:
                    time.sleep(RETRY_BACKOFF_S * attempt)
                    continue        # retry on same DID (backend never saw it)
                raise RuntimeError(f"gRPC Register failed: {e}") from e