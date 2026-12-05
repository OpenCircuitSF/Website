// @vitest-environment jsdom
// Smoke test: every guide demo mounts, and the main buttons respond.
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, within } from '@testing-library/svelte';
import { tick } from 'svelte';
import { TOPICS } from './topics';
import { TOPIC_DEMOS } from './demoLoaders';
import { resetTempUnitForTest, setTempUnit } from '../tempUnit.svelte';
import Playground from '../guide/Playground.svelte';
import CableDemo from './CableDemo.svelte';
import BaudDemo from './BaudDemo.svelte';
import PinoutExplorer from './PinoutExplorer.svelte';
import ProbesDemo from './ProbesDemo.svelte';
import ContinuityDemo from './ContinuityDemo.svelte';
import VoltageDemo from './VoltageDemo.svelte';
import CurrentDemo from './CurrentDemo.svelte';
// Soldering guides (#0667)
import SolderWireDemo from './SolderWireDemo.svelte';
import IronTempDemo from './IronTempDemo.svelte';
import TinningDemo from './TinningDemo.svelte';
import JointQuiz from './JointQuiz.svelte';
import TipCareDemo from './TipCareDemo.svelte';
import HeaderPinsDemo from './HeaderPinsDemo.svelte';
// ESP32-C3: code on the board (#0670)
import BootButtonsDemo from './BootButtonsDemo.svelte';
import UploadDoctor from './UploadDoctor.svelte';
import SerialOutputDemo from './SerialOutputDemo.svelte';
import IniBuilderDemo from './IniBuilderDemo.svelte';
import OtaDemo from './OtaDemo.svelte';
// ESP32-C3: wireless and sleep (#0672)
import WifiConnectDemo from './WifiConnectDemo.svelte';
import BleWifiPicker from './BleWifiPicker.svelte';
import BleBasicsDemo from './BleBasicsDemo.svelte';
import BrownoutDemo from './BrownoutDemo.svelte';
import DeepSleepDemo from './DeepSleepDemo.svelte';
// ESP32-C3: pins and power (#0671)
import C3BootPinsDemo from './C3BootPinsDemo.svelte';
import C3PinChooserDemo from './C3PinChooserDemo.svelte';
import C3AnalogDemo from './C3AnalogDemo.svelte';
import C3PwmDemo from './C3PwmDemo.svelte';
import C3PowerDemo from './C3PowerDemo.svelte';
// Components: capacitors (#0691)
import CapCodeDemo from './CapCodeDemo.svelte';
import RcChargeDemo from './RcChargeDemo.svelte';
import DecouplingDemo from './DecouplingDemo.svelte';
// Components: transistors and MOSFETs (#0692)
import BjtSwitchDemo from './BjtSwitchDemo.svelte';
import MosfetSwitchDemo from './MosfetSwitchDemo.svelte';
import FlybackDemo from './FlybackDemo.svelte';
import SwitchPickerDemo from './SwitchPickerDemo.svelte';
// Components: resistors and LEDs (#0690)
import ResistorBandsDemo from './ResistorBandsDemo.svelte';
import OhmsLawDemo from './OhmsLawDemo.svelte';
import LedBasicsDemo from './LedBasicsDemo.svelte';
import LedResistorDemo from './LedResistorDemo.svelte';
// Raspberry Pi: setup, WiFi and Bookworm (#0719)
import PiImagerDemo from './PiImagerDemo.svelte';
import PiWifiBandDemo from './PiWifiBandDemo.svelte';
import PiBookwormDemo from './PiBookwormDemo.svelte';
// Raspberry Pi: power and SD cards (#0720)
import PiUndervoltageDemo from './PiUndervoltageDemo.svelte';
import ThrottledDecoder from './ThrottledDecoder.svelte';
import SdWriteDemo from './SdWriteDemo.svelte';
// Raspberry Pi: Volumio and RGB panels (#0721)
import VolumioDemo from './VolumioDemo.svelte';
import RgbMatrixDemo from './RgbMatrixDemo.svelte';
// Raspberry Pi batch 2: finding, models and GPIO (#0723)
import PiFindDemo from './PiFindDemo.svelte';
import PiModelPicker from './PiModelPicker.svelte';
import PiGpioHeader from './PiGpioHeader.svelte';
// Raspberry Pi batch 2: Zero USB ports, Pi 4 HDMI, heat (#0724)
import PiZeroPortsDemo from './PiZeroPortsDemo.svelte';
import Pi4HdmiDemo from './Pi4HdmiDemo.svelte';
import PiHeatDemo from './PiHeatDemo.svelte';
// Raspberry Pi batch 2: WiFi dropouts, run on boot, SD backup (#0725)
import PiWifiDoctor from './PiWifiDoctor.svelte';
import PiServiceDemo from './PiServiceDemo.svelte';
import PiBackupDemo from './PiBackupDemo.svelte';
// Raspberry Pi batch 2: Zero audio, RGB panel basics and power (#0726)
import ZeroAudioDemo from './ZeroAudioDemo.svelte';
import RgbLayoutDemo from './RgbLayoutDemo.svelte';
import RgbPowerDemo from './RgbPowerDemo.svelte';
// Homelab: what it is, an always-on server, Tailscale (#0765)
import HomelabMachineDemo from './HomelabMachineDemo.svelte';
import AlwaysOnDemo from './AlwaysOnDemo.svelte';
import TailnetDemo from './TailnetDemo.svelte';
// Homelab: Plex and Jellyfin, Immich, Syncthing (#0759)
import MediaServerDemo from './MediaServerDemo.svelte';
import PhotoStorageDemo from './PhotoStorageDemo.svelte';
import SyncthingDemo from './SyncthingDemo.svelte';
// Homelab: backups, Home Assistant, Grafana, Claude (#0760)
import BackupDisasterDemo from './BackupDisasterDemo.svelte';
import HaAutomationDemo from './HaAutomationDemo.svelte';
import HealthDashboardDemo from './HealthDashboardDemo.svelte';
import ClaudeHelperDemo from './ClaudeHelperDemo.svelte';
// Homelab: local-first devices, sensors, history to automations (#0762)
import LocalFirstDemo from './LocalFirstDemo.svelte';
import SensorPlacementDemo from './SensorPlacementDemo.svelte';
import HistoryPatternDemo from './HistoryPatternDemo.svelte';
import DriveHealthDemo from './DriveHealthDemo.svelte';
// Sensors: pull-ups, debouncing, I²C, level shifting (#0777)
import PullUpDemo from './PullUpDemo.svelte';
import DebounceDemo from './DebounceDemo.svelte';
import I2cBusDemo from './I2cBusDemo.svelte';
import LevelShiftDemo from './LevelShiftDemo.svelte';
// Sensors: temperature, motion, doors and light (#0774)
import ClimateSensorDemo from './ClimateSensorDemo.svelte';
import PirRoomDemo from './PirRoomDemo.svelte';
import ReedDoorDemo from './ReedDoorDemo.svelte';
import LightLevelDemo from './LightLevelDemo.svelte';
// Sensors: IR receiver, ESPHome to Home Assistant (#0775)
import IrRemoteDemo from './IrRemoteDemo.svelte';
import EsphomeDemo from './EsphomeDemo.svelte';
import { formatTemp } from '../temperature';

afterEach(cleanup);

describe('guide demos', () => {
  for (const t of TOPICS) {
    it(`${t.slug} demo mounts`, async () => {
      const { container } = render((await TOPIC_DEMOS[t.slug]()).default);
      expect(container.innerHTML.length).toBeGreaterThan(100);
    });
  }

  it('cable demo: charge-only cable leaves the laptop blind', async () => {
    const r = render(CableDemo);
    await fireEvent.click(r.getByText('Plug it in'));
    expect(r.getByText('No new device')).toBeTruthy();
    await fireEvent.click(r.getByText('Data cable'));
    await fireEvent.click(r.getByText('Plug it in'));
    expect(r.getByText('/dev/cu.usbmodem101')).toBeTruthy();
  });

  it('baud demo: matching speed decodes the message', async () => {
    const r = render(BaudDemo);
    await fireEvent.click(r.getByRole('radio', { name: '115200' }));
    expect(r.container.querySelector('.mon-text')?.textContent).toBe('Hello!');
  });

  it('pinout: tapping GPIO 9 shows the BOOT button', async () => {
    const r = render(PinoutExplorer);
    await fireEvent.click(r.getByRole('button', { name: 'GPIO 9: BOOT button' }));
    expect(r.getByRole('heading', { name: 'GPIO 9: BOOT button' })).toBeTruthy();
  });

  it('multimeter probes: black in COM, red in VΩmA, with feedback', async () => {
    const r = render(ProbesDemo);
    await fireEvent.click(r.getByRole('button', { name: '10A jack' }));
    expect(r.getByText('That jack is only for current.')).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'COM jack' }));
    expect(r.getByText('Black goes in COM.')).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'VΩmA jack' }));
    expect(r.getByText('Red goes in VΩmA.')).toBeTruthy();
    expect(r.getByRole('button', { name: 'VΩmA jack, red probe plugged in' })).toBeTruthy();
  });

  it('multimeter continuity: the beep setting beeps on a good wire', async () => {
    const r = render(ContinuityDemo);
    await fireEvent.click(r.getByRole('button', { name: 'Continuity and diode (beep)' }));
    expect(r.getByText('BEEP')).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'broken wire' }));
    expect(r.queryByText('BEEP')).toBeNull();
    expect(r.getByText('No beep')).toBeTruthy();
  });

  for (const [name, Demo, setting] of [
    ['voltage', VoltageDemo, 'DC volts, 20'],
    ['current', CurrentDemo, 'DC current, 20m'],
    ['continuity', ContinuityDemo, 'continuity'],
  ] as const) {
    it(`multimeter ${name}: shows how to set the dial, and the button sets it`, async () => {
      const r = render(Demo);
      expect(r.getByText(`Turn the dial to ${setting}`, { selector: 'strong' })).toBeTruthy();
      expect(r.container.querySelectorAll('.spot.dial.hint')).toHaveLength(1);
      await fireEvent.click(r.getByRole('button', { name: `Turn the dial to ${setting}` }));
      expect(r.getByText(`The dial is on ${setting}`)).toBeTruthy();
      expect(r.container.querySelectorAll('.spot.dial.hint')).toHaveLength(0);
    });
  }

  it('multimeter continuity: points at the symbol until the dial is on it', async () => {
    const r = render(ContinuityDemo);
    const spot = r.getByRole('button', { name: 'Continuity and diode (beep)' });
    expect(spot.classList.contains('hint')).toBe(true);
    expect(r.getByText('Set the dial')).toBeTruthy();
    expect(r.getByRole('img', { name: /Continuity symbol/ })).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'Turn the dial to continuity' }));
    expect(spot.classList.contains('hint')).toBe(false);
    expect(spot.getAttribute('aria-pressed')).toBe('true');
    expect(r.getByText('BEEP')).toBeTruthy();
  });

  it('multimeter voltage: 9 V on the 20 range, minus sign when swapped', async () => {
    const r = render(VoltageDemo);
    await fireEvent.click(r.getByRole('button', { name: 'DC volts, 20 V range' }));
    expect(r.container.querySelector('.digits')?.textContent).toBe('9.42');
    await fireEvent.click(r.getByRole('checkbox'));
    expect(r.container.querySelector('.digits')?.textContent).toBe('-9.42');
  });

  it('multimeter current: probes across the battery blow the fuse', async () => {
    const r = render(CurrentDemo);
    await fireEvent.click(r.getByRole('button', { name: 'DC current, 20 mA range' }));
    expect(r.container.querySelector('.digits')?.textContent).toBe('17.95');
    await fireEvent.click(r.getByRole('radio', { name: 'Across the battery' }));
    await tick();
    expect(r.getByText('Fuse blown')).toBeTruthy();
    expect(r.getByRole('button', { name: 'Replace the fuse' })).toBeTruthy();
  });

  it('playground: upload with the serial monitor open fails with a port lock', async () => {
    const r = render(Playground);
    await fireEvent.click(r.getByText(/Serial monitor/));
    await fireEvent.click(r.getByText('→ Upload'));
    await tick();
    expect(r.container.textContent).toContain('Could not exclusively lock port');
  });

  // Soldering guides (#0667)
  it('solder wire: 63/37 melts at 361 (°F by default, 183 in °C); plumbing solder is flagged', async () => {
    resetTempUnitForTest();
    const r = render(SolderWireDemo);
    expect(r.container.textContent).toContain('361 °F');
    expect(r.container.textContent).toContain('630–660 °F');
    setTempUnit('C');
    await tick();
    expect(r.container.textContent).toContain('183 °C');
    resetTempUnitForTest();
    await tick();
    await fireEvent.click(r.getByRole('radio', { name: 'Plumbing solder' }));
    expect(r.container.textContent).toContain('Never use it on electronics');
  });

  it('iron temperature: 640 (°F) / 340 (°C) makes a good leaded joint, too cool for lead-free', async () => {
    resetTempUnitForTest();
    const r = render(IronTempDemo);
    expect(r.container.textContent).toContain('Iron set to 480 °F');
    await fireEvent.input(r.getByRole('slider'), { target: { value: '640' } });
    expect(r.container.textContent).toContain('Iron set to 640 °F');
    expect(r.getByRole('heading', { name: 'Good joint' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Lead-free SAC305' }));
    expect(r.getByRole('heading', { name: 'It works, slowly' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Leaded 63/37' }));
    setTempUnit('C');
    await tick();
    await fireEvent.input(r.getByRole('slider'), { target: { value: '340' } });
    expect(r.container.textContent).toContain('Iron set to 340 °C');
    expect(r.getByRole('heading', { name: 'Good joint' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Lead-free SAC305' }));
    expect(r.getByRole('heading', { name: 'It works, slowly' })).toBeTruthy();
    resetTempUnitForTest();
  });

  it('iron temperature: every setting in the shown sweet spot is a good joint', async () => {
    for (const unit of ['F', 'C'] as const) {
      for (const solder of ['Leaded 63/37', 'Lead-free SAC305']) {
        resetTempUnitForTest();
        setTempUnit(unit);
        const r = render(IronTempDemo);
        await tick();
        await fireEvent.click(r.getByRole('radio', { name: solder }));
        const m = /^sweet spot (\d+)–(\d+)$/.exec(r.container.querySelector('.scale > span:nth-child(2)')!.textContent ?? '');
        expect(m, `${solder} ${unit}`).not.toBeNull();
        const lo = Number(m![1]);
        const hi = Number(m![2]);
        const step = unit === 'F' ? 10 : 5;
        const slider = r.getByRole('slider');
        for (let v = lo; v <= hi; v += step) {
          await fireEvent.input(slider, { target: { value: String(v) } });
          expect(r.queryByRole('heading', { name: 'Good joint' }), `${solder} at ${v} °${unit}`).not.toBeNull();
        }
        for (const v of [lo - step, hi + step]) {
          await fireEvent.input(slider, { target: { value: String(v) } });
          expect(r.queryByRole('heading', { name: 'Good joint' }), `${solder} at ${v} °${unit}`).toBeNull();
        }
        cleanup();
      }
    }
    resetTempUnitForTest();
  });

  it('iron temperature: switching units re-judges the shown setting', async () => {
    resetTempUnitForTest();
    const r = render(IronTempDemo);
    await fireEvent.click(r.getByRole('radio', { name: 'Lead-free SAC305' }));
    setTempUnit('C');
    await tick();
    await fireEvent.input(r.getByRole('slider'), { target: { value: '350' } });
    expect(r.getByRole('heading', { name: 'Good joint' })).toBeTruthy();
    setTempUnit('F');
    await tick();
    expect(r.container.textContent).toContain('Iron set to 660 °F');
    expect(r.getByRole('heading', { name: 'It works, slowly' })).toBeTruthy();
    resetTempUnitForTest();
  });

  it('tinning: both tinned joins in about a second; bare makes a blob', async () => {
    const r = render(TinningDemo);
    await fireEvent.click(r.getByText('Join them'));
    expect(r.getByRole('heading', { name: 'A weak blob' })).toBeTruthy();
    await fireEvent.click(r.getByText('Start over'));
    await fireEvent.click(r.getByText('Tin the wire'));
    await fireEvent.click(r.getByText('Tin the pad'));
    await fireEvent.click(r.getByText('Join them'));
    expect(r.getByRole('heading', { name: 'Clean joint in about a second' })).toBeTruthy();
  });

  it('joint quiz: naming the first joint correctly scores a point', async () => {
    const r = render(JointQuiz);
    await fireEvent.click(r.getByRole('button', { name: 'Cold joint' }));
    expect(r.getByText('Correct!')).toBeTruthy();
    await fireEvent.click(r.getByText('Next joint →'));
    expect(r.container.textContent).toContain('Joint 2 of 7 · Score 1');
  });

  it('tip care: storing a bare tip twice turns it black and it stops taking solder', async () => {
    const r = render(TipCareDemo);
    await fireEvent.click(r.getByText('Switch off with a bare tip'));
    await fireEvent.click(r.getByText('Switch off with a bare tip'));
    expect(r.getByText('Black, oxidized')).toBeTruthy();
    expect(r.getByText('Won’t take solder')).toBeTruthy();
    await fireEvent.click(r.getByText('Use tip tinner paste'));
    expect(r.getByText('Shiny silver')).toBeTruthy();
  });

  it('header pins: the third step tacks one corner', async () => {
    const r = render(HeaderPinsDemo);
    await fireEvent.click(r.getByText('Next →'));
    await fireEvent.click(r.getByText('Next →'));
    expect(r.getByRole('heading', { name: 'Tack one corner' })).toBeTruthy();
  });

  // aria-disabled (not disabled) keeps focus on the button, so each handler
  // must ignore the click itself (#0667 review).
  it('aria-disabled soldering buttons ignore clicks', async () => {
    const q = render(JointQuiz);
    await fireEvent.click(q.getByRole('button', { name: 'Cold joint' }));
    await fireEvent.click(q.getByRole('button', { name: 'Good joint' }));
    expect(q.getByText('Correct!')).toBeTruthy();
    expect(q.getByRole('button', { name: 'Good joint' }).getAttribute('aria-disabled')).toBe('true');
    cleanup();

    const t = render(TinningDemo);
    await fireEvent.click(t.getByText('Join them'));
    await fireEvent.click(t.getByText('Tin the wire'));
    await fireEvent.click(t.getByText('Tin the pad'));
    expect(t.getByRole('heading', { name: 'A weak blob' })).toBeTruthy();
    cleanup();

    const h = render(HeaderPinsDemo);
    await fireEvent.click(h.getByText('← Back'));
    expect(h.container.textContent).toContain('Step 1 of 6');
    for (let i = 0; i < 8; i++) await fireEvent.click(h.getByText('Next →'));
    expect(h.container.textContent).toContain('Step 6 of 6');
  });

  it('joint quiz: focus lands on "Try again" at the end and back on a choice after restarting', async () => {
    const r = render(JointQuiz);
    for (let i = 0; i < 7; i++) {
      await fireEvent.click(r.getByRole('button', { name: 'Good joint' }));
      await fireEvent.click(r.getByRole('button', { name: /Next joint|See score/ }));
      await tick();
    }
    const again = r.getByRole('button', { name: 'Try again' });
    expect(document.activeElement).toBe(again);
    await fireEvent.click(again);
    await tick();
    expect(document.activeElement?.textContent).toBe('Good joint');
  });

  // ESP32-C3: code on the board (#0670)
  it('boot buttons: hold BOOT, tap RST, let go, upload, RST runs it', async () => {
    const r = render(BootButtonsDemo);
    expect(r.getByText('Deep sleep')).toBeTruthy();
    const boot = r.getByRole('button', { name: 'BOOT button' });
    const rst = r.getByRole('button', { name: 'RST button' });
    await fireEvent.click(boot);
    await fireEvent.click(rst);
    expect(r.getByText('Held in reset')).toBeTruthy();
    await fireEvent.click(rst);
    await fireEvent.click(boot);
    expect(r.getByText('Download mode')).toBeTruthy();
    expect(r.getByText('/dev/cu.usbmodem101')).toBeTruthy();
    await fireEvent.click(r.getByText('Upload'));
    expect(r.container.textContent).toContain('Press RST to run the new code');
    await fireEvent.click(rst);
    await fireEvent.click(rst);
    expect(r.getByText('Running your program')).toBeTruthy();
  });

  it('upload doctor: no port and an unknown cable ends at swapping the cable', async () => {
    const r = render(UploadDoctor);
    await fireEvent.click(r.getByRole('button', { name: 'No' }));
    await fireEvent.click(r.getByRole('button', { name: 'No' }));
    await tick();
    const h = r.getByRole('heading', { name: 'Swap the cable' });
    expect(document.activeElement).toBe(h);
    await fireEvent.click(r.getByRole('button', { name: 'Start over' }));
    expect(r.getByRole('heading', { name: /Does a new port show up/ })).toBeTruthy();
  });

  it('serial output: blank monitor until the USB flags are added', async () => {
    const r = render(SerialOutputDemo);
    const run = r.getByText('Upload, then watch the monitor');
    await fireEvent.click(run);
    const screens = r.container.querySelectorAll('.screen');
    expect(screens[0].textContent).toBe('(nothing)');
    expect(screens[1].textContent).toContain('Hello from setup()');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Add the USB build flags' }));
    await fireEvent.click(run);
    expect(screens[0].textContent).toContain('loop 1');
    expect(screens[0].textContent).not.toContain('Hello from setup()');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Wait for the monitor in setup()' }));
    await fireEvent.click(run);
    expect(screens[0].textContent).toContain('Hello from setup()');
  });

  it('platformio.ini builder: esp32dev is flagged as the wrong chip', async () => {
    const r = render(IniBuilderDemo);
    expect(r.getAllByText('Looks good. This builds and uploads to a SuperMini.').length).toBeGreaterThan(0);
    await fireEvent.change(r.getByRole('combobox', { name: 'board' }), { target: { value: 'esp32dev' } });
    expect(r.getByText('Won’t work')).toBeTruthy();
    expect(r.getByText('board = esp32dev')).toBeTruthy();
    await fireEvent.click(r.getByText('framework = arduino'));
    expect(r.container.textContent).toContain('arduino gives you setup(), loop()');
  });

  it('OTA: WiFi fails on a new board, works after a cable upload', async () => {
    const r = render(OtaDemo);
    await fireEvent.click(r.getByText('Upload over WiFi'));
    expect(r.container.textContent).toContain('the first upload must go by cable');
    await fireEvent.click(r.getByText('Upload by cable'));
    await fireEvent.click(r.getByText('Upload over WiFi'));
    expect(r.getByText('app1 · running')).toBeTruthy();
    expect(r.getByText('v2')).toBeTruthy();
  });

  // ESP32-C3: wireless and sleep (#0672)
  it('wifi: a 5 GHz-only network is not found; the antenna fix connects', async () => {
    const r = render(WifiConnectDemo);
    await fireEvent.click(r.getByRole('radio', { name: /5 GHz only/ }));
    expect(r.getByText('WL_NO_SSID_AVAIL', { selector: '.status code' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: /Home WiFi/ }));
    await fireEvent.click(r.getByRole('checkbox', { name: /antenna problem/ }));
    expect(r.getByRole('heading', { name: 'Never connects, even next to the router' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /setTxPower/ }));
    expect(r.getByRole('heading', { name: 'Connected' })).toBeTruthy();
  });

  it('ble vs wifi: internet picks WiFi, audio is something the C3 cannot do', async () => {
    const r = render(BleWifiPicker);
    await fireEvent.click(r.getByRole('checkbox', { name: /internet/ }));
    expect(r.getByRole('heading', { name: 'WiFi' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /audio/ }));
    expect(r.getByRole('heading', { name: 'The C3 can’t do this one' })).toBeTruthy();
  });

  it('ble basics: scan, connect and write 01 turns the board LED on', async () => {
    vi.useFakeTimers();
    try {
      const r = render(BleBasicsDemo);
      await fireEvent.click(r.getByRole('button', { name: 'Scan' }));
      await vi.advanceTimersByTimeAsync(800);
      await fireEvent.click(r.getByRole('button', { name: 'Connect' }));
      await fireEvent.click(r.getByRole('button', { name: 'Write 01' }));
      expect(r.getByRole('img', { name: 'SuperMini, LED on' })).toBeTruthy();
      await fireEvent.click(r.getByRole('button', { name: 'Subscribe' }));
      await fireEvent.click(r.getByRole('button', { name: 'Press BOOT on the board' }));
      expect(r.getByText(/Notify LED → 0x00/)).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it('brownout: a thin cable resets on WiFi bursts; the capacitor steadies it', async () => {
    const r = render(BrownoutDemo);
    expect(r.getByRole('heading', { name: 'Brownout: the board resets' })).toBeTruthy();
    expect(r.getByText('Brownout detector was triggered')).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /470 µF/ }));
    expect(r.queryByRole('heading', { name: 'Brownout: the board resets' })).toBeNull();
  });

  it('deep sleep: turning off WiFi and the board parts lengthens battery life', async () => {
    const r = render(DeepSleepDemo);
    const before = r.container.querySelector('.big')?.textContent;
    await fireEvent.click(r.getByRole('checkbox', { name: /power LED/ }));
    await fireEvent.click(r.getByRole('checkbox', { name: /WiFi/ }));
    const after = r.container.querySelector('.big')?.textContent;
    expect(before).toMatch(/days/);
    expect(after).toMatch(/days|years/);
    expect(after).not.toBe(before);
  });

  // ESP32-C3: pins and power (#0671)
  it('boot pins: holding a button on GPIO 9 through RESET lands in download mode', async () => {
    const r = render(C3BootPinsDemo);
    await fireEvent.click(r.getByRole('checkbox'));
    await fireEvent.click(r.getByText('Press RESET'));
    expect(r.getByRole('heading', { name: 'Download mode: your program does not start' })).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'GPIO 4' }));
    await fireEvent.click(r.getByText('Press RESET'));
    expect(r.getByRole('heading', { name: 'Your program runs' })).toBeTruthy();
  });

  it('pin chooser: analog sensor marks GPIO 5 as one to avoid', async () => {
    const r = render(C3PinChooserDemo);
    await fireEvent.click(r.getByRole('radio', { name: 'Analog sensor' }));
    await fireEvent.click(r.getByRole('button', { name: 'GPIO 5: avoid' }));
    expect(r.getByText('GPIO 5: Avoid')).toBeTruthy();
    expect(r.container.textContent).toContain('Best pins for this: 0, 1, 3, 4');
  });

  it('analog input: 4 V on the pin warns about damage', async () => {
    const r = render(C3AnalogDemo);
    await fireEvent.input(r.getByRole('slider'), { target: { value: '4' } });
    expect(r.getByText('More than 3.3 V on a GPIO can damage the chip.')).toBeTruthy();
  });

  it('pwm: 50% duty looks about 73% bright, and 1 MHz leaves 6 bits', async () => {
    const r = render(C3PwmDemo);
    expect(r.container.textContent).toContain('It looks about 73% bright');
    await fireEvent.click(r.getByRole('radio', { name: '1 MHz' }));
    expect(r.container.textContent).toContain('up to 6-bit duty');
  });

  it('power: a LiPo on the 3.3 pin is a damage risk', async () => {
    const r = render(C3PowerDemo);
    await fireEvent.click(r.getByRole('radio', { name: /One LiPo cell/ }));
    await fireEvent.click(r.getByRole('radio', { name: '3.3 pin' }));
    expect(r.getByText('Damage risk')).toBeTruthy();
  });

  // Components: capacitors (#0691)
  it('capacitor types: 472 reads as 4.7 nF; a tantalum flips the polarity rule', async () => {
    const r = render(CapCodeDemo);
    await fireEvent.input(r.getByRole('textbox', { name: 'Marking on the capacitor' }), { target: { value: '472' } });
    expect(r.container.querySelector('.big')?.textContent).toBe('4.7 nF');
    expect(r.getByRole('img', { name: 'Ceramic capacitor marked 472' })).toBeTruthy();
    // A code is never printed on a can, even at 1 µF; a value with units at 1 µF is.
    await fireEvent.input(r.getByRole('textbox', { name: 'Marking on the capacitor' }), { target: { value: '105K' } });
    expect(r.getByRole('img', { name: 'Ceramic capacitor marked 105K' })).toBeTruthy();
    await fireEvent.input(r.getByRole('textbox', { name: 'Marking on the capacitor' }), { target: { value: '10µF 16V' } });
    expect(r.getByRole('img', { name: 'Electrolytic capacitor marked 10µF 16V' })).toBeTruthy();
    // Electrolytic starts with its stripe on the + rail: reversed.
    expect(r.getByText('Reversed')).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'Flip the capacitor' }));
    expect(r.getByText('Polarity OK')).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Tantalum' }));
    expect(r.getByText('Reversed')).toBeTruthy();
  });

  it('rc charging: 10 kΩ × 100 µF is τ = 1 s, and at 1τ it is at 63%', async () => {
    const r = render(RcChargeDemo);
    expect(r.container.textContent).toContain('τ = R × C = 1 s');
    await fireEvent.click(r.getByRole('button', { name: 'Charge (switch to 3.3 V)' }));
    await fireEvent.input(r.getByRole('slider', { name: /Time since the switch/ }), { target: { value: '1' } });
    expect(r.container.querySelector('.big')?.textContent).toBe('2.09 V');
    expect(r.container.textContent).toContain('63% of the way');
    await fireEvent.input(r.getByRole('slider', { name: /Resistor R/ }), { target: { value: '0' } });
    expect(r.container.textContent).toContain('τ = R × C = 100 ms');
  });

  it('decoupling: no capacitor dips below 3.0 V; a close one holds; a far one does not', async () => {
    const r = render(DecouplingDemo);
    expect(r.getByRole('heading', { name: 'Dips below 3.0 V' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /decoupling capacitor/ }));
    expect(r.getByRole('heading', { name: 'Steady' })).toBeTruthy();
    await fireEvent.input(r.getByRole('slider', { name: /Distance/ }), { target: { value: '30' } });
    expect(r.getByRole('heading', { name: 'Holding, but close' })).toBeTruthy();
    expect(r.container.textContent).toContain('Move it closer to the power pin');
    await fireEvent.input(r.getByRole('slider', { name: /Distance/ }), { target: { value: '40' } });
    expect(r.getByRole('heading', { name: 'Dips below 3.0 V' })).toBeTruthy();
  });

  // Components: transistors and MOSFETs (#0692)
  it('bjt switch: 10 kΩ base resistor leaves it not saturated; pin low turns it off', async () => {
    const r = render(BjtSwitchDemo);
    expect(r.getByRole('heading', { name: 'Saturated: fully on' })).toBeTruthy();
    const [rb] = r.getAllByRole('slider');
    await fireEvent.input(rb, { target: { value: '12' } });
    expect(r.getByRole('heading', { name: 'Not saturated' })).toBeTruthy();
    expect(r.getByRole('img', { name: /10 kΩ base resistor/ })).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: /GPIO 4 is HIGH/ }));
    expect(r.getByRole('heading', { name: 'Off' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: '2N3904' }));
    expect(r.getByRole('img', { name: /2N3904 in TO-92.*E, B, C/ })).toBeTruthy();
  });

  it('mosfet switch: IRFZ44N barely turns on at 3.3 V, fully at 10 V; no pull-down floats', async () => {
    const r = render(MosfetSwitchDemo);
    expect(r.getByRole('heading', { name: 'Fully on' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: /IRFZ44N/ }));
    expect(r.getByRole('heading', { name: 'Barely on' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: '10 V (gate driver)' }));
    expect(r.getByRole('heading', { name: 'Fully on' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: /Board booting/ }));
    expect(r.getByRole('heading', { name: 'Off' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /pull-down/ }));
    expect(r.getByRole('heading', { name: 'Floating: it could be half on' })).toBeTruthy();
  });

  it('mosfet switch shows junction temperature in °F by default', async () => {
    resetTempUnitForTest();
    const r = render(MosfetSwitchDemo);
    expect(r.container.textContent).toMatch(/Temperature\d+ °F/);
    expect(r.container.textContent).not.toContain('°C');
    setTempUnit('C');
    await tick();
    expect(r.container.textContent).toMatch(/Temperature\d+ °C/);
    resetTempUnitForTest();
  });

  it('flyback: no diode breaks the transistor down; band to + clamps; reversed shorts when on', async () => {
    const r = render(FlybackDemo);
    await fireEvent.click(r.getByRole('button', { name: 'Switch off' }));
    expect(r.getByRole('heading', { name: 'Spike: the transistor breaks down' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Diode, band (cathode) to +' }));
    expect(r.getByRole('heading', { name: 'Clamped at 5.7 V' })).toBeTruthy();
    expect(r.getByRole('img', { name: /band to the positive supply/ })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Diode reversed' }));
    await fireEvent.click(r.getByRole('button', { name: 'Switch on' }));
    expect(r.getByRole('heading', { name: 'Short circuit!' })).toBeTruthy();
  });

  it('bjt vs mosfet: 50 mA is either, 500 mA wants a MOSFET', async () => {
    const r = render(SwitchPickerDemo);
    expect(r.getByRole('heading', { name: 'Either works' })).toBeTruthy();
    await fireEvent.input(r.getByRole('slider'), { target: { value: '4' } });
    expect(r.getByRole('heading', { name: 'Use a logic-level MOSFET' })).toBeTruthy();
    expect(r.getByRole('region', { name: 'NPN transistor: not suitable' })).toBeTruthy();
  });

  // Components: resistors and LEDs (#0690)
  it('resistor bands: tapping a band changes the value, and typing a value sets the bands', async () => {
    const r = render(ResistorBandsDemo);
    expect(r.container.textContent).toContain('220 Ω ± 5%');
    await fireEvent.click(r.getByRole('button', { name: /Band 3, multiplier: brown/ }));
    expect(r.container.textContent).toContain('2.2 kΩ ± 5%');
    await fireEvent.input(r.getByRole('textbox', { name: /type a value/i }), { target: { value: '4k7' } });
    expect(r.getByRole('button', { name: /Band 1, digit 1: yellow/ })).toBeTruthy();
    expect(r.getByRole('button', { name: /Band 2, digit 2: violet/ })).toBeTruthy();
    expect(r.container.textContent).toContain('4.7 kΩ ± 5%');
    await fireEvent.click(r.getByRole('radio', { name: '5 bands' }));
    expect(r.getAllByRole('button', { name: /^Band \d/ })).toHaveLength(5);
    expect(r.container.textContent).toContain('4.7 kΩ ± 1%');
  });

  it('ohms law: 12 V across 10 Ω is far past 1/4 W', async () => {
    const r = render(OhmsLawDemo);
    expect(r.container.textContent).toContain('under 1/4 W');
    await fireEvent.input(r.getByRole('slider', { name: /Voltage/ }), { target: { value: '12' } });
    await fireEvent.input(r.getByRole('slider', { name: /R1/ }), { target: { value: '0' } });
    expect(r.container.textContent).toContain('R1 is turning 14.4 W into heat');
    await fireEvent.click(r.getByRole('radio', { name: 'Series' }));
    expect(r.getByRole('slider', { name: /R2/ })).toBeTruthy();
    expect(r.getByRole('rowheader', { name: 'Total' })).toBeTruthy();
  });

  it('led basics: backwards stays dark, no resistor is too much current', async () => {
    const r = render(LedBasicsDemo);
    expect(r.getByRole('heading', { name: 'Lit: 5.91 mA' })).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'Flip the LED' }));
    expect(r.getByRole('heading', { name: 'Dark: the LED is backwards' })).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'Flip the LED' }));
    await fireEvent.click(r.getByRole('checkbox', { name: /resistor/ }));
    expect(r.getByRole('heading', { name: 'No resistor: too much current' })).toBeTruthy();
  });

  it('led resistor: red at 10 mA on a pin needs 150 Ω; 30 mA warns about the pin', async () => {
    const r = render(LedResistorDemo);
    expect(r.container.textContent).toContain('= 130 Ω');
    expect(r.container.querySelector('dd strong')?.textContent).toBe('150 Ω');
    await fireEvent.input(r.getByRole('slider', { name: /Target current/ }), { target: { value: '30' } });
    expect(r.container.textContent).toContain('from an ESP32 pin');
    await fireEvent.click(r.getByRole('radio', { name: /Blue/ }));
    await fireEvent.click(r.getByRole('radio', { name: 'Custom' }));
    await fireEvent.input(r.getByRole('spinbutton', { name: /Supply voltage/ }), { target: { value: '3' } });
    expect(r.getByRole('heading', { name: 'Can’t light it' })).toBeTruthy();
  });

  // Raspberry Pi: setup, WiFi and Bookworm (#0719)
  it('pi imager: turning off WiFi never joins; turning off SSH refuses connections', async () => {
    const r = render(PiImagerDemo);
    expect(r.getByRole('heading', { name: 'Ready: log in over SSH' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /Wireless LAN/ }));
    expect(r.getByRole('heading', { name: 'Never joins the network' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /Wireless LAN/ }));
    await fireEvent.click(r.getByRole('checkbox', { name: /Enable SSH/ }));
    expect(r.getByRole('heading', { name: 'On the network, but it refuses connections' })).toBeTruthy();
    expect(r.container.textContent).toContain('Connection refused');
  });

  it('pi wifi: a Zero 2 W cannot see a 5 GHz-only network; a Pi 4 can', async () => {
    const r = render(PiWifiBandDemo);
    await fireEvent.click(r.getByRole('radio', { name: /5 GHz only/ }));
    await fireEvent.click(r.getByRole('radio', { name: /Zero 2 W/ }));
    expect(r.getByRole('heading', { name: 'Never appears' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: /Pi 4/ }));
    expect(r.container.textContent).toContain('freq: 5180');
  });

  it('pi bookworm: pip shows the externally-managed error and the venv fix', async () => {
    const r = render(PiBookwormDemo);
    await fireEvent.click(r.getByRole('radio', { name: /pip install/ }));
    expect(r.container.textContent).toContain('externally-managed-environment');
    expect(r.container.textContent).toContain('python3 -m venv');
    await fireEvent.click(r.getByRole('radio', { name: /config\.txt/ }));
    expect(r.container.textContent).toContain('/boot/firmware/config.txt');
  });

  // Raspberry Pi: power and SD cards (#0720)
  it('pi undervoltage: a thin cable drops a busy Pi 4 under; the official supply fixes it', async () => {
    const r = render(PiUndervoltageDemo);
    expect(r.getByRole('heading', { name: 'Close to the line' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: /Thin long cable/ }));
    expect(r.getByRole('heading', { name: 'Under-voltage: the Pi slows down' })).toBeTruthy();
    expect(r.container.textContent).toContain('throttled=0x50005');
    await fireEvent.click(r.getByRole('radio', { name: 'Official Raspberry Pi supply' }));
    expect(r.getByRole('heading', { name: 'Plenty of margin' })).toBeTruthy();
    expect((r.getByRole('radio', { name: /Thin long cable/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('throttled decoder: 0x50005, bad input, and the 0x0 preset', async () => {
    const r = render(ThrottledDecoder);
    expect(r.getByRole('heading', { name: 'Power problem now' })).toBeTruthy();
    expect(r.container.textContent).toContain('Throttling has happened since boot');
    await fireEvent.input(r.getByRole('textbox', { name: 'get_throttled value' }), { target: { value: 'zebra' } });
    expect(r.getByRole('alert').textContent).toContain('isn’t a hex number');
    await fireEvent.click(r.getByRole('button', { name: '0x0' }));
    expect(r.getByRole('heading', { name: 'All clear' })).toBeTruthy();
  });

  it('sd card: a cut during the flash rewrite corrupts; the overlay protects', async () => {
    const r = render(SdWriteDemo);
    const slider = r.getByRole('slider', { name: /When the power is cut/ });
    await fireEvent.input(slider, { target: { value: '20' } });
    expect(r.getByRole('heading', { name: 'Change lost, card fine' })).toBeTruthy();
    await fireEvent.input(slider, { target: { value: '65' } });
    expect(r.getByRole('heading', { name: 'Saved: the journal finishes it at boot' })).toBeTruthy();
    await fireEvent.input(slider, { target: { value: '90' } });
    expect(r.getByRole('heading', { name: 'Corrupted: other files damaged' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /Overlay file system/ }));
    expect(r.getByRole('heading', { name: 'Card untouched: the save was in memory' })).toBeTruthy();
  });

  // Raspberry Pi: Volumio and RGB panels (#0721)
  it('volumio: AirPlay is free, Bluetooth needs Premium, a Zero 2W has no jack', async () => {
    const r = render(VolumioDemo);
    await fireEvent.click(r.getByRole('radio', { name: /iPhone or Mac/ }));
    expect(r.container.textContent).toContain('Free in Volumio OS');
    await fireEvent.click(r.getByRole('radio', { name: /Bluetooth/ }));
    expect(r.container.textContent).toContain('Needs Volumio Premium');
    await fireEvent.click(r.getByRole('radio', { name: 'Headphone jack' }));
    expect(r.getByRole('heading', { name: 'No headphone jack on a Zero 2W' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'Pi 4' }));
    expect(r.queryByRole('heading', { name: 'No headphone jack on a Zero 2W' })).toBeNull();
    expect(r.getByRole('link', { name: /2.4 GHz/ }).getAttribute('href')).toBe('/guides/pi-wifi-2-4ghz');
  });

  it('rgb panel: sound, mapping and slowdown fixes bring the panel up, steady', async () => {
    const r = render(RgbMatrixDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toMatch(/won’t start/);
    await fireEvent.click(r.getByRole('checkbox', { name: /Onboard sound off/ }));
    expect(h()).toMatch(/mapping/);
    await fireEvent.click(r.getByRole('radio', { name: 'adafruit-hat' }));
    expect(h()).toMatch(/Shimmer/);
    await fireEvent.click(within(r.getByRole('radiogroup', { name: /slowdown/ })).getByRole('radio', { name: '2' }));
    expect(h()).toMatch(/Uneven/);
    await fireEvent.click(r.getByRole('checkbox', { name: /Core 3/ }));
    expect(h()).toBe('Steady');
    expect(r.container.textContent).toContain('178 Hz');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
    expect(r.container.querySelectorAll('.cell').length).toBe(512);
  });

  // Raspberry Pi batch 2: finding, models and GPIO (#0723)
  it('pi find: home WiFi finds mypi.local; a guest network blocks everything', async () => {
    const r = render(PiFindDemo);
    expect(r.getByRole('heading', { name: 'Try mypi.local first' })).toBeTruthy();
    expect(r.container.textContent).toContain('ping -c 3 mypi.local');
    await fireEvent.click(r.getByRole('radio', { name: /Guest network/ }));
    expect(r.getByRole('heading', { name: 'You won’t find it on this network' })).toBeTruthy();
    expect(r.container.textContent).toContain('phone hotspot');
    await fireEvent.click(r.getByRole('radio', { name: /Windows/ }));
    expect(r.container.textContent).toContain('ping mypi.local');
    expect(r.container.textContent).not.toContain('ping -c');
  });

  it('pi models: 5 GHz WiFi rules out the Zero 2W; heavy computing picks the Pi 5', async () => {
    const r = render(PiModelPicker);
    expect(r.getByRole('heading', { level: 3, name: 'Pi Zero 2W' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /5 GHz WiFi/ }));
    expect(r.getByRole('heading', { level: 3, name: 'Pi 4' })).toBeTruthy();
    expect(r.container.textContent).toContain('2.4 GHz WiFi only');
    await fireEvent.click(r.getByRole('checkbox', { name: /Heavy computing/ }));
    expect(r.getByRole('heading', { level: 3, name: 'Pi 5' })).toBeTruthy();
  });

  it('pi gpio: pin 11 is GPIO 17; 5 V pins warn; the GPIO scheme relabels the header', async () => {
    const r = render(PiGpioHeader);
    expect(r.getByRole('heading', { name: 'Pin 11: GPIO 17' })).toBeTruthy();
    expect(r.container.textContent).toContain('LED(17)');
    await fireEvent.click(r.getByRole('button', { name: 'Pin 2: 5 V power' }));
    expect(r.getByRole('note').textContent).toContain('Never connect');
    await fireEvent.click(r.getByRole('button', { name: 'GPIO (BCM)' }));
    expect(r.container.querySelector('svg')!.textContent).toContain('GPIO17');
    const i2c = r.getByRole('button', { name: 'I2C' });
    await fireEvent.click(i2c);
    expect(i2c.getAttribute('aria-pressed')).toBe('true');
  });

  // Raspberry Pi batch 2: Zero USB ports, Pi 4 HDMI, heat (#0724)
  it('pi zero ports: a keyboard in PWR IN does nothing; USB works; a micro-HDMI cable does not fit', async () => {
    const r = render(PiZeroPortsDemo);
    expect(r.getByRole('heading', { name: 'Nothing happens: PWR IN has no data' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'USB' }));
    expect(r.getByRole('heading', { name: 'Works: the data port' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /OTG adapter/ }));
    expect(r.getByRole('heading', { name: 'Doesn’t fit: you need an OTG adapter' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: /micro-HDMI cable/ }));
    await fireEvent.click(r.getByRole('radio', { name: 'Mini-HDMI' }));
    expect(r.getByRole('heading', { name: 'Doesn’t fit: that’s micro-HDMI' })).toBeTruthy();
    expect(r.getByRole('link', { name: /sound from a Zero/ }).getAttribute('href')).toBe('/guides/pi-zero-audio-out');
  });

  it('pi 4 hdmi: HDMI0 works; screen on late on HDMI1 shows the HDMI-A-2 fix; a mini cable does not fit', async () => {
    const r = render(Pi4HdmiDemo);
    expect(r.getByRole('heading', { name: 'Picture' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'HDMI1' }));
    expect(r.getByRole('heading', { name: 'Picture, but use HDMI0 for one screen' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'After the Pi boots' }));
    expect(r.getByRole('heading', { name: 'Usually fine, sometimes blank' })).toBeTruthy();
    expect(r.container.textContent).toContain('video=HDMI-A-2:1280x720@60D');
    await fireEvent.click(r.getByRole('radio', { name: /Mini-HDMI cable/ }));
    expect(r.getByRole('heading', { name: 'Doesn’t fit: that’s mini-HDMI' })).toBeTruthy();
  });

  it('pi heat: an RGB panel in a closed box throttles, a fan fixes it, and °C follows the switch', async () => {
    resetTempUnitForTest();
    const r = render(PiHeatDemo);
    expect(r.getByRole('heading', { name: 'Throttling: the Pi slows itself down' })).toBeTruthy();
    expect(r.container.textContent).toContain('176 °F');
    expect(r.container.textContent).toContain('throttled=0x60006');
    await fireEvent.click(r.getByRole('radio', { name: 'Heatsink and fan' }));
    expect(r.getByRole('heading', { name: 'Full speed, plenty of room' })).toBeTruthy();
    expect(r.container.textContent).toContain('throttled=0x0');
    await fireEvent.click(r.getByRole('radio', { name: /Compiling code/ }));
    await fireEvent.click(r.getByRole('radio', { name: 'Bare board in a closed box' }));
    expect(r.getByRole('heading', { name: 'Hot: Arm and GPU both throttled' })).toBeTruthy();
    setTempUnit('C');
    await tick();
    expect(r.container.textContent).toContain('87 °C');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
    resetTempUnitForTest();
  });

  // Raspberry Pi batch 2: WiFi dropouts, run on boot, SD backup (#0725)
  it('pi wifi doctor: clean power and power save on ends at turning it off', async () => {
    const r = render(PiWifiDoctor);
    expect(r.getByRole('heading', { name: /get_throttled/ })).toBeTruthy();
    await fireEvent.click(r.getByRole('button', { name: 'No' }));
    await fireEvent.click(r.getByRole('button', { name: 'Yes' }));
    await tick();
    const h = r.getByRole('heading', { name: 'Turn off WiFi power saving' });
    expect(document.activeElement).toBe(h);
    expect(r.container.textContent).toContain('802-11-wireless.powersave 2');
    expect(r.container.textContent).toContain('Likely cause');
    await fireEvent.click(r.getByRole('button', { name: 'Start over' }));
    expect(r.getByRole('heading', { name: /get_throttled/ })).toBeTruthy();
  });

  it('pi service: no Restart stays dead after a crash; no [Install] never starts at boot', async () => {
    const r = render(PiServiceDemo);
    expect(r.getByRole('heading', { name: 'Running' })).toBeTruthy();
    await fireEvent.click(r.getByRole('radio', { name: 'The program crashes' }));
    expect(r.getByRole('heading', { name: 'Crashed, back 5 s later' })).toBeTruthy();
    await fireEvent.click(r.getByRole('checkbox', { name: /Restart=on-failure/ }));
    expect(r.getByRole('heading', { name: 'Crashed and stays dead' })).toBeTruthy();
    expect(r.container.textContent).toContain('# Restart=on-failure');
    await fireEvent.click(r.getByRole('radio', { name: 'The Pi boots' }));
    await fireEvent.click(r.getByRole('checkbox', { name: /\[Install\]/ }));
    expect(r.getByRole('heading', { name: 'Doesn’t start at boot' })).toBeTruthy();
  });

  it('pi backup: card to file shows dd with a warning; the Mac’s own disk is refused', async () => {
    const r = render(PiBackupDemo);
    const codes = () => [...r.container.querySelectorAll('pre code')].map((c) => c.textContent ?? '');
    expect(r.getByRole('heading', { name: 'Backup: card → pi.img' })).toBeTruthy();
    expect(codes().some((c) => c.includes('sudo dd if=/dev/rdisk4 of=pi.img'))).toBe(true);
    expect(r.container.querySelector('.warning strong')?.textContent).toBe('Check the disk number twice.');
    const dest = () => within(r.getByRole('radiogroup', { name: 'Destination (of=)' }));
    await fireEvent.click(dest().getByRole('radio', { name: /disk0/ }));
    expect(r.getByRole('heading', { name: 'Stop: that’s your computer’s own disk' })).toBeTruthy();
    expect(r.container.querySelectorAll('pre').length).toBe(0);
    expect(r.container.textContent).not.toContain('of=/dev/rdisk0');
    await fireEvent.click(r.getByRole('radio', { name: 'Linux' }));
    await fireEvent.click(dest().getByRole('radio', { name: /pi\.img/ }));
    expect(codes().some((c) => c.includes('if=/dev/sdb of=pi.img'))).toBe(true);
  });

  // Raspberry Pi batch 2: Zero audio, RGB panel basics and power (#0726)
  it('zero audio: a DAC HAT is an overlay line; Bluetooth is poor for delay; a USB DAC links the ports guide', async () => {
    const r = render(ZeroAudioDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('DAC HAT: the cleanest wired sound');
    expect(r.container.textContent).toContain('dtoverlay=hifiberry-dac');
    expect(r.container.textContent).toContain('Example only');
    await fireEvent.click(r.getByRole('radio', { name: 'Bluetooth' }));
    expect(h()).toBe('Bluetooth: no wires, some delay');
    await fireEvent.click(r.getByRole('radio', { name: 'Low delay' }));
    expect(r.container.textContent).toContain('A poor pick when low delay matters most; try a DAC HAT, a USB DAC or HDMI.');
    await fireEvent.click(r.getByRole('radio', { name: 'USB DAC' }));
    expect(r.getByRole('link', { name: /micro-USB port/ }).getAttribute('href')).toBe('/guides/pi-zero-usb-ports');
    expect(r.getByRole('link', { name: /Volumio/ }).getAttribute('href')).toBe('/guides/pi-volumio-streaming');
  });

  it('rgb layout: a chain of six flickers; three parallel chains of two do not; a single-chain adapter refuses', async () => {
    const r = render(RgbLayoutDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('Fine to the eye: 178 Hz');
    expect(r.container.textContent).toContain('64×32 pixels');
    const slider = r.getByRole('slider', { name: /Panels in each chain/ });
    await fireEvent.input(slider, { target: { value: '6' } });
    expect(h()).toBe('Flicker likely: 81 Hz');
    expect(r.container.textContent).toContain('384×32');
    expect(r.container.textContent).toContain('--led-chain=6');
    await fireEvent.input(slider, { target: { value: '2' } });
    await fireEvent.click(r.getByRole('radio', { name: 'Three-output adapter board' }));
    await fireEvent.click(within(r.getByRole('radiogroup', { name: /Parallel chains/ })).getByRole('radio', { name: '3' }));
    expect(h()).toBe('Fine to the eye: 144 Hz');
    expect(r.container.textContent).toContain('128×96');
    expect(r.container.querySelectorAll('.panel').length).toBe(6);
    await fireEvent.click(r.getByRole('radio', { name: 'Single-chain HAT or bonnet' }));
    expect(h()).toBe('One chain only on this adapter');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('rgb power: a picture fits 4 A, full white overloads it, a 20 A supply has room', async () => {
    const r = render(RgbPowerDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('OK for this content; full white would overload the supply');
    expect(r.container.textContent).toContain('2.8 A');
    expect(r.container.textContent).toContain('8.0 A');
    await fireEvent.click(r.getByRole('radio', { name: 'Full white' }));
    expect(h()).toBe('Over the supply’s rating');
    await fireEvent.click(r.getByRole('radio', { name: '20 A' }));
    expect(h()).toBe('Plenty of supply');
    expect(r.container.textContent).toContain('Never power panels from the Pi’s 5 V pin');
    expect(r.getByRole('link', { name: /Power budgets for LED strips/ }).getAttribute('href')).toBe('/guides/led-power-budget');
  });

  // Homelab: what it is, an always-on server, Tailscale (#0765)
  it('homelab machine: Pi fits files and Home Assistant; video conversion does not; the price changes the cost', async () => {
    const r = render(HomelabMachineDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('A comfortable fit');
    expect(r.container.textContent).toContain('$1.15');
    await fireEvent.click(r.getByRole('checkbox', { name: /old TVs and phones/ }));
    expect(h()).toBe('Not a good match for this job');
    await fireEvent.click(r.getByRole('radio', { name: /Used mini PC/ }));
    expect(h()).toBe('A comfortable fit');
    await fireEvent.input(r.getByRole('spinbutton', { name: /Electricity price/ }), { target: { value: '0.20' } });
    expect(r.container.textContent).toContain('$1.44');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('always-on: sleep off leaves it asleep overnight; a Pi comes back after a power cut by itself', async () => {
    const r = render(AlwaysOnDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('Still awake at 3 a.m.');
    expect(r.container.textContent).toContain('systemctl mask');
    await fireEvent.click(r.getByRole('checkbox', { name: /Never sleep/ }));
    expect(h()).toBe('Asleep, so nothing answers');
    await fireEvent.click(r.getByRole('checkbox', { name: /Never sleep/ }));
    await fireEvent.click(r.getByRole('checkbox', { name: /Start after a power cut/ }));
    await fireEvent.click(r.getByRole('radio', { name: /A power cut/ }));
    expect(h()).toBe('Still off when the power came back');
    await fireEvent.click(r.getByRole('radio', { name: /Raspberry Pi OS Lite/ }));
    expect(h()).toBe('Back on by itself');
    expect((r.getByRole('checkbox', { name: /Start after a power cut/ }) as HTMLInputElement).disabled).toBe(true);
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('tailnet: port forwarding exposes SSH to strangers; Tailscale reaches home by name with nothing open', async () => {
    const r = render(TailnetDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('It works, but the whole internet can knock');
    await fireEvent.click(r.getByRole('radio', { name: /A stranger on the internet → the Pi’s SSH/ }));
    expect(r.container.textContent).toContain('bots try passwords');
    await fireEvent.click(r.getByRole('radio', { name: 'Tailscale' }));
    expect(h()).toBe('Your devices connect; the internet sees nothing open');
    await fireEvent.click(r.getByRole('radio', { name: /Laptop in a café/ }));
    expect(r.container.textContent).toContain('ssh you@pi');
    expect(r.container.textContent).toContain('curl -fsSL https://tailscale.com/install.sh | sh');
    expect(r.container.textContent).toContain('On a Mac or Windows PC, an iPhone, an iPad or an Android phone');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  // Homelab: Plex and Jellyfin, Immich, Syncthing (#0759)
  it('media server: at home both free; away needs a pass for Plex; Jellyfin links Tailscale', async () => {
    const r = render(MediaServerDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion')).toHaveLength(0);
    expect(h()).toBe('At home, both are free');
    await fireEvent.click(r.getByRole('radio', { name: 'Phone away from home' }));
    expect(h()).toBe('Away from home: Jellyfin over Tailscale is free');
    expect(r.container.textContent).toContain('Remote Watch Pass');
    expect(r.getByRole('link', { name: /Tailscale/ }).getAttribute('href')).toBe('/guides/tailscale-homelab');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Plex Pass on the server' }));
    expect(h()).toBe('Away from home: both work');
    await fireEvent.click(r.getByRole('radio', { name: 'A file the player can’t play' }));
    await fireEvent.click(r.getByRole('radio', { name: 'Raspberry Pi' }));
    expect(h()).toBe('The server has to convert it, and a Pi can’t keep up');
  });

  it('media server: converting a .mkv shows remux, audio conversion, re-encode and burn-in (#0766)', async () => {
    const r = render(MediaServerDemo);
    const h4 = () => r.getByRole('heading', { level: 4 }).textContent ?? '';
    const code = () => [...r.container.querySelectorAll('pre code')].map((e) => e.textContent).join('\n');
    expect(h4()).toBe('Copy the video, convert the audio');
    expect(code()).toContain('-c:v copy -c:a aac -ac 2 -b:a 192k');
    await fireEvent.click(r.getByRole('radio', { name: 'AAC' }));
    expect(h4()).toBe('Remux: seconds, nothing lost');
    await fireEvent.click(r.getByRole('radio', { name: 'HEVC (H.265)' }));
    expect(h4()).toBe('Re-encode to H.264: slow, but only once');
    expect(r.container.textContent).toContain('Fast 1080p30');
    await fireEvent.click(r.getByRole('radio', { name: 'HEVC: about half the size' }));
    expect(h4()).toBe('Remux: seconds, nothing lost');
    await fireEvent.click(r.getByRole('radio', { name: 'Blu-ray pictures (PGS)' }));
    expect(h4()).toBe('Re-encode to HEVC: slow, but only once');
    expect(r.container.textContent).toContain('Burn In');
    await fireEvent.click(r.getByRole('radio', { name: 'Text (SRT)' }));
    expect(code()).toContain('"Arrival (2016).en.srt"');
    expect(r.getByRole('heading', { level: 3 }).textContent).toBe('At home, both are free');
  });

  it('photo storage: defaults last about 12 years; heavy use fills; backups link', async () => {
    const r = render(PhotoStorageDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion')).toHaveLength(0);
    expect(r.container.textContent).toContain('about 12 years');
    expect(h()).toBe('Room for years');
    await fireEvent.input(r.getByRole('slider', { name: /Photos per month/ }), { target: { value: '3000' } });
    await fireEvent.input(r.getByRole('slider', { name: /Videos per month/ }), { target: { value: '200' } });
    expect(h()).toBe('Fills within two years');
    await fireEvent.click(r.getByRole('radio', { name: '8 TB' }));
    expect(h()).toBe('Room for years');
    expect(r.getByRole('link', { name: /Back up every computer/ }).getAttribute('href')).toBe('/guides/homelab-backups');
    expect(r.container.querySelectorAll('.bar')).toHaveLength(11);
  });

  it('syncthing: a conflict appears; without the Pi the Windows PC stays behind', async () => {
    const r = render(SyncthingDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    const click = (name: string) => fireEvent.click(r.getByRole('button', { name }));
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion')).toHaveLength(0);
    expect(h()).toBe('All in sync');
    await click('Windows PC online');
    await click('Edit notes.txt on Mac');
    await click('Edit notes.txt on Windows PC');
    await click('Windows PC online');
    expect(h()).toBe('Conflict: both edits kept');
    expect(r.container.textContent).toContain('.sync-conflict-');
    await click('Reset');
    await click('Raspberry Pi online');
    await click('Windows PC online');
    await click('Edit notes.txt on Mac');
    await click('Mac online');
    await click('Windows PC online');
    expect(h()).toBe('Not in sync yet');
  });

  // Homelab: backups, Home Assistant, Grafana, Claude (#0760)
  it('homelab backups: a fire takes the laptop and the homelab; the monthly drive at a friend’s saves you, a month behind (#0767)', async () => {
    const r = render(BackupDisasterDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('Files lost');
    expect(r.container.textContent).toContain('You lose everything.');
    await fireEvent.click(r.getByRole('checkbox', { name: /homelab machine/ }));
    expect(h()).toBe('Files lost');
    await fireEvent.click(r.getByRole('checkbox', { name: /at a friend’s or a storage unit/ }));
    expect(h()).toBe('You keep your files');
    expect(r.container.textContent).toContain('You lose up to a month of changes.');
    expect(r.container.textContent).toContain('3-2-1 met');
    await fireEvent.click(r.getByRole('radio', { name: /stolen/ }));
    expect(h()).toBe('You keep your files');
    expect(r.container.textContent).toContain('You lose at most a day of changes.');
    await fireEvent.click(r.getByRole('radio', { name: /fire/ }));
    await fireEvent.click(r.getByRole('checkbox', { name: /at a friend’s or a storage unit/ }));
    await fireEvent.click(r.getByRole('checkbox', { name: /fireproof safe/ }));
    expect(h()).toBe('You keep your files');
    expect(r.container.textContent).toContain('3-2-1 not met yet');
    expect(r.getByRole('link', { name: /Syncthing/ }).getAttribute('href')).toBe('/guides/syncthing-file-sync');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('home automation: door only when nobody is home runs for the dog walker', async () => {
    const r = render(HaAutomationDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    await fireEvent.click(r.getByRole('radio', { name: 'The front door opens' }));
    await fireEvent.click(r.getByRole('radio', { name: 'Only when nobody is home' }));
    const next = r.getByRole('button', { name: 'Next event' });
    for (let i = 0; i < 3; i++) await fireEvent.click(next);
    expect(h()).toContain('Runs:');
    for (let i = 0; i < 2; i++) await fireEvent.click(next);
    expect(h()).toContain('Stopped by the condition');
    expect(r.container.textContent).toContain('Whole evening: Ran 1 time');
    expect(r.getByRole('link', { name: /Tailscale/ }).getAttribute('href')).toBe('/guides/tailscale-homelab');
    expect(r.getByRole('link', { name: /without the cloud/ }).getAttribute('href')).toBe('/guides/homelab-local-first-devices');
  });

  it('health dashboard: a full disk and an offline machine raise alerts', async () => {
    resetTempUnitForTest();
    const r = render(HealthDashboardDemo);
    const h = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h()).toBe('All OK');
    const mini = within(r.getByRole('group', { name: 'Mini PC' }));
    await fireEvent.input(mini.getByRole('slider', { name: /Disk used/ }), { target: { value: '93' } });
    expect(h()).toBe('1 alert(s) sent to your phone');
    expect(r.container.textContent).toContain('Mini PC: disk 93% full.');
    await fireEvent.click(within(r.getByRole('group', { name: 'Mac mini' })).getByRole('checkbox', { name: /Online/ }));
    expect(h()).toBe('2 alert(s) sent to your phone');
    expect(r.container.textContent).toContain('has gone quiet');
    setTempUnit('C');
    await tick();
    const pi = within(r.getByRole('group', { name: 'Raspberry Pi 4' }));
    await fireEvent.input(pi.getByRole('slider', { name: /Temperature/ }), { target: { value: '82' } });
    expect(r.container.textContent).toContain('running hot');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('claude helper: reads run, a change waits for approval', async () => {
    const r = render(ClaudeHelperDemo);
    expect(r.container.textContent).toContain('Read: runs right away');
    expect(r.container.textContent).toContain('Waits for your yes.');
    await fireEvent.click(r.getByRole('button', { name: 'Approve: Delete unused Docker images on the mini PC' }));
    expect(r.container.textContent).toContain('Freed space on the mini PC');
    await fireEvent.click(r.getByRole('radio', { name: /reboot/ }));
    expect(r.queryAllByRole('button', { name: /^Approve/ }).length).toBe(0);
    expect(r.container.textContent).toContain('0x50005');
    await fireEvent.click(r.getByRole('radio', { name: /up to date/ }));
    expect(r.getAllByRole('button', { name: /^Approve/ }).length).toBe(2);
    await fireEvent.click(r.getAllByRole('button', { name: /^Decline/ })[0]);
    expect(r.container.textContent).toContain('Skipped: nothing was changed.');
  });

  // Homelab: local-first devices, sensors, history to automations (#0762)
  it('local first: cutting the internet breaks the cloud devices; making them local fixes it', async () => {
    const r = render(LocalFirstDemo);
    expect(r.getByRole('heading', { level: 3 }).textContent).toBe('2 of 4 devices stopped answering');
    await fireEvent.click(within(r.getByRole('radiogroup', { name: 'Hallway light' })).getByRole('radio', { name: 'Local' }));
    await fireEvent.click(within(r.getByRole('radiogroup', { name: 'Thermostat' })).getByRole('radio', { name: 'Local' }));
    expect(r.getByRole('heading', { level: 3 }).textContent).toBe('Still working: everything is local');
    expect(r.container.textContent).toContain('Works with Home Assistant');
    expect(r.container.querySelector('a[href="/guides/homelab-home-automation"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('sensor placement: a window-facing motion sensor warns; the hallway answers who is home', async () => {
    const r = render(SensorPlacementDemo);
    expect(r.getByRole('heading', { level: 3 }).textContent).toBe('1 of 7 everyday questions answered');
    expect(r.container.textContent).toContain('face the room');
    await fireEvent.change(r.getByRole('combobox', { name: 'Motion' }), { target: { value: 'hall' } });
    expect(r.getByRole('heading', { level: 3 }).textContent).toBe('2 of 7 everyday questions answered');
    expect(r.container.textContent).not.toContain('face the room');
    expect(r.container.querySelector('a[href="/guides/esp32-c3-analog-input"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('history: the week shows the washer pattern; dropping sunset lights up lunchtime', async () => {
    resetTempUnitForTest();
    const r = render(HistoryPatternDemo);
    expect(r.getAllByRole('heading', { level: 3 })[0].textContent).toContain('hundreds of watts');
    await fireEvent.click(r.getByRole('radio', { name: 'Bedroom temperature' }));
    expect(r.container.textContent).toContain(formatTemp(26, 'F'));
    await fireEvent.click(r.getByRole('checkbox', { name: 'The sun has set' }));
    await fireEvent.click(r.getByRole('button', { name: 'Next event' }));
    await fireEvent.click(r.getByRole('button', { name: 'Next event' }));
    expect(r.container.textContent).toContain('Lights on, but it’s the middle of the day.');
    expect(r.container.textContent).toContain('On 1 time when you didn’t want it');
    expect(r.container.textContent).toContain('Sensors set');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  // Homelab: drive health (#0769)
  it('drive health: pending sectors fail a hard drive and reach the phone; NVMe wear is watch; a USB case can’t tell (#0769)', async () => {
    const r = render(DriveHealthDemo);
    const h3 = () => r.getByRole('heading', { level: 3 }).textContent;
    expect(h3()).toBe('Healthy');
    await fireEvent.input(r.getByRole('slider', { name: /197 Pending sectors/ }), { target: { value: '3' } });
    expect(h3()).toBe('Replace it now');
    expect(r.container.textContent).toContain('197 Current_Pending_Sector is 3');
    expect(r.container.textContent).toContain('Your phone: Drive health warning');
    expect(r.getByRole('img').getAttribute('aria-label')).toContain('Replace it now');
    await fireEvent.click(r.getByRole('radio', { name: 'NVMe SSD' }));
    expect(h3()).toBe('Healthy');
    await fireEvent.click(r.getByRole('button', { name: 'Worth watching' }));
    expect(h3()).toBe('Watch it');
    expect(r.container.textContent).toContain('Percentage Used:                    85%');
    await fireEvent.click(r.getByRole('radio', { name: 'Drive in a USB case' }));
    expect(h3()).toBe('Can’t tell');
    expect(r.container.textContent).toContain('smartctl -d sat');
    expect(r.container.querySelector('a[href="/guides/homelab-backups"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  // Sensors: IR receiver, ESPHome to Home Assistant (#0775)
  it('ir: the kit remote’s 1 decodes and toggles the LED; a Sony remote is garbled far off and unheard at 56 kHz (#0775)', async () => {
    const r = render(IrRemoteDemo);
    const text = () => r.container.textContent ?? '';
    expect(text()).toContain('Press a button on the remote');
    await fireEvent.click(r.getByRole('button', { name: '1' }));
    expect(text()).toContain('Protocol=NEC Address=0x0 Command=0x45 Raw-Data=0xBA45FF00');
    expect(text()).toContain('LED on GPIO 8: on');
    await fireEvent.click(r.getByRole('radio', { name: 'Sony TV remote' }));
    await fireEvent.click(r.getByRole('button', { name: 'Power' }));
    expect(text()).toContain('Protocol=Sony Address=0x1 Command=0x15');
    expect(text()).toContain('only because it’s close');
    await fireEvent.input(r.getByRole('slider', { name: /Distance/ }), { target: { value: '4.5' } });
    await fireEvent.click(r.getByRole('button', { name: 'Power' }));
    expect(text()).toContain('Protocol=UNKNOWN');
    await fireEvent.click(r.getByRole('radio', { name: '56 kHz (TSOP38256)' }));
    await fireEvent.click(r.getByRole('button', { name: 'Power' }));
    expect(text()).toContain('never hears it');
    expect(r.container.querySelector('a[href="/guides/esp32-c3-serial-output"]')).not.toBeNull();
    expect(r.getByRole('img').getAttribute('aria-label')).toContain('never hears it');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('esphome: a door switch opens and goes backwards when inverted; a BME280 without address: is Unknown (#0775)', async () => {
    const r = render(EsphomeDemo);
    const text = () => r.container.textContent ?? '';
    expect(text()).toContain('device_class: door');
    expect(text()).toContain('binary_sensor.desk_sensor_front_door: Closed');
    expect(r.getByRole('link', { name: 'Is the door open? Reed switches and magnets' }).getAttribute('href')).toBe('/guides/sensors-reed-switch');
    await fireEvent.click(r.getByRole('button', { name: 'Open the door' }));
    expect(text()).toContain('binary_sensor.desk_sensor_front_door: Open');
    await fireEvent.click(r.getByRole('checkbox', { name: 'inverted: true' }));
    expect(text()).toContain('Backwards');
    expect(r.container.querySelector('pre.code')!.textContent).toContain('inverted: true');
    await fireEvent.click(r.getByRole('radio', { name: 'BME280 (temperature, humidity, pressure)' }));
    expect(text()).toContain('platform: bme280_i2c');
    expect(r.container.querySelector('a[href="/guides/sensors-temperature-humidity"]')).not.toBeNull();
    expect(r.container.querySelector('a[href="/guides/sensors-reed-switch"]')).toBeNull();
    expect(text()).toContain('address: 0x76');
    expect(text()).toContain('sensor.desk_sensor_humidity: Updates every 60 s');
    await fireEvent.click(r.getByRole('radio', { name: 'Leave it out' }));
    expect(text()).toContain('its default when the address: line is left out');
    expect(text()).toContain('sensor.desk_sensor_humidity: Unknown');
    expect(r.container.querySelector('a[href="/guides/homelab-home-automation"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  // Sensors: pull-ups, debouncing, I²C, level shifting (#0777)
  it('pull-ups: no resistor flickers; INPUT_PULLUP reads HIGH, then LOW when pressed (#0777)', async () => {
    const r = render(PullUpDemo);
    expect(r.container.textContent).toContain('floats and reads at random');
    await fireEvent.click(r.getByRole('radio', { name: 'Pull-up (INPUT_PULLUP)' }));
    expect(r.container.textContent).toContain('pinMode(4, INPUT_PULLUP);');
    expect(r.container.textContent).toContain('Released reads HIGH');
    await fireEvent.click(r.getByRole('button', { name: 'Press the button' }));
    const cells = [...r.container.querySelectorAll('.reads li')].map((li) => li.className.split(' ').find((c) => c === 'HIGH' || c === 'LOW'));
    expect(cells).toHaveLength(20);
    expect(cells.every((c) => c === 'LOW')).toBe(true);
    expect(r.container.textContent).toContain('digitalRead(BUTTON) == LOW');
    await fireEvent.click(r.getByRole('radio', { name: 'Pull-down (INPUT_PULLDOWN)' }));
    await fireEvent.click(r.getByRole('radio', { name: 'Button to 3.3 V' }));
    expect(r.container.textContent).toContain('digitalRead(BUTTON) == HIGH');
    expect(r.container.textContent).toContain('button from GPIO 4 to 3.3 V');
    expect(r.container.querySelector('a[href="/guides/esp32-c3-boot-pins"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('debounce: a worn button counts five without debouncing and one at 30 ms (#0777)', async () => {
    const r = render(DebounceDemo);
    await fireEvent.click(r.getByRole('radio', { name: 'Worn button' }));
    const slider = r.getByRole('slider', { name: /Debounce time/ });
    await fireEvent.input(slider, { target: { value: '0' } });
    expect(r.container.textContent).toContain('Plain counter: 5 presses');
    expect(r.container.textContent).toContain('Counted 5 for 1');
    await fireEvent.input(slider, { target: { value: '30' } });
    expect(r.container.textContent).toContain('Counted 1 press: right.');
    await fireEvent.click(r.getByRole('radio', { name: 'Quick double press' }));
    await fireEvent.input(slider, { target: { value: '100' } });
    expect(r.container.textContent).toContain('presses get lost');
    expect(r.container.textContent).toContain('DEBOUNCE_MS = 100');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('i2c: three boards scan; a second BME280 clashes until its jumper is bridged (#0777)', async () => {
    const r = render(I2cBusDemo);
    expect(r.container.textContent).toContain('3 device(s) found');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Second temperature sensor (BME280)' }));
    expect(r.container.textContent).toContain('Two boards answer at 0x76');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Second temperature sensor: address jumper bridged' }));
    expect(r.container.textContent).toContain('Found a device at 0x77');
    expect(r.container.textContent).toContain('4 device(s) found');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Remove the pull-ups' }));
    expect(r.container.textContent).toContain('0 device(s) found');
    expect(r.container.textContent).toContain('Pull-ups in parallel: none');
    expect(r.container.textContent).not.toContain('Infinity');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('level shifting: HC-SR04 needs a divider, HC-SR501 is safe, 5 V I²C needs a shifter (#0777)', async () => {
    const r = render(LevelShiftDemo);
    expect(r.container.textContent).toContain('Needs a divider');
    await fireEvent.click(r.getByRole('button', { name: 'HC-SR501 motion sensor' }));
    expect(r.container.textContent).toContain('already 3.3 V');
    await fireEvent.click(r.getByRole('button', { name: '5 V I²C board' }));
    expect(r.container.textContent).toContain('Needs a level shifter');
    await fireEvent.click(r.getByRole('radio', { name: '3.3 V' }));
    expect(r.container.textContent).toContain('wire it straight in');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('climate demo: next to the board reads warm, away reads the room', async () => {
    resetTempUnitForTest();
    setTempUnit('C');
    await tick();
    const r = render(ClimateSensorDemo);
    const h3 = () => r.getByRole('heading', { level: 3 }).textContent;
    expect(h3()).toBe('Reads the board, not the room');
    expect(r.container.textContent).toContain('3 degrees C too warm');
    await fireEvent.click(r.getByRole('radio', { name: 'On wires, a hand’s width away' }));
    expect(h3()).toBe('Reads the room');
    await fireEvent.click(r.getByRole('radio', { name: 'SHT31' }));
    expect(r.container.textContent).toContain('0x44');
    expect(r.container.textContent).toContain('Wire.begin(5, 6)');
    expect(r.container.querySelector('a[href="/guides/sensors-i2c-basics"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
    resetTempUnitForTest();
  });

  it('PIR demo: single trigger flickers, the cat needs range', async () => {
    const r = render(PirRoomDemo);
    const h3 = () => r.getByRole('heading', { level: 3 }).textContent;
    expect(h3()).toBe('Motion seen');
    await fireEvent.click(r.getByRole('radio', { name: 'L: single trigger' }));
    expect(r.container.textContent).toContain('High from 23 s to 28 s');
    await fireEvent.input(r.getByRole('slider', { name: /Range/ }), { target: { value: '7' } });
    await fireEvent.click(r.getByRole('checkbox', { name: 'A cat walks past' }));
    expect(h3()).toBe('1 false trigger');
    await fireEvent.click(r.getByRole('checkbox', { name: 'Just powered on (still warming up)' }));
    expect(r.container.textContent).toContain('warm-up');
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('reed demo: LOW means shut, and a cut wire hides with normally closed', async () => {
    const r = render(ReedDoorDemo);
    const h3 = () => r.getByRole('heading', { level: 3 }).textContent;
    expect(h3()).toBe('Shut');
    expect(r.container.textContent).toContain('pin LOW');
    const slider = r.getByRole('slider', { name: /Door open/ });
    await fireEvent.input(slider, { target: { value: '30' } });
    expect(h3()).toBe('Open');
    await fireEvent.input(slider, { target: { value: '10' } });
    expect(h3()).toBe('Can’t tell');
    await fireEvent.input(slider, { target: { value: '0' } });
    await fireEvent.click(r.getByRole('radio', { name: 'Normally closed' }));
    await fireEvent.click(r.getByRole('checkbox', { name: 'Cut the wire' }));
    expect(r.container.textContent).toContain('never know');
    expect(r.container.querySelector('a[href="/guides/sensors-pull-up-resistors"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });

  it('light demo: the photoresistor goes flat, the BH1750 tops out', async () => {
    const r = render(LightLevelDemo);
    const h3 = () => r.getByRole('heading', { level: 3 }).textContent ?? '';
    expect(h3().startsWith('Living room')).toBe(true);
    await fireEvent.click(r.getByRole('button', { name: 'Direct sun' }));
    expect(r.container.textContent).toContain('54,612');
    expect(r.container.textContent).toContain('its maximum');
    await fireEvent.click(r.getByRole('button', { name: 'Moonlight' }));
    expect(r.container.textContent).toContain('“dark”');
    await fireEvent.click(r.getByRole('radio', { name: '1 kΩ' }));
    await fireEvent.click(r.getByRole('button', { name: 'Office' }));
    expect(r.container.textContent).toContain('“light”');
    expect(r.container.querySelector('a[href="/guides/esp32-c3-analog-input"]')).not.toBeNull();
    expect(r.container.querySelectorAll('animate, animateTransform, animateMotion').length).toBe(0);
  });
});
