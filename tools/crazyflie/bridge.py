"""Crazyflie 2.1 aan de Go-server van Getij, via dezelfde app-brug als de DJI-route.

De server blijft de piloot: noodstoptest op de grond, -tello-arm, deadman (1 s stilhangen,
3 s landen), blind landen zonder telemetrie en het plafond van 1,5 m. Dit script voert enkel
uit wat de server vraagt, en landt zelf als de server wegvalt.

    go run . -dji-token "<token>" -tello-arm            # op de laptop met de Crazyradio
    set BRIDGE_TOKEN=<token>
    python tools/crazyflie/bridge.py --uri radio://0/80/2M/E7E7E7E7E7
    python tools/crazyflie/bridge.py --sim               # zonder drone: gesimuleerde Crazyflie

Enkel de standaardbibliotheek, behalve CrazyflieCraft: die heeft `pip install cflib` nodig.
Protocol: docs/dji-bridge.md. Opstelling en grenzen: docs/crazyflie.md.
"""

from __future__ import annotations

import argparse
import json
import math
import os
import threading
import time
import urllib.error
import urllib.request
from typing import Callable, Protocol

CEILING_M = 1.5  # hackathonregel; de server bewaakt dit ook
TAKEOFF_HEIGHT_M = 0.5


class Craft(Protocol):
    """Wat de brug van het toestel nodig heeft (zelfde vorm als Aircraft in internal/djiapp)."""

    def connected(self) -> bool: ...
    def battery(self) -> int: ...
    def height(self) -> float: ...
    def takeoff(self) -> None: ...
    def land(self) -> None: ...
    # True als de motorstop bevestigd is, False als enkel het verzoek is verstuurd.
    def stop_motors(self) -> bool: ...
    def sticks(self, lr: int, fb: int, ud: int, yaw: int) -> None: ...


def is_movement(cmd: str) -> bool:
    return cmd == "takeoff" or cmd.startswith("rc ")


class Bridge:
    """Praat met de Go-server. Volgt internal/djiapp/app.go regel voor regel."""

    CONTROL_TIMEOUT = 2.0

    def __init__(self, server: str, token: str, craft: Craft,
                 now: Callable[[], float] = time.time, log: Callable[[str], None] = print):
        self.server = server.rstrip("/")
        self.token = token
        self.craft = craft
        self.now = now
        self.log = log
        self.stopping = threading.Event()
        self.killed = False  # lokale noodstop (spatie): blijft vergrendeld

    def _request(self, method: str, path: str, body: dict | None = None, timeout: float = 1.0):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.server + path, data=data, method=method, headers={
            "Authorization": "Bearer " + self.token, "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                return resp.status, resp.read()
        except urllib.error.HTTPError as err:
            return err.code, err.read()

    def send_telemetry(self) -> None:
        # Geen toestel: niets sturen. De server meldt na 2 s "onbekend" en landt.
        if not self.craft.connected():
            raise RuntimeError("toestel niet gekoppeld")
        status, _ = self._request("POST", "/api/hardware/dji/telemetry",
                                  {"battery_percent": self.craft.battery(), "height_m": round(self.craft.height(), 2)})
        if status != 204:
            raise RuntimeError(f"telemetrie: {status}")

    def poll(self, wait_ms: int = 500) -> list[dict]:
        status, body = self._request("GET", f"/api/hardware/dji/commands?wait_ms={wait_ms}", timeout=wait_ms / 1000 + 1)
        if status != 200:
            raise RuntimeError(f"commando's: {status}")
        return json.loads(body or b"[]") or []

    def ack(self, seq: int, reply: str) -> None:
        status, _ = self._request("POST", "/api/hardware/dji/ack", {"seq": seq, "reply": reply})
        if status not in (204, 410):  # 410: al verlopen op de server
            raise RuntimeError(f"ack: {status}")

    def execute(self, c: dict) -> str:
        """Voert één commando uit. Geeft het antwoord, of "" als er geen bevestiging nodig is."""
        seq, cmd, need_ack = c.get("seq", 0), c.get("cmd", ""), c.get("need_ack", False)
        reply = lambda text: text if need_ack else ""  # noqa: E731
        if is_movement(cmd):
            deadline = c.get("deadline_unix_ms", 0)
            if not deadline or self.now() * 1000 >= deadline:
                self.log(f"#{seq} {cmd} overgeslagen: deadline verstreken")
                return reply("error deadline verstreken")
        if self.killed and cmd != "emergency":
            return reply("error noodstop lokaal vergrendeld")
        if cmd != "emergency" and not self.craft.connected():
            return reply("error toestel niet gekoppeld")
        try:
            if cmd == "command":
                pass  # enkel nagaan of het toestel er is
            elif cmd == "takeoff":
                self.craft.takeoff()
            elif cmd == "land":
                self.craft.land()
            elif cmd == "emergency":
                try:
                    confirmed = self.craft.stop_motors()
                except Exception as err:  # motorstop geweigerd: dan meteen landen, en dat melden
                    try:
                        self.craft.land()
                    except Exception as land_err:
                        self.log(f"#{seq} motorstop ({err}) en landing ({land_err}) geweigerd")
                        return reply("error motorstop en landing geweigerd")
                    self.log(f"#{seq} motorstop geweigerd ({err}), landing gestart")
                    return reply("error motorstop geweigerd, landing gestart")
                if not confirmed:
                    self.log(f"#{seq} motorstopverzoek verzonden, motorstatus onbevestigd")
                    return reply("error motorstopverzoek verzonden, motorstatus onbevestigd")
            elif cmd.startswith("rc "):
                parts = cmd.split()
                if len(parts) != 5:
                    return reply("error ongeldige rc")
                try:
                    lr, fb, ud, yaw = (max(-100, min(100, int(v))) for v in parts[1:])
                except ValueError:
                    return reply("error ongeldige rc")
                self.craft.sticks(lr, fb, ud, yaw)
            else:
                return reply("error onbekend commando")
        except Exception as err:
            self.log(f"#{seq} {cmd}: {err}")
            return reply(f"error {err}")
        self.log(f"#{seq} {cmd}: ok")
        return reply("ok")

    def _telemetry_loop(self) -> None:
        while not self.stopping.is_set():
            try:
                self.send_telemetry()
            except Exception as err:
                self.log(f"telemetrie: {err}")
            self.stopping.wait(0.2)

    def run(self) -> None:
        """Telemetrie aan 5 Hz en commando's ophalen, tot stop()."""
        threading.Thread(target=self._telemetry_loop, daemon=True).start()
        last_poll = next_landing = 0.0
        control_lost = landing_accepted = False
        while not self.stopping.is_set():
            try:
                cmds, err = self.poll(), None
            except Exception as e:  # noqa: BLE001
                cmds, err = [], e
            now = self.now()
            if not control_lost and last_poll and now - last_poll >= self.CONTROL_TIMEOUT:
                control_lost = True
                self.log("serververbinding weg: besturing vergrendeld")
            if control_lost and not landing_accepted and self.craft.connected() and now >= next_landing:
                next_landing = now + 1
                try:
                    self.craft.land()
                    landing_accepted = True
                    self.log("lokale landingsaanvraag aanvaard")
                except Exception as land_err:
                    self.log(f"lokale landing geweigerd: {land_err}")
            if err is not None:
                self.log(f"ophalen: {err}")
                self.stopping.wait(0.25)
                continue
            last_poll = now
            for c in cmds:
                if control_lost and is_movement(c.get("cmd", "")):
                    text = "error besturing vergrendeld na verbindingsverlies" if c.get("need_ack") else ""
                else:
                    text = self.execute(c)
                if text:
                    try:
                        self.ack(c["seq"], text)
                    except Exception as ack_err:
                        self.log(f"ack #{c['seq']}: {ack_err}")

    def stop(self) -> None:
        self.stopping.set()

    def local_kill(self) -> None:
        """Noodstop vanaf het toetsenbord van deze laptop, zonder omweg via de server."""
        self.killed = True
        self.log("NOODSTOP (spatie): motorstop gevraagd, brug vergrendeld")
        try:
            self.craft.stop_motors()
        except Exception as err:  # noqa: BLE001
            self.log(f"motorstop geweigerd ({err}), landing gevraagd")
            self.craft.land()


def watch_keyboard(on_kill: Callable[[], None]) -> None:
    """Spatie = noodstop. Op Windows per toets; elders na Enter (een regel met een spatie of leeg)."""
    try:
        import msvcrt  # pylint: disable=import-outside-toplevel
    except ImportError:
        import sys  # pylint: disable=import-outside-toplevel
        for line in sys.stdin:
            if not line.strip():
                on_kill()
        return
    while True:
        if msvcrt.getwch() == " ":
            on_kill()


class SimCraft:
    """Een Crazyflie op tafel: opstijgen naar 0,5 m, de stick op/neer verandert de hoogte.

    Geen echte fysica, enkel om de route te testen. Valt de stroom setpoints weg, dan doet hij
    wat de firmware doet: na 2 s motoren uit."""

    def __init__(self, battery: int = 90, now: Callable[[], float] = time.monotonic):
        self.lock = threading.Lock()
        self.now = now
        self.disconnected = False
        self.refuse_motor_stop = False
        self._battery = float(battery)
        self._height = 0.0
        self._climb = 0.0
        self.flying = False
        self._last = now()
        self.log: list[str] = []

    def _step(self) -> None:
        t = self.now()
        dt, self._last = t - self._last, t
        if self.flying and dt > 0:
            self._height = max(0.0, min(CEILING_M + .3, self._height + self._climb * dt))
            self._battery = max(0.0, self._battery - dt * .3)  # ~5 min vliegen, zoals een Crazyflie

    def connected(self) -> bool:
        return not self.disconnected

    def battery(self) -> int:
        with self.lock:
            self._step()
            return int(self._battery)

    def height(self) -> float:
        with self.lock:
            self._step()
            return self._height

    def takeoff(self) -> None:
        with self.lock:
            self._step()
            if self.flying:
                raise RuntimeError("vliegt al")
            self.flying, self._height, self._climb = True, TAKEOFF_HEIGHT_M, 0.0
            self.log.append("takeoff")

    def land(self) -> None:
        with self.lock:
            self._step()
            self.flying, self._height, self._climb = False, 0.0, 0.0
            self.log.append("land")

    def stop_motors(self) -> bool:
        with self.lock:
            if self.refuse_motor_stop and self.flying:
                raise RuntimeError("motorstop geweigerd")
            self.flying, self._height, self._climb = False, 0.0, 0.0
            self.log.append("stop")
            return True

    def sticks(self, lr: int, fb: int, ud: int, yaw: int) -> None:
        with self.lock:
            self._step()
            if not self.flying:
                raise RuntimeError("vliegt niet")
            self._climb = ud / 100 * .5
            self.log.append(f"sticks {lr} {fb} {ud} {yaw}")


def hover_setpoint(lr: int, fb: int, ud: int, yaw: int, z: float, dt: float) -> tuple[float, float, float, float]:
    """Stickstand (-100..100, Tello-volgorde) naar een hover-setpoint (vx, vy, yawrate, z).

    vx vooruit en vy links in m/s, yawrate in graden/s (positief = rechtsom, zoals MotionCommander
    van cflib), z in meter en nooit boven CEILING_M."""
    z = max(0.0, min(CEILING_M, z + ud / 100 * .5 * dt))
    return fb / 100 * .5, -lr / 100 * .5, yaw / 100 * 90, z


class CrazyflieCraft:
    """De echte Crazyflie 2.1 via de Crazyradio en cflib. Alles met lage-niveau hover-setpoints:
    stopt de stroom (laptop of radio weg), dan zet de firmware na 0,5 s de drone vlak en na 2 s
    de motoren uit. Er is dus geen toestand waarin hij zonder ons blijft zweven.

    Nodig: `pip install cflib`, een Crazyradio PA/2.0 en een Flow deck v2 (hoogte en positie
    voor hover-setpoints). Nog niet getest op een echte Crazyflie: zie docs/crazyflie.md."""

    RATE_HZ = 20
    TELEMETRY_TIMEOUT = .6

    def __init__(self, uri: str, log: Callable[[str], None] = print):
        import cflib.crtp  # pylint: disable=import-outside-toplevel
        from cflib.crazyflie import Crazyflie
        from cflib.crazyflie.log import LogConfig
        from cflib.crazyflie.syncCrazyflie import SyncCrazyflie

        cflib.crtp.init_drivers()
        self.log = log
        self.lock = threading.Lock()
        self._vbat = None
        self._z = None
        self._last_log_at = None
        self._sensor_lockout = False
        self._stop_requested = False
        self._link = True
        self.scf = SyncCrazyflie(uri, cf=Crazyflie(rw_cache="./cache"))
        self.scf.open_link()
        self.cf = self.scf.cf
        self.cf.connection_lost.add_callback(lambda *_: self._lost())
        self.cf.disconnected.add_callback(lambda *_: self._lost())
        self.scf.wait_for_params()
        try:
            self._flow_deck_ready = int(self.cf.param.get_value("deck.bcFlow2")) != 0
        except (KeyError, TypeError, ValueError):
            self._flow_deck_ready = False
        if not self._flow_deck_ready:
            self.log("Flow deck v2 niet gedetecteerd: alleen tafelproef")
        logconf = LogConfig(name="getij", period_in_ms=100)
        logconf.add_variable("pm.vbat", "float")
        logconf.add_variable("stateEstimate.z", "float")
        self.cf.log.add_config(logconf)
        logconf.data_received_cb.add_callback(self._on_log)
        logconf.start()
        self.cf.param.set_value("kalman.resetEstimation", "1")
        time.sleep(.1)
        self.cf.param.set_value("kalman.resetEstimation", "0")
        # mode: "grond", "opstijgen", "vlucht", "landen"
        self.mode, self.target_z, self.sticks_at = "grond", 0.0, 0.0
        self.stick = (0, 0, 0, 0)
        threading.Thread(target=self._control_loop, daemon=True).start()

    def _lost(self) -> None:
        with self.lock:
            self._link = False
        self.log("Crazyradio-verbinding weg")

    def _on_log(self, _ts, data, _conf) -> None:
        with self.lock:
            voltage, height = data.get("pm.vbat"), data.get("stateEstimate.z")
            if voltage is None or height is None or not (math.isfinite(voltage) and math.isfinite(height)):
                self._last_log_at = None
                return
            self._vbat, self._z = voltage, height
            self._last_log_at = time.monotonic()

    def _fresh_telemetry(self, now: float) -> bool:
        return self._last_log_at is not None and now - self._last_log_at < self.TELEMETRY_TIMEOUT

    def connected(self) -> bool:
        with self.lock:
            return self._link and self._fresh_telemetry(time.monotonic())

    def battery(self) -> int:
        # Ruwe schatting voor een 1S LiPo: 3,3 V leeg, 4,1 V vol.
        v = self._vbat or 0.0
        return int(max(0, min(100, (v - 3.3) / .8 * 100)))

    def height(self) -> float:
        return max(0.0, self._z or 0.0)

    def takeoff(self) -> None:
        with self.lock:
            if self._stop_requested:
                raise RuntimeError("noodstop actief: controleer het toestel en herstart de brug")
            if not self._flow_deck_ready:
                raise RuntimeError("opstijgen vereist een gedetecteerd Flow deck v2")
            if self._sensor_lockout or not self._link or not self._fresh_telemetry(time.monotonic()):
                raise RuntimeError("geen verse sensormetingen voor een veilige start")
            if self.mode != "grond":
                raise RuntimeError("vliegt al")
            if hasattr(self.cf.platform, "send_arming_request"):
                self.cf.platform.send_arming_request(True)
            self.mode, self.target_z, self.stick = "opstijgen", 0.0, (0, 0, 0, 0)

    def land(self) -> None:
        with self.lock:
            if self.mode in ("opstijgen", "vlucht"):
                self.mode, self.stick = "landen", (0, 0, 0, 0)

    def stop_motors(self) -> bool:
        with self.lock:
            self._stop_requested = True
            self.cf.commander.send_stop_setpoint()
            self.mode = "grond"
            self.cf.loc.send_emergency_stop()
            return False  # cflib verstuurt het verzoek en meldt geen fysieke motorstatus.

    def sticks(self, lr: int, fb: int, ud: int, yaw: int) -> None:
        with self.lock:
            if self.mode != "vlucht":
                raise RuntimeError("vliegt niet")
            self.stick, self.sticks_at = (lr, fb, ud, yaw), time.monotonic()

    def _control_loop(self) -> None:
        dt = 1 / self.RATE_HZ
        while True:
            with self.lock:
                if not self._link:
                    return
                now = time.monotonic()
                if self.mode in ("opstijgen", "vlucht") and not self._fresh_telemetry(now):
                    self.mode, self.stick = "landen", (0, 0, 0, 0)
                    self._sensor_lockout = True
                    self.log("sensormetingen verlopen: lokale landing gestart")
                mode = self.mode
                if mode == "opstijgen":
                    self.target_z = min(TAKEOFF_HEIGHT_M, self.target_z + .25 * dt)
                    if self.target_z >= TAKEOFF_HEIGHT_M:
                        self.mode = "vlucht"
                    setpoint = (0.0, 0.0, 0.0, self.target_z)
                elif mode == "vlucht":
                    # Stick ouder dan 0,5 s: stilhangen (de server stuurt al rc 0 0 0 0 na 1 s).
                    stick = self.stick if now - self.sticks_at < .5 else (0, 0, 0, 0)
                    setpoint = hover_setpoint(*stick, self.target_z, dt)
                    self.target_z = setpoint[3]
                elif mode == "landen":
                    self.target_z = max(0.0, self.target_z - .3 * dt)
                    setpoint = (0.0, 0.0, 0.0, self.target_z)
                    if self.target_z <= .05:
                        self.mode, setpoint = "grond", None
                else:
                    setpoint = None
                if setpoint is None:
                    if mode != "grond":
                        self.cf.commander.send_stop_setpoint()
                else:
                    self.cf.commander.send_hover_setpoint(*setpoint)
            time.sleep(dt)


def main() -> None:
    parser = argparse.ArgumentParser(description="Crazyflie 2.1 aan de Getij-server")
    parser.add_argument("--server", default="http://127.0.0.1:4175")
    parser.add_argument("--uri", default="radio://0/80/2M/E7E7E7E7E7")
    parser.add_argument("--sim", action="store_true", help="gesimuleerde Crazyflie, geen radio nodig")
    args = parser.parse_args()
    token = os.environ.get("BRIDGE_TOKEN") or os.environ.get("DJI_TOKEN", "")
    if len(token) < 16:
        raise SystemExit("zet BRIDGE_TOKEN (minstens 16 tekens), hetzelfde als -dji-token van de server")
    craft: Craft = SimCraft() if args.sim else CrazyflieCraft(args.uri)
    bridge = Bridge(args.server, token, craft)
    threading.Thread(target=watch_keyboard, args=(bridge.local_kill,), daemon=True).start()
    print(f"{'Gesimuleerde ' if args.sim else ''}Crazyflie verbonden met {args.server}. "
          "Spatie = NOODSTOP, Ctrl+C = landen en stoppen.")
    try:
        bridge.run()
    except KeyboardInterrupt:
        # Eerst landen en wachten tot hij staat: stopt het script te vroeg, dan stopt de stroom
        # setpoints en zet de firmware na 2 s de motoren uit, nog in de lucht.
        bridge.stop()
        try:
            craft.land()
        except Exception:  # noqa: BLE001
            pass
        end = time.monotonic() + 8
        while craft.height() > .05 and time.monotonic() < end:
            time.sleep(.1)


if __name__ == "__main__":
    main()
