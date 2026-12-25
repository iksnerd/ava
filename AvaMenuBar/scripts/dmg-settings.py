# dmgbuild settings. Run: dmgbuild -s dmg-settings.py -D app=<path>.app -D background=<bg>.tiff "<Volume name>" out.dmg
import os

app = defines["app"]  # noqa: F821  dmgbuild injects `defines`
background = defines["background"]  # noqa: F821

format = "UDZO"
files = [app]
symlinks = {"Applications": "/Applications"}
window_rect = ((200, 160), (660, 400))  # content size, not including the title bar
default_view = "icon-view"
show_status_bar = show_tab_view = show_toolbar = show_pathbar = show_sidebar = False
icon_size = 128
text_size = 13
arrange_by = None
icon_locations = {os.path.basename(app): (170, 200), "Applications": (490, 200)}
