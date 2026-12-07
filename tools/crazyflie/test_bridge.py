"""Tests voor de Crazyflie-brug. Zonder drone of radio: python -m unittest discover tools/crazyflie

De end-to-end-test bouwt de echte Go-server en vliegt de gesimuleerde Crazyflie erdoor."""

import json
import os
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import unittest
import urllib.error
import urllib.request
from pathlib import Path
from unittest.mock import Mock, patch

from bridge import CEILING_M, Bridge, CrazyflieCraft, SimCraft, hover_setpoint

ROOT = Path(__file__).resolve().parents[2]
TOKEN = "proef-token-0123456789abcdef"


def wait_for(what, check, timeout=8.0):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if check():
            return
        time.sleep(.05)
    raise AssertionError("wachtte tevergeefs op: " + what)


class Commandos(unittest.TestCase):
    def setUp(self):
        self.craft = SimCraft()
        self.bridge = Bridge("http://onbereikbaar", TOKEN, self.craft, log=lambda _: None)
        self.later = int(time.time() * 1000) + 2000

    def test_opstijgen_enkel_voor_de_deadline(self):
        self.assertEqual(self.bridge.execute({"seq": 1, "cmd": "takeoff", "need_ack": True}), "error deadline verstreken")
        self.assertEqual(self.bridge.execute({"seq": 2, "cmd": "takeoff", "need_ack": True, "deadline_unix_ms": 1}), "error deadline verstreken")
        self.assertFalse(self.craft.flying)
        self.assertEqual(self.bridge.execute({"seq": 3, "cmd": "takeoff", "need_ack": True, "deadline_unix_ms": self.later}), "ok")
        self.assertTrue(self.craft.flying)

    def test_sticks_begrensd_en_ongeldig(self):
        self.craft.takeoff()
        self.assertEqual(self.bridge.execute({"seq": 1, "cmd": "rc 500 -500 20 0", "deadline_unix_ms": self.later}), "")
        self.assertEqual(self.craft.log[-1], "sticks 100 -100 20 0")
        self.assertEqual(self.bridge.execute({"seq": 2, "cmd": "rc 1 2", "need_ack": True, "deadline_unix_ms": self.later}), "error ongeldige rc")

    def test_geweigerde_motorstop_wordt_landing(self):
        self.craft.takeoff()
        self.craft.refuse_motor_stop = True
        self.assertEqual(self.bridge.execute({"seq": 1, "cmd": "emergency", "need_ack": True}), "error motorstop geweigerd, landing gestart")
        self.assertEqual(self.craft.log[-1], "land")

    def test_noodstop_ook_zonder_verbinding_met_het_toestel(self):
        self.craft.disconnected = True
        self.assertEqual(self.bridge.execute({"seq": 1, "cmd": "land", "need_ack": True}), "error toestel niet gekoppeld")
        self.assertEqual(self.bridge.execute({"seq": 2, "cmd": "emergency", "need_ack": True}), "ok")

    def test_spatie_is_een_vergrendelde_noodstop(self):
        self.craft.takeoff()
        self.bridge.local_kill()
        self.assertFalse(self.craft.flying)
        self.assertEqual(self.craft.log[-1], "stop")
        self.assertEqual(self.bridge.execute({"seq": 1, "cmd": "takeoff", "need_ack": True, "deadline_unix_ms": self.later}),
                         "error noodstop lokaal vergrendeld")
        self.assertFalse(self.craft.flying)
        self.assertEqual(self.bridge.execute({"seq": 2, "cmd": "emergency", "need_ack": True}), "ok")

    def test_hover_setpoint_nooit_boven_het_plafond(self):
        z = 1.4
        for _ in range(100):
            vx, vy, yawrate, z = hover_setpoint(0, 30, 100, 30, z, .05)
        self.assertEqual(z, CEILING_M)
        self.assertAlmostEqual(vx, .15)
        self.assertAlmostEqual(vy, 0)
        self.assertAlmostEqual(yawrate, 27)
        _, vy, _, _ = hover_setpoint(30, 0, 0, 0, 1, .05)
        self.assertLess(vy, 0, "stick rechts = naar rechts = negatieve y bij de Crazyflie")


class EchteSensorvoorwaarden(unittest.TestCase):
    def setUp(self):
        craft = CrazyflieCraft.__new__(CrazyflieCraft)
        craft.lock = threading.Lock()
        craft.log = Mock()
        craft.cf = Mock()
        craft._link = True
        craft._flow_deck_ready = False
        craft._sensor_lockout = False
        craft._stop_requested = False
        craft._last_log_at = None
        craft.mode, craft.target_z = "grond", 0.0
        self.craft = craft

    def test_requires_deck_and_recent_telemetry_before_arming(self):
        with self.assertRaisesRegex(RuntimeError, "Flow deck"):
            self.craft.takeoff()
        self.craft._flow_deck_ready = True
        with self.assertRaisesRegex(RuntimeError, "verse sensormetingen"):
            self.craft.takeoff()
        self.craft.cf.platform.send_arming_request.assert_not_called()
        self.craft._on_log(0, {"pm.vbat": 4.0, "stateEstimate.z": float("nan")}, None)
        self.assertFalse(self.craft.connected())
        self.craft._on_log(0, {"pm.vbat": 4.0, "stateEstimate.z": 0.0}, None)
        self.assertTrue(self.craft.connected())

    def test_stale_sensor_stream_starts_local_descent_without_resuming(self):
        self.craft.mode, self.craft.target_z = "vlucht", .8
        self.craft._last_log_at = time.monotonic() - 3
        with patch("bridge.time.sleep", side_effect=InterruptedError):
            with self.assertRaises(InterruptedError):
                self.craft._control_loop()
        self.assertEqual(self.craft.mode, "landen")
        self.assertTrue(self.craft._sensor_lockout)
        args, _ = self.craft.cf.commander.send_hover_setpoint.call_args
        self.assertEqual(args[:3], (0., 0., 0.))
        self.assertLess(args[3], .8)

    def test_onbevestigde_motorstop_slaagt_niet_als_grondtest(self):
        self.craft._flow_deck_ready = True
        self.craft._on_log(0, {"pm.vbat": 4.0, "stateEstimate.z": 0.0}, None)
        bridge = Bridge("http://onbereikbaar", TOKEN, self.craft, log=lambda _: None)
        self.assertIn("motorstatus onbevestigd", bridge.execute({"cmd": "emergency", "need_ack": True}))
        self.craft.cf.commander.send_stop_setpoint.assert_called_once()
        self.craft.cf.loc.send_emergency_stop.assert_called_once()
        with self.assertRaisesRegex(RuntimeError, "noodstop actief"):
            self.craft.takeoff()
        self.craft.cf.platform.send_arming_request.assert_not_called()


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@unittest.skipUnless(shutil.which("go"), "Go is nodig voor de end-to-end-test")
class VanBeginTotEinde(unittest.TestCase):
    """Server met -dji-token en -tello-arm, de brug met een gesimuleerde Crazyflie."""

    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp()
        cls.exe = os.path.join(cls.tmp, "getij.exe" if os.name == "nt" else "getij")
        subprocess.run(["go", "build", "-o", cls.exe, "."], cwd=ROOT, check=True)

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp, ignore_errors=True)

    def setUp(self):
        self.port = free_port()
        self.url = f"http://127.0.0.1:{self.port}"
        self.server = self.start_server()
        self.craft = SimCraft(battery=90)
        self.lines = []
        self.bridge = Bridge(self.url, TOKEN, self.craft, log=self.lines.append)
        self.thread = threading.Thread(target=self.bridge.run, daemon=True)
        self.thread.start()

    def start_server(self):
        server = subprocess.Popen([self.exe, "-listen", f"127.0.0.1:{self.port}", "-dji-token", TOKEN, "-tello-arm"],
                                  stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        wait_for("server", lambda: self.status() is not None)
        return server

    def tearDown(self):
        self.bridge.stop()
        self.thread.join(3)
        self.server.kill()
        self.server.wait()

    def status(self):
        try:
            with urllib.request.urlopen(self.url + "/api/hardware/pilot", timeout=1) as r:
                return json.loads(r.read())
        except OSError:
            return None

    def pilot(self, action, **extra):
        req = urllib.request.Request(self.url + "/api/hardware/pilot", data=json.dumps({"action": action, **extra}).encode(),
                                     method="POST", headers={"Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, timeout=25) as r:
                self.assertEqual(r.status, 200, action)
        except urllib.error.HTTPError as err:
            self.fail(f"{action}: {err.code} {err.read().decode()} · brug: {self.lines[-5:]}")

    def opstijgen(self):
        wait_for("telemetrie van de Crazyflie", lambda: (self.status() or {}).get("battery_percent") == 90)
        for step in ("connect", "test-kill", "takeoff"):
            self.pilot(step)
        wait_for("in de lucht", lambda: self.craft.flying and self.craft.height() > .4)
        # De server laat pas sturen als de telemetrie de hoogte bevestigt (niet meer "opstijgen").
        wait_for("hoogte bevestigd door de server", lambda: (s := self.status() or {}).get("height_m", 0) > .4
                 and s.get("mode") != "opstijgen")

    def test_opstijgen_sturen_plafond_en_noodstop(self):
        self.opstijgen()
        # Volle stick omhoog: de server begrenst tot 30 en stopt het stijgen op 1,5 m.
        end = time.monotonic() + 9
        while time.monotonic() < end and self.craft.height() < CEILING_M:
            self.pilot("rc", rc="0 0 100 0")
            time.sleep(.1)
        top = 0.0
        for _ in range(20):
            self.pilot("rc", rc="0 0 100 0")
            time.sleep(.1)
            top = max(top, self.craft.height())
        self.assertGreaterEqual(top, 1.4, "de stick op/neer bereikt de Crazyflie")
        self.assertLess(top, CEILING_M + .2, "boven het plafond van 1,5 m")
        self.assertTrue(any(line.startswith("#") and "rc 0 0 30 0" in line for line in self.lines), "rc begrensd tot 30")
        self.pilot("kill")
        wait_for("noodstop bereikt de Crazyflie", lambda: "stop" in self.craft.log and not self.craft.flying)

    def test_server_weg_dan_landt_de_crazyflie_zelf(self):
        self.opstijgen()
        self.server.kill()
        self.server.wait()
        wait_for("lokale landing", lambda: not self.craft.flying, timeout=6)
        self.assertIn("lokale landingsaanvraag aanvaard", self.lines)
        self.server = self.start_server()  # voor tearDown


if __name__ == "__main__":
    unittest.main()
