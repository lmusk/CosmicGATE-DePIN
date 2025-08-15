import toga
from toga.style import Pack
from travertino.constants import COLUMN, CENTER


class CustomAlert(toga.Window):
    """
    A simple alert-like window with a message and an OK button.
    """
    def __init__(self, title, message, on_ok=None):
        super().__init__(title=title, size=(300, 150))

        self.message_label = toga.Label(message, style=Pack(padding=10))
        self.ok_button = toga.Button("OK", on_press=self.ok_clicked, style=Pack(padding=10))

        box = toga.Box(children=[self.message_label, self.ok_button],
                       style=Pack(direction=COLUMN, alignment=CENTER, padding=10))
        self.content = box
        self.on_ok = on_ok

    def ok_clicked(self, widget):
        if self.on_ok:
            self.on_ok()
        self.close()