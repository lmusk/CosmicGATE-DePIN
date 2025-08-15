import logging
import os
import threading

os.environ["PYTORCH_MPS_HIGH_WATERMARK_RATIO"] = "0.0"

import toga
from toga.style import Pack
from toga.style.pack import COLUMN, CENTER, HIDDEN, VISIBLE
from travertino.constants import BLUE, RED, ORANGE, WHITE, BLACK, ROW, END, START, LEFT

import client.client as cg_client
from client.client import run_node_stream
from config_utils.config import get_wallet, was_updated, delete_all
from config_utils.log_config import setup_logging, install_exception_hooks
from helpers.queues import log_queue, ui_update_queue
from helpers.secure_storage import SecureStorage
from magic_link.magic_link import MagicLoginManager
from widgets.model_picker import ModelPicker
from models_repo.models_catalog import candidates
from helpers.bootstrap import ensure_torch


def _init_torch() -> None:
    """
    Run ensure_torch() in a worker thread, post progress/status
    back to the GUI via ui_update_queue.
    """
    ui_update_queue.put(("initializing", "PyTorch loading..."))
    cg_client.torch = ensure_torch(
        status_cb=lambda m: ui_update_queue.put(("connected", m)),
        progress_cb=lambda d, t: ui_update_queue.put(("progress", (d, t, None))),
    )
    ui_update_queue.put(("disconnected", "PyTorch loaded!"))


class BackgroundTaskApp(toga.App):
    def startup(self):
        self.model_id = None

        self.main_window = toga.MainWindow(title="CosmicGate CommunityNet")

        # Track server on/off
        self.server_running = False

        SecureStorage.delete_token()

        # Load config if available
        wallet_value = get_wallet()  # "" if none stored

        # Label + single-line input for "Wallet"
        self.wallet_label = toga.Label(
            f"Wallet: {wallet_value}",
            style=Pack(
                margin_left=15,
                visibility=VISIBLE if wallet_value else HIDDEN,
                flex=1,
            ),
        )

        self.choose_btn = toga.Button(
            icon=toga.Icon("resources/settings.png"),
            on_press=self.show_model_picker,
            style=Pack(
                width=30,
                height=30,
                color="white",
                margin_right=10,  # row’s *inner* padding on the right
            ),
        )

        self.button_row = toga.Box(
            children=[self.wallet_label, self.choose_btn],
            style=Pack(
                direction=ROW,
                alignment=CENTER,  # cross-axis (vertical) centring
                padding_top=5,
                padding_bottom=5,
            ),
        )

        # A label for status
        self.status_label = toga.Label("Disconnected", style=Pack(margin_left=10, margin_right=10, ))

        # A toggle button
        self.toggle_button = toga.Button("Connect", on_press=self.on_toggle_button_press, enabled=False,
                                         style=Pack(margin_left=10, margin_right=10, margin_top=5, margin_bottom=5,
                                                    background_color=BLUE, color=WHITE))

        self.log_display = toga.MultilineTextInput(readonly=True, style=Pack(height=200, margin=10))

        self.progress_bar = toga.ProgressBar(max=1, value=0,
                                             style=Pack(width=500, margin=10, visibility=HIDDEN, height=0))

        self.solana_status = toga.Label(f"Solana Status: IDLE",
                                        style=Pack(margin_left=10, margin_right=10, margin_top=5, margin_bottom=5))

        self.progress_bar.show = False

        # Layout
        box = toga.Box(
            children=[self.button_row, self.toggle_button, self.status_label, self.progress_bar,
                      self.log_display, self.solana_status],
            style=Pack(direction=COLUMN, alignment=CENTER, margin=10), )

        self.main_window.content = box
        self.main_window.size = (300, 200)
        self.main_window.title = "CosmicGate CommunityNet"
        self.main_window.show()

        threading.Thread(target=_init_torch, daemon=True).start()

        if was_updated():
            logging.debug("Config schema was updated, deleting old data...")
            if SecureStorage.get_token() is not None:
                logging.debug("Deleting old token from secure storage...")
                SecureStorage.delete_token()
            else:
                logging.debug("No token present")


        self.magic_mgr = MagicLoginManager()
        if not SecureStorage.get_token():
            self.toggle_button.text = "Login needed"
            self.magic_mgr.login_with_magic(
                app=self,
            )
        else:
            self.magic_mgr.did_token = SecureStorage.get_token()
            self.toggle_button.enabled = True

        # Set up the WebView for Magic Link login

        # An event to signal "stop" to the background thread
        self.stop_event = threading.Event()
        self.worker_thread = None

        self.schedule_log_poll()
        self.schedule_ui_poll()

    def show_model_picker(self, widget):
        vram = cg_client.total_vram_gb()
        models = candidates(vram)  # helper you already wrote

        win = ModelPicker(self, models, self._model_chosen)
        self.windows.add(win)
        win.show()

    def _model_chosen(self, model_id: str):
        self.model_id = model_id
        logging.info(f"Selected model: {model_id}")
        # if the node is running, restart it
        if self.server_running:
            self.toggle_button.invoke()  # stop
            self.toggle_button.invoke()  # start with new model

    def on_toggle_button_press(self, widget):
        if not self.server_running:
            # Turn ON

            self.server_running = True
            self.status_label.text = "Starting server..."
            self.toggle_button.text = "Connecting..."
            self.toggle_button.style = Pack(padding=10, background_color=RED, color=WHITE)
            self.toggle_button.enabled = False

            # Clear any previous stop signal
            self.stop_event.clear()

            # Start background thread, passing the wallet value
            self.worker_thread = threading.Thread(
                target=run_node_stream,
                args=(self.stop_event, get_wallet(), self.model_id),  # ← pass model
                daemon=True,
            )
            self.worker_thread.start()

        else:
            # Turn OFF
            self.server_running = False
            self.status_label.text = "Disconnected"
            self.toggle_button.text = "Connect"
            self.toggle_button.style = Pack(padding=10, background_color=BLUE, color=WHITE)
            logging.info("Server stopped")

            # Signal the thread to stop
            self.stop_event.set()

    def schedule_log_poll(self):
        self.loop.call_later(0.3, self.schedule_log_poll)
        self.poll_logs()

    def schedule_ui_poll(self):
        self.loop.call_later(0.3, self.schedule_ui_poll)
        self.check_ui_queue()

    def poll_logs(self):
        while not log_queue.empty():
            line = log_queue.get_nowait()
            self.log_display.value += line + "\n"
            self.log_display.scroll_to_bottom()

    def check_ui_queue(self):
        while not ui_update_queue.empty():
            cmd, value = ui_update_queue.get_nowait()
            if cmd == "initializing":
                self.toggle_button.text = "Initializing..."
                self.toggle_button.style.background_color = ORANGE
                self.status_label.text = "Please wait..."
                self.toggle_button.enabled = False
                self.choose_btn.enabled = False
            if cmd == "connected":
                self.toggle_button.text = "Loading model..."
                self.toggle_button.style.background_color = ORANGE
                self.status_label.text = "Please wait, loading model pipeline..."
                self.toggle_button.enabled = False
                self.choose_btn.enabled = False
            elif cmd == "disconnected":
                self.toggle_button.text = "Connect"
                wallet_value = get_wallet()
                self.wallet_label.style.visibility = VISIBLE if wallet_value != "" else HIDDEN
                self.wallet_label.text = f"Wallet: {wallet_value}"
                self.toggle_button.style.background_color = BLUE
                self.status_label.text = "Disconnected"
                self.toggle_button.enabled = True
                self.choose_btn.enabled = True
            elif cmd == "ready":
                self.toggle_button.text = "Connected to Server"
                self.toggle_button.style.background_color = "#00FF00"  # Green
                self.toggle_button.style.color = BLACK
                self.status_label.text = "You are all set, waiting on jobs..."
                self.toggle_button.enabled = True
                self.choose_btn.enabled = True
            elif cmd == "progress":
                downloaded, total = value
                # first tick: show the bar
                if not self.progress_bar.show:
                    self.progress_bar.value = 0
                    self.progress_bar.show = True
                    self.progress_bar.style = Pack(width=500, padding=5, visibility=VISIBLE, height=20)
                    self.status_label.text = "Downloading dependencies..."
                    self.toggle_button.text = "Downloading Pytorch for CUDA"
                    self.toggle_button.style.background_color = ORANGE

                # update bar
                if total:
                    self.progress_bar.max = total / (1024 * 1024)
                    self.progress_bar.value = downloaded / (1024 * 1024)
                else:
                    # unknown size → indeterminate pulse
                    self.progress_bar.start()

                if total / (1024 * 1024) == downloaded / (1024 * 1024):
                    self.progress_bar.show = False
                    self.progress_bar.show = True
                    self.progress_bar.style = Pack(width=500, padding=5, visibility=HIDDEN, height=0)
            elif cmd == "progress_model":
                downloaded, total, model = value
                print(f"Progress update for model {model}: {downloaded}/{total} bytes")
                # first tick: show the bar
                if not self.progress_bar.show:
                    self.progress_bar.value = 0
                    self.progress_bar.show = True
                    self.progress_bar.style = Pack(width=500, padding=5, visibility=VISIBLE, height=20)
                    self.status_label.text = "Downloading models for inference..."
                    self.toggle_button.text = f"Downloading {model}"
                    self.toggle_button.style.background_color = ORANGE

                # update bar
                if total:
                    self.progress_bar.max = total
                    self.progress_bar.value = downloaded
                else:
                    # unknown size → indeterminate pulse
                    self.progress_bar.start()

                if total == downloaded:
                    self.progress_bar.show = False
                    self.progress_bar.show = True
                    self.progress_bar.style = Pack(width=500, padding=5, visibility=HIDDEN, height=0)
            elif cmd == "solana_ready":
                self.solana_status.text = f"Solana RPC connected ✓"
                self.solana_status.style = Pack(margin_left=15, margin_right=10, margin_top=5,
                                                margin_bottom=5)
            elif cmd == "solana_error":
                self.solana_status.text = value
            elif cmd == "generating":
                self.toggle_button.text = "Generating reqeust"
                self.toggle_button.style.background_color = "#f2ffbf"
                self.status_label.text = "Received request, generating response..."
                self.toggle_button.enabled = False
                self.choose_btn.enabled = False


_app_instance = None


def main():
    global _app_instance
    if _app_instance is None:
        setup_logging()
        install_exception_hooks()
        logging.info(f"Welcome to CosmicGate CommunityNet")
        _app_instance = BackgroundTaskApp("First App", "io.cosmicgate.communitynet")
    else:
        logging.info("BackgroundTaskApp instance already exists; returning existing instance.")
    return _app_instance
