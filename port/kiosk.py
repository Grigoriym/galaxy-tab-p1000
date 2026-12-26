# On the tablet, started by kiosk: one page, no browser around it. Log: /tmp/kiosk.log
import sys, time, gi
gi.require_version('Gtk', '4.0')
gi.require_version('WebKit', '6.0')
from gi.repository import Gtk, GLib, WebKit

url, start = sys.argv[1], time.monotonic()

def log(*a):
    print('%.1f' % (time.monotonic() - start), *a, flush=True)

def load():
    view.load_uri(url)
    return False  # once

def failed(_view, _event, uri, error):
    log('failed, again in 10 s:', uri, error.message)
    GLib.timeout_add_seconds(10, load)
    return True  # no error page

def died(_view, reason):
    log('web process ended:', reason.value_nick)
    GLib.timeout_add_seconds(10, load)

Gtk.init()
window = Gtk.Window(decorated=False)
window.set_default_size(1024, 600)  # no window manager, so no fullscreen
view = WebKit.WebView()
settings = view.get_settings()
settings.set_enable_write_console_messages_to_stdout(True)
settings.set_hardware_acceleration_policy(WebKit.HardwareAccelerationPolicy.NEVER)
view.connect('load-changed', lambda _v, e: log('load', e.value_nick))
view.connect('load-failed', failed)
view.connect('web-process-terminated', died)
window.set_child(view)
window.present()
load()
GLib.MainLoop().run()
