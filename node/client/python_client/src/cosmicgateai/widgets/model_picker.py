# ui/model_picker.py  ─────────────────────────────────────────────────
import logging

import toga
from toga.style import Pack
from toga.style.pack import COLUMN, CENTER, HIDDEN, VISIBLE, ROW, RIGHT

class ModelPicker(toga.Window):
    def __init__(self, app, models, on_select):
        super().__init__(title="Choose model")
        self.on_select = on_select

        self.table = toga.Table(
            headings=["Model", "Min VRAM (GB)"],
            data=[(m["id"], str(m["min_vram"])) for m in models],
            style=Pack(flex=1),
        )
        ok_btn = toga.Button("Use selected",
                             on_press=self._accept,
                             style=Pack(padding=5))
        cancel_btn = toga.Button("Cancel", on_press=lambda w: self.close(),
                                 style=Pack(padding=5))

        btn_bar = toga.Box(
            children=[ok_btn, cancel_btn],
            style=Pack(
                direction=ROW,
                alignment=CENTER,  # cross-axis (vertical)
                padding=5,
            ),
        )

        box = toga.Box(
            children=[self.table, btn_bar],
            style=Pack(direction=COLUMN, padding=10, flex=1),
        )
        self.content = box

    def _accept(self, widget):
        row = self.table.selection
        if row is not None:
            model_id = row.model
            logging.debug(f"ModelPicker: selected model {model_id}")
            self.on_select(model_id)
            self.close()