// Short topic guides (/guides/{slug}): one idea each, built around one
// interactive demo, short enough to share on Bluesky and Mastodon. The
// catalog metadata (slug, title, hook, minutes, tags, post copy) lives in
// web/src/content/guides/guides.json, which the router and the Go server also read;
// this file holds only each topic's page body, keyed by slug.
import { TOPIC_GUIDES, type TopicMeta } from '../guides';

/** The page body of one topic guide; its metadata comes from the catalog. */
export interface TopicBody {
  /** Shown above the demo: what to do with it. */
  tryIt: string;
  /** The short explanation after the demo. */
  ideas: { title: string; body: string }[];
  /** The one thing to remember. */
  takeaway: string;
  /** The guide shows a temperature, so it gets the °F/°C switch. */
  temps?: true;
}

export type Topic = TopicMeta & TopicBody;

export const TOPIC_BODIES: Record<string, TopicBody> = {
  'one-wire-many-leds': {
    tryIt: 'Send a frame and watch each LED take the first color and pass the rest along. Then break it.',
    ideas: [
      {
        title: 'Position is the address',
        body: 'The board sends one color per LED, in order, down a single data wire. The first LED keeps the first color and forwards the rest. The second keeps the next. Nothing in the data says "LED 7". Being seventh in line is the address.',
      },
      {
        title: 'Silence means "show it"',
        body: 'After the last color the wire goes quiet for about 50 microseconds. Every LED takes that silence as the signal to display what it is holding, so the whole strip changes at once instead of rippling.',
      },
      {
        title: 'It fails quietly',
        body: 'Feed the wrong end and nothing lights. Send too few colors and the tail stays dark. Send too many and the extras fall off the end. A broken LED cuts off everything after it. None of these give an error message.',
      },
    ],
    takeaway: 'Addressable LEDs are a relay, not a bus. Follow the arrows printed on the strip.',
  },
  'delay-vs-millis': {
    tryIt: 'Both boards blink the same LED. Tap the button a few times and compare the scores.',
    ideas: [
      {
        title: 'delay() stops everything',
        body: 'delay(1000) doesn’t schedule anything. It makes the whole program sit still for a second. While it waits, the board can’t read a button, a sensor or a serial command.',
      },
      {
        title: 'Check the clock instead',
        body: 'millis() is the number of milliseconds since the board powered on. Instead of waiting, the loop asks "has a second passed since I last blinked?" and moves on if not. The loop runs thousands of times a second, so it always notices the button.',
      },
      {
        title: 'Subtract, don’t compare',
        body: 'Write millis() - last >= interval, never millis() >= last + interval. The subtraction form keeps working when millis() rolls over to zero after 49.7 days.',
      },
    ],
    takeaway: 'If anything else will ever need to happen, use millis(), not delay().',
  },
  'baud-rate': {
    tryIt: 'The board sends at 115200 baud. Change the speed the monitor listens at and watch where it samples the wire.',
    ideas: [
      {
        title: 'No clock wire',
        body: 'Serial sends bits one after another down one wire, with nothing marking where one bit ends and the next begins. Both ends simply agree on a speed in advance: 115200 bits per second, or 9600, or something else.',
      },
      {
        title: 'Sampling at the wrong moments',
        body: 'The receiver waits for a start bit, then reads the line once per bit at its own speed. If its speed is wrong, those reads land on the wrong bits. It still decodes something, so you get garbage instead of silence.',
      },
      {
        title: 'Two places must match',
        body: 'In a PlatformIO project, Serial.begin(115200) in your code and monitor_speed = 115200 in platformio.ini must be the same number.',
      },
    ],
    takeaway: 'Garbage means the connection works. Check that both baud rates match.',
  },
  'charge-only-cables': {
    tryIt: 'Pick a cable, plug it in, and compare what the board and the laptop each notice.',
    ideas: [
      {
        title: 'Some cables only carry power',
        body: 'A charge-only USB cable has the power and ground wires but leaves out the two data wires, D+ and D−. It looks exactly like a data cable from the outside.',
      },
      {
        title: 'The power light lies',
        body: 'With a charge-only cable the board still gets 5V, so its power light comes on and everything looks normal. The laptop never sees a device, so there is no serial port to upload to.',
      },
      {
        title: 'How to tell',
        body: 'If a cable has ever moved files, photos or connected a phone to a computer, it carries data. Cables that came with chargers, lights and cheap gadgets are often charge-only. Label your good ones.',
      },
    ],
    takeaway: 'No serial port? Swap the cable first. It’s the answer most of the time.',
  },
  'led-power-budget': {
    tryIt: 'Push brightness to full on white and watch the current. Then turn on the power limit.',
    ideas: [
      {
        title: 'About 60 mA per LED, at full white',
        body: 'Each WS2812B LED has a red, a green and a blue part, each drawing up to about 20 mA. Full white lights all three. Ten LEDs at full white can draw around 600 mA.',
      },
      {
        title: 'USB gives about 500 mA',
        body: 'A standard USB port is specified for 500 mA. Ask for more and the voltage sags, the chip’s brownout detector trips, and the board resets, again and again.',
      },
      {
        title: 'Let the library budget for you',
        body: 'FastLED.setMaxPowerInVoltsAndMilliamps(5, 500) estimates every frame’s draw and dims the strip just enough to stay under the limit. For bigger strips, use a separate 5V supply and connect its ground to the board.',
      },
    ],
    takeaway: 'Color and brightness decide the current. Budget for white at full brightness.',
  },
  'esp32-c3-supermini-pinout': {
    tryIt: 'Tap a pin on the photo, or use the filters to find the analog pins, the strapping pins and the onboard LED.',
    ideas: [
      {
        title: 'Two power pins, one ground',
        body: '5V comes straight from USB and is what an LED strip wants. 3.3 is the chip’s own regulated supply, for small sensors. G is ground, shared by everything.',
      },
      {
        title: 'Strapping pins: 2, 8 and 9',
        body: 'The chip reads these at power-on to decide how to start. They work as normal pins afterwards, but don’t wire anything that holds them low while booting. 9 is also the BOOT button, and 8 drives the onboard blue LED.',
      },
      {
        title: '3.3V only',
        body: 'Every GPIO works at 3.3V. Putting 5V on one can damage the chip. That’s why an LED strip’s 5V goes to the 5V pin, and only its data line goes to a GPIO.',
      },
    ],
    takeaway: 'Most pins are free to use. Treat 2, 8 and 9 with care, and never put 5V on a GPIO.',
  },
  'multimeter-probes': {
    tryIt: 'Pick a meter, then click the jack where the black probe goes, then the red one. Try the wrong jacks too.',
    ideas: [
      {
        title: 'Black always goes in COM',
        body: 'COM means common. It is the reference every reading is measured from. On every meter, for every measurement, black goes in COM. It is usually in the middle, often with a black ring.',
      },
      {
        title: 'Red goes in V almost every time',
        body: 'The jack marked V (with Ω, and sometimes mA) is for volts, resistance and continuity. That covers nearly everything you will measure. On a 3-jack meter it is labeled VΩmA. On a 4-jack meter it is VΩ.',
      },
      {
        title: 'The A jacks are only for current',
        body: 'Jacks marked A, mA µA or 10A, with no V, measure current. Inside, they are almost a plain wire to COM. Touch a battery with red in one of them and you short it through the meter, which blows the fuse. Some cheap 10A jacks have no fuse at all.',
      },
    ],
    takeaway: 'Black in COM, red in V. Move red to an A jack only to measure current, then move it straight back.',
  },
  'multimeter-continuity': {
    tryIt: 'Turn the dial to the beep symbol (a diode with sound waves). Then touch the probes to each thing and listen, or here, look.',
    ideas: [
      {
        title: 'A beep means connected',
        body: 'On continuity the meter pushes a tiny current out of red and checks whether it comes back through black. If the path between them is under about 30 to 50 Ω, it beeps. You can keep your eyes on the probes instead of the display.',
      },
      {
        title: 'No beep means open',
        body: 'A broken wire, a cracked solder joint or an open switch shows OL, or a lone 1 on a budget meter. Nothing is getting through. A resistor stays quiet too: it is a path, just not a connection. Some meters show its value here; a budget meter may show over range.',
      },
      {
        title: 'Only on unpowered circuits',
        body: 'The meter supplies its own small voltage to test with. Unplug the board or take the battery out first, or the reading means nothing. Use it to find a bad jumper wire, check a switch, or confirm a solder joint before you power up.',
      },
    ],
    takeaway: 'Power off, dial to the beep, touch both ends. Beep is connected; silence is open.',
  },
  'multimeter-voltage': {
    tryIt: 'Turn the dial to DC volts (V with a straight line), pick something to measure, then swap the probes. On the 3-jack meter, try a range that is too low.',
    ideas: [
      {
        title: 'DC volts, probes across',
        body: 'Voltage is measured across two points, with the circuit running. Black on ground or the minus end, red on the point you want. Batteries, USB and your board are all DC: the V with a straight line, not the V with a wave (~), which is for wall power.',
      },
      {
        title: 'A minus sign is harmless',
        body: 'Swap the probes and the meter shows the same number with a minus in front. It just means red is on the lower voltage. Nothing is damaged. On the SuperMini, black on G and red on 5V should read about 5 V; red on 3.3 should read about 3.3 V.',
      },
      {
        title: 'Manual range: start high',
        body: 'An auto-ranging meter picks the range for you. On a manual meter, the number on the dial is the most that range can show. Not sure what to expect? Start high and turn down. For a 9 V battery, 20 is right. Too low and the display shows a lone 1 at the left: over range.',
      },
    ],
    takeaway: 'Dial to V with a straight line, black on ground, red on the point. A minus sign just means the probes are swapped.',
  },
  'multimeter-current': {
    tryIt: 'Measure the LED’s current: move red to the right jack, set the dial, and put the meter in series. Then try the probes across the battery.',
    ideas: [
      {
        title: 'The meter goes in the circuit',
        body: 'Current is what flows through a wire, so the meter has to be in its path. Break the circuit open, then touch one probe to each side of the gap. All the current now flows through the meter. This is called measuring in series.',
      },
      {
        title: 'Never across a battery',
        body: 'An A jack is almost a plain wire to COM. Put those probes across a battery and you short the battery through the meter. Several amps flow and the fuse blows. A 10A jack with no fuse can get hot or be damaged. After measuring current, move red back to V.',
      },
      {
        title: 'mA for small, 10A for big',
        body: 'An LED draws 10 to 20 mA, so use the mA jack and a mA setting. Use the 10A or A jack only for big loads, like an LED strip on full white, which can draw an amp or more (see How many LEDs can USB power?). Many 10A jacks are rated for short measurements only, often 10 to 30 seconds.',
      },
    ],
    takeaway: 'Current: red to mA, break the circuit, meter in series. Never across a battery. Then move red back to V.',
  },
  // Soldering guides (#0667)
  'soldering-solder-wire': {
    temps: true,
    tryIt: 'Pick a solder and a thickness, and compare what each one needs from your iron.',
    ideas: [
      {
        title: 'Leaded is easiest to learn',
        body: '63/37 solder melts at exactly {temp:183} and sets cleanly, with a bright, shiny finish. Lead-free SAC305 melts at about {temp:217-220}, so it needs a hotter iron, and even its good joints look a little dull. Both make good joints.',
      },
      {
        title: 'The flux is inside the wire',
        body: 'Electronics solder is a hollow wire filled with rosin or no-clean flux. As it melts, the flux strips the thin film of oxide off the metal so the solder can stick. For kits and header pins, pick wire 0.6–0.8 mm thick. Never use plumbing solder: its acid flux keeps eating the copper.',
      },
      {
        title: 'Wash your hands, open a window',
        body: 'The smoke is flux, not lead. An iron is nowhere near hot enough to boil lead, but flux fumes irritate your lungs, so work by an open window or let a small fan carry them away. With leaded solder, wash your hands afterwards and don’t eat while you work.',
      },
    ],
    takeaway: 'Start with 0.8 mm rosin-core solder. 63/37 is easiest; lead-free works too, with a hotter iron.',
  },
  'soldering-iron-temperature': {
    temps: true,
    tryIt: 'Start cold and turn the dial up. Then switch to lead-free, and try a fine tip at the same setting.',
    ideas: [
      {
        title: 'Start at {temp:330-350:10}',
        body: 'That suits leaded solder. Lead-free wants {temp:350-380:10}. Both are well above the melting point, because the joint pulls heat out of the tip the moment they touch.',
      },
      {
        title: 'Too cold, too hot',
        body: 'Too cold and the solder lumps up dull and grainy, and you hold the iron there so long the flux is gone anyway. Too hot and the flux burns off before it can clean the metal, the tip turns black, and copper pads can peel off the board.',
      },
      {
        title: 'Contact beats the dial',
        body: 'Heat flows through the spot where the tip touches. A wide chisel tip pressed against both the pad and the pin, with a tiny bit of solder between them to carry the heat, does more than turning the dial up. A good joint flows in 2–3 seconds.',
      },
    ],
    takeaway: 'Aim for joints that flow in 2–3 seconds. If it’s slow, use a bigger tip before you add heat.',
  },
  'soldering-tinning': {
    tryIt: 'Join the wire to the pad straight away. Then start over, tin both first, and compare.',
    ideas: [
      {
        title: 'Coat each side first',
        body: 'Heat the stripped end of the wire and feed in solder until it soaks through the strands. Then put a thin, shiny layer on the pad or terminal. That is tinning.',
      },
      {
        title: 'Then just touch them together',
        body: 'Hold the tinned wire on the tinned pad and touch the iron to both. The two layers melt into one in about a second. You don’t need a third hand for the solder.',
      },
      {
        title: 'Bare strands go wrong',
        body: 'Untinned stranded wire splays and frays, and solder wicks up under the insulation, leaving a stiff spot that snaps later. Don’t overdo tinning either: just enough to bind the strands together.',
      },
    ],
    takeaway: 'Tin both sides, then join. Two wet surfaces want to become one.',
  },
  'soldering-good-joint': {
    tryIt: 'Each picture is a joint cut in half. Name what you see, then read what caused it.',
    ideas: [
      {
        title: 'Look for the volcano',
        body: 'A good through-hole joint has smooth, slightly hollow sides, like a little volcano around the pin. The solder covers the whole pad and climbs the pin, and you can still see the pin’s shape under it.',
      },
      {
        title: 'Most problems are heat problems',
        body: 'Cold, disturbed and overheated joints all come from heat: too little, a wobble while it cooled, or too much for too long. Heat the pad and pin together, keep it to 2–3 seconds, and hold still until it sets.',
      },
      {
        title: 'Too much, too little',
        body: 'A ball of solder hides whether anything underneath connected. A thin ring is weak. A bridge between pins is a short circuit. Solder wick soaks up the extra, and a touch of fresh solder brings fresh flux to a joint that needs redoing.',
      },
    ],
    takeaway: 'Shape first, then shine. A smooth, hollow-sided cone is a good joint.',
  },
  'soldering-tip-care': {
    tryIt: 'Treat the tip badly and watch it darken until solder won’t stick. Then find the habits that keep it shiny.',
    ideas: [
      {
        title: 'Keep it tinned',
        body: 'A coat of solder on the tip shields it from the air and carries heat into the joint. A bare hot tip oxidizes within minutes, and black oxide won’t take solder at all.',
      },
      {
        title: 'Brass wool, not a soaking sponge',
        body: 'Brass wool scrubs off old solder and burnt flux without cooling the tip. A sponge works if it is damp, not wet: each wipe on a soaking one chills the tip, and over time that wears out its plating.',
      },
      {
        title: 'Switch off with a blob on',
        body: 'Before you turn the iron off, melt a blob of solder onto the tip and leave it there. If a tip has gone black, use tip tinner paste. Never sand or file it: that strips the plating and ruins the tip.',
      },
    ],
    takeaway: 'A shiny tip is a working tip. Tin it before each joint and before you switch off.',
  },
  'soldering-header-pins': {
    tryIt: 'Step through soldering the header pins onto a SuperMini, seen from the side.',
    ideas: [
      {
        title: 'Let the breadboard hold it',
        body: 'A breadboard grips the header pins straight, square and exactly the right distance apart. Put the long ends in the breadboard and the board on top, and you have both hands free.',
      },
      {
        title: 'Tack, check, then commit',
        body: 'Solder just two opposite corners first. If the board sits crooked, you only have one joint to reheat. Once all sixteen pins are soldered, straightening it is nearly impossible.',
      },
      {
        title: 'Safe habits',
        body: 'Always put the iron back in its stand, never on the table. It stays hot enough to burn for several minutes after you switch it off. Work where the flux smoke can drift away, and wash your hands when you finish.',
      },
    ],
    takeaway: 'Breadboard as a jig, two opposite corners, check it’s flat, then the rest.',
  },
  // ESP32-C3: code on the board (#0670)
  'esp32-c3-boot-reset-buttons': {
    tryIt: 'The code on this board went straight to sleep, so there is no port. Hold BOOT, tap RST, let go of BOOT, then upload.',
    ideas: [
      {
        title: 'RST restarts',
        body: 'RST is wired to the chip’s enable pin. While you hold it, the chip is off. When you let go, it starts from the beginning, just like unplugging it. Your code stays in flash and runs again.',
      },
      {
        title: 'BOOT is GPIO9',
        body: 'The chip checks GPIO9 at the moment it starts. Normally the pin is high and your program runs. If BOOT is held down, the pin is low and the chip goes into download mode instead: it runs nothing and just waits for new code. Pressing BOOT on its own does nothing until the next restart.',
      },
      {
        title: 'When you need it',
        body: 'Usually never: the upload tool restarts the board into download mode by itself. You need the buttons when that fails, often because the code on the board crashes, restarts or sleeps so fast that the USB port keeps vanishing. After uploading in download mode, press RST to run the new code.',
      },
    ],
    takeaway: 'Hold BOOT, press and release RST, let go of BOOT, upload, then press RST.',
  },
  'esp32-c3-wont-upload': {
    tryIt: 'Answer each question about your board. Every path ends at something to try.',
    ideas: [
      {
        title: 'No port: cable first',
        body: 'If no new port appears when you plug in, the cable is the usual suspect. Many cables carry power but no data. See “The USB cable that looks fine and isn’t”.',
      },
      {
        title: 'A port, but the wrong one or a busy one',
        body: 'Only one program can use a serial port at a time, so an open serial monitor blocks the upload. With several boards or Bluetooth ports around, check that the upload is using the port that appears when you plug this board in.',
      },
      {
        title: 'A board too busy to listen',
        body: 'If the code on the board crashes, restarts or deep sleeps right away, the USB port comes and goes and the upload can’t connect. Download mode fixes it: hold BOOT, tap RST, let go of BOOT, upload.',
      },
    ],
    takeaway: 'Cable, port, monitor, then download mode. You don’t need a driver for the C3.',
  },
  'esp32-c3-serial-output': {
    tryIt: 'Upload with the defaults and look at the monitor. Then add the build flags, and finally make setup() wait.',
    ideas: [
      {
        title: 'Two serial ports',
        body: 'The ESP32-C3 has a USB serial port built into the chip, on the USB-C connector, and a separate hardware serial port on GPIO21 (TX) and GPIO20 (RX). In Arduino code, Serial means the pins unless you add build_flags = -D ARDUINO_USB_MODE=1 -D ARDUINO_USB_CDC_ON_BOOT=1 to platformio.ini.',
      },
      {
        title: 'Early prints get lost',
        body: 'Every upload or reset restarts the chip, and its USB port disappears and comes back. The serial monitor takes a moment to reconnect, so anything printed in the first second can vanish. Wait for the monitor in setup(), or add delay(2000) before your first print.',
      },
      {
        title: 'The baud rate doesn’t matter here',
        body: 'Over the C3’s own USB port, data moves at USB speed whatever number you pass to Serial.begin(). Baud rate only matters on the TX and RX pins. See “Baud rate: why your serial monitor shows garbage”.',
      },
    ],
    takeaway: 'Blank monitor on a C3? Add the two USB build flags and wait for the monitor in setup().',
  },
  'platformio-first-project': {
    tryIt: 'Tap any line to see what it does. Then change a setting and see what breaks.',
    ideas: [
      {
        title: 'One file describes the board',
        body: 'Every PlatformIO project has a platformio.ini at the top. It says which chip, which board and which framework, so PlatformIO can download the right compiler and upload tool for you.',
      },
      {
        title: 'Use the C3 DevKitM-1 entry',
        body: 'PlatformIO’s standard espressif32 platform has no SuperMini entry. board = esp32-c3-devkitm-1 is the same chip and works. Picking esp32dev, the original ESP32, builds fine and then fails to upload with “This chip is ESP32-C3 not ESP32”.',
      },
      {
        title: 'Build, Upload, Monitor',
        body: 'Your code lives in src/main.cpp. The PlatformIO toolbar has Build (✓) to compile, Upload (→) to compile and send it to the board, and Serial Monitor (the plug) to see what it prints. Libraries listed in lib_deps download on the next build.',
      },
    ],
    takeaway: 'platform espressif32, board esp32-c3-devkitm-1, framework arduino, plus the two USB flags.',
  },
  'esp32-ota-updates': {
    tryIt: 'Try WiFi first. Then upload by cable, and send a few updates over WiFi. Break one with the checkboxes.',
    ideas: [
      {
        title: 'Two slots',
        body: 'The ESP32’s flash has two places for a program, app0 and app1. The default 4 MB layout already has both. The board keeps running from one while the update is written into the other. Only when the new copy arrives complete and checks out does the board switch to it and restart. If it doesn’t, nothing changes.',
      },
      {
        title: 'The first upload is by cable',
        body: 'OTA is code in your sketch: ArduinoOTA.begin() in setup() and ArduinoOTA.handle() in loop(). Set a password with ArduinoOTA.setPassword(). In platformio.ini, add upload_protocol = espota, upload_port = the board’s IP address or its name.local, and the same password as upload_flags = --auth=yourpassword. Your computer must be on the same network.',
      },
      {
        title: 'Keep it listening',
        body: 'Each new version must still call ArduinoOTA.handle() in loop(). Upload code that forgets it, hangs, or sleeps all the time, and nothing is listening for the next update. Then it’s back to the cable.',
      },
    ],
    takeaway: 'First upload by cable, same network, a password, and every version keeps calling ArduinoOTA.handle().',
  },
  // ESP32-C3: wireless and sleep (#0672)
  'esp32-c3-wifi': {
    tryIt: 'Pick a network and watch the serial monitor. Then tick the antenna problem and find the fix.',
    ideas: [
      {
        title: 'Four steps to connect',
        body: 'WiFi.mode(WIFI_STA) makes the board a normal WiFi client. WiFi.begin(ssid, password) starts connecting. Wait until WiFi.status() is WL_CONNECTED, but give up after 15 seconds or so, so a bad network can’t hang the board forever. Then WiFi.localIP() tells you its address.',
      },
      {
        title: '2.4 GHz only',
        body: 'The ESP32-C3 speaks 802.11 b/g/n on 2.4 GHz. It can’t see a 5 GHz-only network at all. Café and hotel networks with a “click to accept” page, and office networks that ask for a username (WPA2-Enterprise), won’t work with WiFi.begin(ssid, password) either. A phone hotspot set to 2.4 GHz is the easy way out.',
      },
      {
        title: 'Stay connected, keep secrets',
        body: 'WiFi drops sometimes. Call WiFi.setAutoReconnect(true), and in loop() check WiFi.status() instead of waiting, so the rest of your code keeps running. Put your network name and password in a secrets.h file, and list it in .gitignore so it never ends up in code you share.',
      },
      {
        title: 'The SuperMini antenna fix',
        body: 'Some SuperMini boards have a poorly placed antenna and won’t connect, even right next to the router. A known workaround for those boards is WiFi.setTxPower(WIFI_POWER_8_5dBm) straight after WiFi.begin(). It lowers the transmit power, and for many people it’s the difference between never connecting and connecting first time.',
      },
    ],
    takeaway: 'Connect with a timeout, use a 2.4 GHz network, and keep your password out of shared code.',
  },
  'ble-vs-wifi': {
    tryIt: 'Tick everything your project needs to do and read the recommendation.',
    ideas: [
      {
        title: 'WiFi: your network and the internet',
        body: 'WiFi joins your home network, so the board can reach the internet, a server or Home Assistant, and move a lot of data. It needs a router and uses more power: the radio draws about 85 mA receiving and short peaks over 300 mA when it transmits.',
      },
      {
        title: 'BLE: a phone nearby, on a battery',
        body: 'Bluetooth Low Energy talks straight to a phone or another board, with no router. It sends small amounts of data, like a reading or an on/off, and uses far less power, which is why it suits battery projects. Indoors both reach roughly the same: a room or two, often 10 to 30 metres, less through walls.',
      },
      {
        title: 'What the C3 doesn’t have',
        body: 'The ESP32-C3 has WiFi 4 (2.4 GHz) and Bluetooth 5 LE. It has no Classic Bluetooth, so no Bluetooth audio and no old-style Bluetooth serial (the BluetoothSerial library). For those, use the original ESP32, or send the data over WiFi instead.',
      },
    ],
    takeaway: 'Internet or lots of data: WiFi. A phone nearby, small data, a battery: BLE.',
  },
  'ble-basics': {
    tryIt: 'Scan, connect, read the LED value, then write 01 to switch it on. Subscribe and press BOOT on the board.',
    ideas: [
      {
        title: 'Advertise, then connect',
        body: 'The board is the peripheral: it keeps advertising its name, many times a second. The phone is the central: it scans, sees the name, and connects. Free apps like nRF Connect and LightBlue let you poke at any BLE device this way.',
      },
      {
        title: 'Services hold characteristics',
        body: 'Once connected, the board offers services, and each service holds characteristics: small named values with a UUID, a long ID number. Here one service holds one characteristic, LED. A real project might add one for a button or a temperature.',
      },
      {
        title: 'Read, write, notify',
        body: 'The phone can read a characteristic, or write to it, and your code reacts: write 01 and the LED turns on. With notify, the board pushes a new value whenever it changes, so the phone doesn’t have to keep asking. On the C3, use the BLE library built into the Arduino core, or NimBLE-Arduino, which is smaller.',
      },
    ],
    takeaway: 'A BLE device is a set of named values. The phone reads them, writes them, or asks to be told when they change.',
  },
  'wifi-brownout-resets': {
    tryIt: 'Start with the thin cable and watch the voltage dip on each WiFi burst. Then try the fixes one at a time.',
    ideas: [
      {
        title: 'WiFi transmits in bursts',
        body: 'Espressif’s datasheet lists transmit peaks of up to 335 mA for the ESP32-C3, against about 25 mA when the radio is quiet. Each burst is only a millisecond or so long, but a thin or long USB cable, a weak port, or long jumper wires drop the voltage during it.',
      },
      {
        title: 'The brownout detector resets the chip',
        body: 'If the supply sags too far, the chip resets itself rather than run unreliably. The serial monitor shows “Brownout detector was triggered”, then the board boots, starts WiFi, and does it again. It looks like a crash, but your code is fine.',
      },
      {
        title: 'Fix the power, not the code',
        body: 'Use a short, thick cable and a good port or charger. Put a 100–470 µF capacitor across 5V and GND near the board, minus leg to GND. Don’t run an LED strip from the board’s 5V pin while using WiFi; give it its own supply (see How many LEDs can USB power?). Lowering the transmit power with WiFi.setTxPower() also helps.',
      },
    ],
    takeaway: 'Resets when WiFi starts are a power problem. Better cable first, then a capacitor.',
  },
  'esp32-c3-deep-sleep': {
    tryIt: 'Turn WiFi and the board’s parts on and off, and change how long it sleeps. Watch the battery life.',
    ideas: [
      {
        title: 'Microamps asleep, milliamps awake',
        body: 'In deep sleep the ESP32-C3 chip draws about 5 µA (Espressif’s datasheet). Awake it draws around 25 mA, and far more with WiFi. But the SuperMini board adds its own: the power LED stays lit and the regulator draws current too, which can be hundreds of times the chip’s. Measure the real number with a multimeter (see Measuring current without blowing the fuse).',
      },
      {
        title: 'Waking up',
        body: 'esp_sleep_enable_timer_wakeup(60 * 1000000ULL) wakes it after a minute (the time is in microseconds). A button can wake it too, but only on GPIO 0 to 5, the C3’s RTC pins. Wire it from GPIO 3 to GND with a 10 kΩ pull-up resistor to 3.3V, then call esp_deep_sleep_enable_gpio_wakeup(1ULL << 3, ESP_GPIO_WAKEUP_GPIO_LOW). Then esp_deep_sleep_start() puts it to sleep.',
      },
      {
        title: 'Waking is a restart',
        body: 'After deep sleep the board starts setup() from the top, and ordinary variables are gone. Mark the ones you want to keep with RTC_DATA_ATTR, like RTC_DATA_ATTR int bootCount = 0;. While asleep, the USB serial port disappears from your computer, so to upload, hold BOOT and tap RST first (see the guide to the boot and reset buttons).',
      },
    ],
    takeaway: 'Sleep as much as you can, wake briefly, and measure the whole board, not just the chip.',
  },
  // ESP32-C3: pins and power (#0671)
  'esp32-c3-boot-pins': {
    tryIt: 'Pick a pin, hang a part on it, and press RESET. Try a button on GPIO 9, held and not held.',
    ideas: [
      {
        title: 'Three pins are read at reset',
        body: 'At the moment you power up or press RESET, the chip checks GPIO 2, 8 and 9 to decide how to start. These are the strapping pins. A moment later they become normal pins again.',
      },
      {
        title: 'GPIO 9 low means "wait for new code"',
        body: 'GPIO 9 has an internal pull-up and the BOOT button, which connects it to ground. Held low at reset, the chip skips your program and waits in download mode. Download mode also needs GPIO 8 high, so nothing should hold it low at reset either. Espressif also recommends keeping GPIO 2 high or floating at reset.',
      },
      {
        title: 'Keep low-pulling parts off them',
        body: 'Don’t put a button to ground, a pull-down resistor, an LED to ground or a sensor that idles low on 2, 8 or 9. Once your program is running they’re fine, but you can’t choose when the board resets. Use another pin, like 4, 6 or 7.',
      },
    ],
    takeaway: 'Board won’t start your code? Check what’s wired to GPIO 2, 8 and 9.',
  },
  'esp32-c3-reserved-pins': {
    tryIt: 'Pick a job. Green pins are good, amber work with care, red to avoid. Tap a pin to see why.',
    ideas: [
      {
        title: 'Some pins are already busy',
        body: 'GPIO 18 and 19 are the USB D− and D+ wires: use them and uploads and the serial monitor stop working. GPIO 11 to 17 talk to the flash chip that holds your program. The SuperMini doesn’t even bring those out to its pins.',
      },
      {
        title: 'Some are busy only sometimes',
        body: 'GPIO 20 and 21 are the chip’s hardware serial port (UART0); the chip prints boot messages on 21 at every reset. GPIO 2, 8 and 9 are read at boot. GPIO 4 to 7 can be used for JTAG debugging, but only if you set that up, so they’re normal pins otherwise.',
      },
      {
        title: 'Analog only on 0 to 4',
        body: 'analogRead() works on GPIO 0 to 4 (ADC1). GPIO 5 is on ADC2, which Espressif lists as unreliable on this chip and which clashes with WiFi. Plain digital jobs like buttons and LEDs can use any free pin.',
      },
    ],
    takeaway: 'First choices: 0, 1, 3, 4 for analog, 4 to 7 and 10 for everything else.',
  },
  'esp32-c3-analog-input': {
    tryIt: 'Slide the voltage and compare the three readings. Press "Read again" to see the noise. Then go above 2.5 V.',
    ideas: [
      {
        title: '0 to 4095, but only up to about 2.5 V',
        body: 'The ADC turns a voltage into a 12-bit number, 0 to 4095. At the Arduino default setting it is only calibrated from 0 to about 2.5 V. Above that the readings flatten out. Never put more than 3.3 V on any pin.',
      },
      {
        title: 'Noisy, and bent at the ends',
        body: 'Each reading jumps around a little, and readings near 0 V and near the top aren’t in a straight line with the voltage. Take several readings and average them. analogReadMilliVolts() uses the chip’s factory calibration and gives you millivolts directly.',
      },
      {
        title: 'Bigger voltages need a divider',
        body: 'To measure a 4.2 V battery, put two resistors in series from the battery to ground and read the point between them. Two equal resistors halve it to 2.1 V. Multiply the reading by 2 in your code. Use large values like 100 kΩ so the divider barely drains the battery.',
      },
    ],
    takeaway: 'Use pins 0 to 4, stay under 2.5 V, average a few analogReadMilliVolts() readings.',
  },
  'esp32-c3-pwm': {
    tryIt: 'Drag the duty cycle to 50% and see how bright it looks. Turn on gamma correction. Then try other frequencies.',
    ideas: [
      {
        title: 'On and off, very fast',
        body: 'A pin can only be on (3.3 V) or off. PWM switches it thousands of times a second. The share of time it is on is the duty cycle. At 25% the LED is on a quarter of the time, and your eye blends that into a dimmer light.',
      },
      {
        title: 'Any output pin, two ways to code it',
        body: 'Any output GPIO can do PWM. analogWrite(pin, 0–255) is the simple way, and it works on every arduino-esp32 version. For more control, arduino-esp32 3.x uses ledcAttach(pin, frequency, bits), then ledcWrite(pin, duty). Version 2.x, which PlatformIO still installs by default, uses a channel number instead: ledcSetup(0, frequency, bits), ledcAttachPin(pin, 0), then ledcWrite(0, duty). The C3 has six PWM channels.',
      },
      {
        title: 'Frequency costs resolution',
        body: 'The timer counts on an 80 MHz clock, so faster PWM leaves fewer steps per cycle: up to 14 bits at 1 kHz, but 6 bits at 1 MHz. For LEDs, 1 to 5 kHz at 8 bits is plenty. Our eyes see 50% duty as much more than half as bright, so a gamma curve makes fades look even.',
      },
    ],
    takeaway: 'Duty cycle sets brightness. analogWrite(pin, 0–255) works everywhere; ledcAttach and ledcWrite give you control on arduino-esp32 3.x.',
  },
  'esp32-c3-power': {
    tryIt: 'Pick a power source and where it connects. Then tick "USB cable also plugged in".',
    ideas: [
      {
        title: '5V pin: anything about 4.5 to 5.5 V',
        body: 'The 5V pin feeds the board’s 3.3 V regulator, just like USB does. A 5 V supply, a USB power bank or 3 × AA batteries all work there. A single LiPo cell (3.7–4.2 V) works too, until it runs low. Never 9 V.',
      },
      {
        title: '3.3 pin: exactly 3.3 V or nothing',
        body: 'Power fed into the 3.3 pin skips the regulator and goes straight to the chip, which can take no more than 3.6 V. Only a regulated 3.3 V supply belongs there. Never 5 V, and never a LiPo straight onto it.',
      },
      {
        title: 'One supply at a time, grounds together',
        body: 'Many SuperMinis have no diode between the USB port and the 5V pin, so an external supply and a USB cable at once can push current back into your computer. Check your board; the safest habit is never both. Connect every ground together, and budget the current (see How many LEDs can USB power?).',
      },
    ],
    takeaway: '5 V goes to the 5V pin, 3.3 V to the 3.3 pin, and only one supply at a time.',
  },
  // Components: capacitors (#0691)
  'capacitor-types': {
    tryIt: 'Type the marking off a capacitor, or tap one of the examples. Then flip the electrolytic, switch to a tantalum, and flip it again.',
    ideas: [
      {
        title: 'Three kinds you will meet',
        body: 'Ceramic capacitors are the small tan or orange beads and the tiny surface-mount blocks, from a few pF up to a few µF. They have no polarity. Aluminium electrolytics are the cans, from about 1 µF to thousands of µF, and they have a negative lead. Tantalums are small, often yellow or orange, and also polarised.',
      },
      {
        title: 'Reading 104',
        body: 'A three-digit code is two digits of value, then the number of zeros, in picofarads. 104 is 10 and four zeros: 100,000 pF, which is 100 nF or 0.1 µF. 472 is 4,700 pF (4.7 nF). A letter after it is the tolerance: J is ±5%, K is ±10%, M is ±20%. Bigger capacitors print the value in full, like 10µF 16V.',
      },
      {
        title: 'Which way round, and how many volts',
        body: 'On an electrolytic the stripe with minus signs marks the negative lead, and on a new part that lead is shorter. On a tantalum the band or + marks the positive lead: the opposite. Put either in backwards and it can heat up, bulge or burn. The voltage printed on it is the most it can take. On the 5 V rail use a 10 V part or higher; 6.3 V works but has little margin.',
      },
    ],
    takeaway: 'Three digits means two digits plus that many zeros, in pF. Electrolytic stripe is negative, tantalum band is positive. Rate it well above your rail.',
  },
  'capacitor-rc-charging': {
    tryIt: 'Press Charge and watch the curve. Then Discharge. Change R or C and notice τ change, or drag the time slider yourself.',
    ideas: [
      {
        title: 'Fast at first, then slow',
        body: 'When you connect a capacitor through a resistor, current starts at V ÷ R and falls as the capacitor fills, so the voltage rises quickly and then creeps up. After one time constant, τ, it is 63% of the way there. After 5τ it is over 99%, and we call it full. Discharging is the same curve upside down.',
      },
      {
        title: 'τ = R × C',
        body: 'Ohms times farads gives seconds. 10 kΩ × 100 µF = 1 second. 1 kΩ × 10 µF = 10 milliseconds. A bigger resistor or a bigger capacitor makes it slower. It doesn’t matter what voltage you charge to: the timing depends only on R and C.',
      },
      {
        title: 'Where you’ll use it',
        body: 'A 10 kΩ resistor and a 100 nF capacitor (τ = 1 ms) smooth out a bouncy push button. The same idea delays a reset at power-on, sets the speed of a fade, and turns PWM into a steady voltage. Each time, τ sets the timescale: a logic input usually crosses its threshold within about one τ, and by 5τ the voltage has settled.',
      },
    ],
    takeaway: 'τ = R × C. After 1τ it’s 63% charged, after 5τ it’s full.',
  },
  'decoupling-capacitors': {
    tryIt: 'Watch the rail dip with no capacitor. Fit one, try the three sizes, then slide it away from the chip.',
    ideas: [
      {
        title: 'Chips gulp current',
        body: 'A digital chip switches millions of times a second, pulling current in spikes that last nanoseconds. The wires back to the regulator have inductance, which resists sudden changes in current. So every spike makes the voltage at the chip’s power pin dip.',
      },
      {
        title: '100 nF, right at the pin',
        body: 'A small ceramic capacitor next to each power pin is a local store of charge. It feeds the spike, and the regulator refills it at its own pace. The path from the capacitor to the pin must be short, because every millimetre of trace adds inductance. A few centimetres away it helps far less. 100 nF is the usual choice. Boards like the SuperMini already have them; add your own when you put a bare chip or sensor on a breadboard.',
      },
      {
        title: 'A big one for LED strips',
        body: 'An LED strip pulls amps, and when it jumps from dark to bright white the long power wires can’t keep up. A large electrolytic, around 1000 µF and rated 10 V for a 5 V strip, across + and − where the power wires meet the strip holds the voltage up and soaks up the surge at switch-on. Mind the stripe: it goes to −.',
      },
    ],
    takeaway: 'A 100 nF ceramic at every chip’s power pin, as close as it fits. A big electrolytic where power enters an LED strip.',
  },
  // Components: transistors and MOSFETs (#0692)
  'bjt-transistor-switch': {
    tryIt: 'Toggle the pin, then drag the base resistor up to 10 kΩ and watch the transistor stop fully turning on. Try a 300 mA load on each part.',
    ideas: [
      {
        title: 'A small current switches a big one',
        body: 'Current into the base (B) lets a much bigger current flow from the collector (C) to the emitter (E). The pin only supplies the base current. The load sits between +5 V and the collector, and the emitter goes to ground. This is called a low-side switch.',
      },
      {
        title: 'The base resistor sets the base current',
        body: 'The base sits about 0.7 V above ground, so the resistor sees 3.3 − 0.7 = 2.6 V. 470 Ω gives about 5.5 mA. Never leave it out: without it the pin would try to push far more current than it can.',
      },
      {
        title: 'Aim for Ic/Ib of 10',
        body: 'Gain (hFE) is how many times the base current the collector can carry. It changes from part to part and with current, so the datasheet gives a minimum. To be sure the transistor is saturated (fully on, with only 0.1–0.3 V across it), give it a tenth of the load current as base current. Too little and it sits half on and gets hot.',
      },
      {
        title: 'Check the pinout',
        body: 'Most TO-92 2N3904s and PN2222As are E-B-C with the flat face toward you. But the P2N2222A is C-B-E, so look up the datasheet for the exact part you have. A 10 kΩ resistor from base to ground keeps it off while the board boots.',
      },
    ],
    takeaway: 'Base current = load current ÷ 10. From 3.3 V that’s 2.6 V ÷ base resistor.',
  },
  'mosfet-switch': {
    temps: true,
    tryIt: 'Start with the AO3400A, then pick the IRFZ44N and see what 3.3 V on its gate does. Set the gate to 10 V. Then untick the pull-down and pick "board booting".',
    ideas: [
      {
        title: 'Voltage on the gate, not current',
        body: 'A MOSFET is turned on by the voltage between gate (G) and source (S). Once the gate is charged, almost no current flows into it, so one pin can switch amps. The load goes between + and the drain (D), and the source goes to ground.',
      },
      {
        title: 'Logic level means "fully on at 5 V, not 10 V"',
        body: 'Rds(on) is the resistance from drain to source when the MOSFET is on, and datasheets give it at set gate voltages. The IRLZ44N promises 25 mΩ at 5 V and the AO3400A 32 mΩ at 4.5 V. The IRFZ44N is only specified at 10 V. At 3.3 V it may barely conduct at all. For a 3.3 V pin, look for an Rds(on) given at 2.5 V.',
      },
      {
        title: 'Heat is current squared times Rds(on)',
        body: 'At 2 A through 40 mΩ the MOSFET makes 0.16 W, which is fine. Halve the gate voltage on the wrong part and it can sit partly on, with most of the supply across it, and burn watts. A tiny SOT-23 part like the AO3400A gets hot sooner than a TO-220.',
      },
      {
        title: 'Two resistors on the gate',
        body: 'A 100 Ω resistor in series with the gate limits the current spike that charges it. A 10 kΩ pull-down from gate to ground holds it off while the board boots and the pin floats. Without it the load can twitch on at power-up.',
      },
    ],
    takeaway: 'From 3.3 V, pick a MOSFET with Rds(on) given at 2.5 V, like the AO3400A, and add a 10 kΩ pull-down.',
  },
  'flyback-diodes': {
    tryIt: 'Switch off with no diode and watch the spike. Then add the diode, band to +, and switch off again. Try it reversed too, while switched on.',
    ideas: [
      {
        title: 'Coils hate sudden change',
        body: 'Relays, motors and solenoids are coils of wire, and a coil stores energy in its magnetic field. Cut the current suddenly and the coil makes whatever voltage it takes to keep it flowing, for a moment: often hundreds of volts at the transistor.',
      },
      {
        title: 'The diode gives the current somewhere to go',
        body: 'Put a diode across the coil with its band (the cathode) to the positive supply and the other end to the transistor. While the switch is on, the diode is reverse biased and does nothing. At switch-off the current loops round through the diode, and the voltage stops about 0.7 V above the supply.',
      },
      {
        title: 'Backwards is worse than none',
        body: 'With the band toward the transistor, the diode conducts from + straight into the transistor every time it turns on. That shorts the supply. A 1N4148 is fine for a small relay. Use a 1N4007 or a Schottky like the 1N5819 for motors and solenoids.',
      },
      {
        title: 'Relay modules often have it already',
        body: 'Most relay modules sold for Arduino and ESP32 already include the transistor and the diode. A bare relay, a motor or a solenoid needs one added. Brushed DC motors also make electrical noise, so a small 100 nF capacitor across the motor helps too.',
      },
    ],
    takeaway: 'Every coil you switch gets a diode across it, band to the positive supply.',
  },
  'bjt-vs-mosfet': {
    temps: true,
    tryIt: 'Start at 50 mA, then drag the current up and watch the transistor drop out. Try 48 V, and a 5 V Arduino pin.',
    ideas: [
      {
        title: 'Small loads: either one',
        body: 'An LED, a buzzer or a small relay draws under 100 mA. A 2N2222 or 2N3904 with a 220 Ω to 1 kΩ base resistor switches it cheaply, and a MOSFET works too. Use whichever you have.',
      },
      {
        title: 'Big loads: a MOSFET',
        body: 'A transistor needs about a tenth of its load current from the pin. At 200 mA that’s 20 mA, as much as an ESP32 pin should give, and past 200 mA it’s more. A MOSFET needs almost no gate current, and with a low Rds(on) it wastes less power than a transistor’s 0.2–1 V drop.',
      },
      {
        title: 'Check three numbers',
        body: 'Drain-source voltage (Vds) above your supply, with room to spare. Current rating above your load. And Rds(on) specified at or below your gate voltage. For a 3.3 V pin that means 2.5 V, like the AO3400A. The IRLZ44N is specified down to 4 V and usually works at 3.3 V for a few amps. The IRFZ44N is specified at 10 V and doesn’t.',
      },
    ],
    takeaway: 'Under 100 mA, either. Over that, a logic-level MOSFET.',
  },
  // Components: resistors and LEDs (#0690)
  'resistor-color-codes': {
    tryIt: 'Tap a band to change its color, or type a value like 4.7k. Then switch to 5 bands to see a precision part.',
    ideas: [
      {
        title: 'Digits, then a multiplier',
        body: 'On a 4-band resistor the first two bands are digits and the third says how many zeros to add. Red, red, brown is 2, 2 and one zero: 220 Ω. Yellow, violet, red is 4, 7 and two zeros: 4,700 Ω, written 4.7 kΩ or 4k7. Gold or silver in the third place divides by 10 or 100 instead.',
      },
      {
        title: 'The odd band out is tolerance',
        body: 'The band set apart at one end is the tolerance, so read from the other end. Gold is ±5%: a 220 Ω part can really be anywhere from 209 to 231 Ω. A 5-band resistor has three digit bands, then the multiplier, and usually a brown ±1% tolerance band.',
      },
      {
        title: 'Only some values exist',
        body: 'Resistors come in the E12 series: 10, 12, 15, 18, 22, 27, 33, 39, 47, 56, 68 and 82, times any power of ten. The E24 series adds twelve values in between. That’s why a kit has 220 Ω and 4.7 kΩ but no 250 Ω or 5 kΩ. If the colors are hard to tell apart, measure it with a multimeter.',
      },
    ],
    takeaway: 'Two digits, then the number of zeros, then the tolerance. When in doubt, measure.',
  },
  'ohms-law-resistors': {
    tryIt: 'Drag the voltage and the resistance. Then switch to series and to parallel and watch the current and the power in each resistor.',
    ideas: [
      {
        title: 'Current = voltage ÷ resistance',
        body: 'That is Ohm’s law, V = I × R, turned around. 5 V across 220 Ω pushes 5 ÷ 220 = 0.023 A, which is 23 mA. Double the resistance and the current halves. Most of the math in a beginner project is this one line.',
      },
      {
        title: 'Series adds, parallel splits',
        body: 'In series the same current flows through both resistors, their resistances add, and the voltage divides between them in proportion. In parallel each resistor gets the full voltage, the currents add, and the total resistance is less than the smaller one. Two equal resistors in parallel make half the value.',
      },
      {
        title: 'Power is heat',
        body: 'A resistor turns voltage × current into heat. The ordinary through-hole kind is rated 1/4 W, which is 250 mW. 5 V across 220 Ω is about 114 mW, which is fine. 5 V across 47 Ω is over half a watt: hot enough to burn a finger, and then itself.',
      },
    ],
    takeaway: 'Current = voltage ÷ resistance, and power = voltage × current. Check the power before you pick a small resistor.',
  },
  'led-basics': {
    tryIt: 'Flip the LED around, take the resistor out, and try each color on the 3.3 V pin.',
    ideas: [
      {
        title: 'Long leg to plus',
        body: 'An LED only conducts one way. The longer leg is the anode and goes toward plus, here the GPIO pin. The shorter leg is the cathode and goes toward ground, and the rim of the LED has a flat edge on that side. Put in backwards on 3.3 V, it just stays dark and comes to no harm.',
      },
      {
        title: 'Each color needs its own voltage',
        body: 'An LED needs a certain voltage across it before it lights, called its forward voltage. Red, yellow and ordinary green LEDs need about 2 V. Blue, white and bright “true green” ones need about 3 V or more, which leaves very little to spare on a 3.3 V pin.',
      },
      {
        title: 'The resistor sets the current',
        body: 'Once it is past its forward voltage, an LED lets almost any current through, so nothing in the LED limits it. A resistor in series does: the voltage left over, divided by the resistance, is the current. A plain 5 mm LED takes 20 mA at most, and on an ESP32 pin 5 to 10 mA is plenty bright. The resistor can go on either leg.',
      },
    ],
    takeaway: 'Long leg to plus, flat edge to ground, and always a resistor in series.',
  },
  'led-resistor-calculator': {
    tryIt: 'Pick where the power comes from, the LED color and the current you want. The resistor and its color bands update as you go.',
    ideas: [
      {
        title: 'Subtract, then divide',
        body: 'Take the LED’s forward voltage away from the supply: that is what the resistor has to drop. Divide by the current you want. A red LED on a 3.3 V pin at 10 mA: (3.3 − 2.0) ÷ 0.010 = 130 Ω.',
      },
      {
        title: 'Round up, never down',
        body: 'There is no 130 Ω in a kit. Take the next E12 value up, 150 Ω, and the current comes out a little lower, 8.7 mA, which you won’t notice. Rounding down pushes the current past what you asked for.',
      },
      {
        title: 'Go easy on the pin',
        body: 'An ESP32-C3 pin is happy supplying about 20 mA and can give about 40 mA at most, with its voltage sagging as you draw more. Keep an LED on a pin to 5–10 mA. For anything brighter, or for several LEDs, power them from 5 V and switch them with a transistor.',
      },
    ],
    takeaway: 'Subtract, divide, round up to the next standard value. For a red LED on an ESP32 pin, 150 to 330 Ω is about right.',
  },
  // Raspberry Pi: setup, WiFi and Bookworm (#0719)
  'pi-imager-setup': {
    tryIt: 'Everything starts switched on. Turn settings off one at a time and see what the first boot looks like from your laptop.',
    ideas: [
      {
        title: 'Do it before the first boot',
        body: 'In Raspberry Pi Imager, choose the board, the OS and the SD card, then edit the OS customisation settings when it asks. They are written to the card and applied the first time the Pi starts. With no keyboard or screen, this is your only chance to tell the Pi anything.',
      },
      {
        title: 'There is no default user',
        body: 'Since April 2022, Raspberry Pi OS has no built-in pi user with the password raspberry. If you don’t set a username and password, the Pi waits for you to create one on a screen you don’t have.',
      },
      {
        title: 'WiFi and SSH, or no way in',
        body: 'Without WiFi details it never joins your network. Without SSH it joins but refuses connections. Give the first boot a few minutes, since it sets itself up and restarts once, then connect with ssh and the hostname you chose, plus .local. A public key means no password to type.',
      },
    ],
    takeaway: 'Set the hostname, a user, WiFi and SSH in Imager before you flash. Then ssh in to yourname.local.',
  },
  'pi-wifi-2-4ghz': {
    tryIt: 'Pick how your router is set up and which Pi you have, and see whether it joins. Then try the Zero 2 W on a 5 GHz-only network.',
    ideas: [
      {
        title: 'Some Pis only hear 2.4 GHz',
        body: 'The Pi Zero W, Zero 2 W and Pi 3 B only have 2.4 GHz WiFi. The Pi 3 B+, Pi 4 and Pi 5 do both 2.4 and 5 GHz. A 5 GHz-only network is invisible to a Zero 2 W, and headless there is no error message: the Pi just never shows up.',
      },
      {
        title: 'One name for both bands usually works',
        body: 'Most home routers broadcast the same name on both bands, and a 2.4 GHz Pi simply joins on 2.4. Band steering, where the router pushes devices between bands, can cause odd drops; if it does, give the 2.4 GHz band its own name. Set the right WiFi country too, or some channels are blocked.',
      },
      {
        title: 'The fix, and how to check',
        body: 'In Imager, enter a network the Pi can hear: turn on or split out the router’s 2.4 GHz band, or set a phone hotspot to 2.4 GHz just for first setup. Once connected, iwgetid -r shows the network name and iw dev wlan0 link shows the frequency: 24xx MHz is 2.4 GHz.',
      },
    ],
    takeaway: 'A Zero 2 W needs 2.4 GHz. If the Pi never appears, check the band before the password.',
  },
  'pi-bookworm-changes': {
    tryIt: 'Pick a step from an old tutorial. See what it does on Bookworm, and what to type instead.',
    ideas: [
      {
        title: 'Boot files moved',
        body: 'config.txt and cmdline.txt now live in /boot/firmware/. The old /boot/config.txt is only a note pointing there, so edits to it do nothing.',
      },
      {
        title: 'NetworkManager runs the network',
        body: 'WiFi and IP addresses are handled by NetworkManager. Editing wpa_supplicant.conf or dhcpcd.conf no longer does anything. Use nmcli, or sudo nmtui for a menu.',
      },
      {
        title: 'pip needs a virtual environment',
        body: 'pip install outside a virtual environment stops with externally-managed-environment. Make one with python3 -m venv, or install the Debian package, python3- followed by the library name, with apt.',
      },
      {
        title: 'The desktop is Wayland',
        body: 'The desktop runs Wayland: first on the Pi 4 and Pi 5, and on every model since late 2024. Tools that talk to X11, like xset and xdotool, may do nothing. Look for the setting in raspi-config first.',
      },
    ],
    takeaway: 'On Bookworm, look in /boot/firmware, use nmcli for the network, and a venv for pip.',
  },
  // Raspberry Pi: power and SD cards (#0720)
  'pi-undervoltage': {
    tryIt: 'Pick a board, a supply, a cable and what the Pi is doing, and watch the voltage at the Pi. Then decode a get_throttled value.',
    ideas: [
      {
        title: 'Symptoms that don’t look like power',
        body: 'Random reboots, SD card errors, WiFi dropping out, USB drives disconnecting, everything slow. On the desktop a lightning bolt or a low-voltage warning appears. Headless you see nothing, but the kernel log says "Undervoltage detected!".',
      },
      {
        title: '4.63 V is the line, and the cable eats into it',
        body: 'Official supplies give 5.1 V (Pi 4: 3 A over USB-C; Zero 2W: 2.5 A over micro-USB), so there is room to lose some. Below about 4.63 V at the board the firmware flags under-voltage and slows the processor. Both wires of a cable have resistance: a thin 2 m cable is close to 1 Ω there and back, so at 1 A it loses almost a volt. Phone chargers and laptop ports sag further as the Pi works harder. The numbers in the demo are a simplified model with typical values.',
      },
      {
        title: 'Ask the Pi',
        body: 'Run vcgencmd get_throttled. 0x0 is all clear. The low four bits are what is happening now: under-voltage, CPU speed capped, throttled, soft temperature limit. Bits 16 to 19 are the same four "since boot". 0x50005 is the classic bad supply. sudo dmesg | grep -i voltage shows when it happened.',
      },
    ],
    takeaway: 'Use the official supply, or a 5.1 V supply with a short, thick cable. If get_throttled says anything but 0x0, fix the power first.',
  },
  'pi-sd-card-corruption': {
    tryIt: 'Slide to the moment the plug comes out during a file save and see what the card is left with. Then turn on the overlay file system and try again.',
    ideas: [
      {
        title: 'Linux is always writing',
        body: 'Logs, settings and caches get written even when the Pi is idle. A save happens in steps, and the filesystem’s journal covers a cut between steps. But the card’s own controller rewrites data in big flash blocks, and a cut in the middle of that can damage files nobody was saving. Under-voltage (see the under-voltage guide) does the same damage. The demo is a simplified model.',
      },
      {
        title: 'Shut down, then unplug',
        body: 'Run sudo poweroff, wait for the green LED to stop flashing, then pull the plug. Buy name-brand A1 or A2 cards from a real shop: fakes fail more, and some claim more space than they have. Once it works, keep a backup image of the card.',
      },
      {
        title: 'For a box that gets unplugged, make the card read-only',
        body: 'A speaker or a display gets switched off at the wall. In sudo raspi-config, Performance Options, turn on Overlay File System: writes go to memory and vanish at reboot, so nothing is written to the card. To change settings, turn it off, reboot, make the change, then turn it back on.',
      },
    ],
    takeaway: 'Shut down before you unplug. If it will be unplugged anyway, turn on the overlay file system.',
  },
  // Raspberry Pi: Volumio and RGB panels (#0721)
  'pi-volumio-streaming': {
    tryIt: 'Pick how people will play: a phone’s Spotify app, an iPhone, internet radio. See which Volumio feature handles it, whether it’s free, and the path the sound takes to the speakers.',
    ideas: [
      {
        title: 'A music player set up from a web page',
        body: 'Volumio is a whole operating system image for music. Flash it with Raspberry Pi Imager, boot, and open volumio.local in a browser on the same network. Everything after that, from the audio output to the plugins, is set in that page. If the Pi isn’t on your network yet, it starts its own WiFi hotspot so you can join it and finish setup. At our space one runs the front speakers on a Pi Zero 2W.',
      },
      {
        title: 'Everyone plays from their own app',
        body: 'The free version takes AirPlay from iPhones and Macs, UPnP/DLNA from laptop and Android apps, its own internet radio, and files on a USB stick or network share. Spotify Connect comes from a free plugin: each person casts from their own Spotify app, which needs their own Spotify Premium account, so nobody shares a login. Tidal Connect, Qobuz Connect and Bluetooth input need Volumio Premium, a paid subscription. Volumio moves features between plans, so check the current plans.',
      },
      {
        title: 'Make it easy to share',
        body: 'Give the player a clear name such as “Front Speakers” so people pick the right one, and set a maximum volume in its settings. A Zero 2W only sees 2.4 GHz WiFi, wants a proper power supply, and has no headphone jack: add a DAC HAT or a USB DAC, or run HDMI to a receiver, then an amplifier unless the speakers are powered. Volumio keeps its system read-only and writes only settings to the card, but shut it down from its menu when you can.',
      },
    ],
    takeaway: 'Volumio turns a Pi into a speaker anyone on the WiFi can play to. AirPlay, UPnP, radio and Spotify are free; Tidal, Qobuz and Bluetooth need Premium.',
  },
  'pi-rgb-matrix-flicker': {
    tryIt: 'The panel starts as a fresh install leaves it. Turn the sound off, match the mapping to the HAT and raise the slowdown, then reserve a core and trade PWM bits for refresh.',
    ideas: [
      {
        title: 'The Pi 4 is too fast for the panel',
        body: 'A HUB75 panel is fed by clocking pixels in over GPIO, and a Pi 4 can toggle the pins faster than the panel can take them. You get garbage or shimmering pixels. --led-slowdown-gpio adds wait states: try 2, then 3 or 4. --led-gpio-mapping must match the adapter: adafruit-hat for the Adafruit Bonnet or HAT, adafruit-hat-pwm only if you have soldered a wire between GPIO 4 and GPIO 18.',
      },
      {
        title: 'Sound and Linux get in the way',
        body: 'The onboard sound uses the same PWM hardware, and the library refuses to start while its driver (snd_bcm2835) is loaded. Put dtparam=audio=off in /boot/firmware/config.txt (or blacklist snd_bcm2835) and reboot. Linux also moves other work onto the core refreshing the panel; reserving core 3 with isolcpus in /boot/firmware/cmdline.txt (on the same line as everything else) steadies it. Run the program with sudo; the library drops root once it has set up the pins.',
      },
      {
        title: 'Refresh against color, and a separate supply',
        body: 'Fewer PWM bits mean fewer brightness levels per color but a higher refresh rate; the library’s --led-show-refresh prints the real number. Chaining panels lowers it. Power the panels from their own 5 V supply sized for every LED at full white, never from the Pi’s 5 V pin, and join the grounds.',
      },
    ],
    takeaway: 'Sound off, the right mapping, a slowdown of 2 or more, a reserved core, and its own 5 V supply. Then trade PWM bits for refresh.',
  },
  // Raspberry Pi batch 2: finding, models and GPIO (#0723)
  'pi-find-on-network': {
    tryIt: 'Pick the network the Pi is on and your laptop’s system. See which ways of finding it work, and why some networks hide it completely.',
    ideas: [
      {
        title: 'Try the name first',
        body: 'Raspberry Pi OS answers to its hostname plus .local, using multicast DNS (the Avahi service). If you set the hostname mypi in Imager, run ping mypi.local and the reply shows its address. macOS, current Windows and most desktop Linux understand .local names. Give a new Pi a few minutes on its first boot before you look.',
      },
      {
        title: 'Then the router, or a scan',
        body: 'Your router’s web page lists the devices it has given addresses to; look for the hostname. A scan works too: nmap from the laptop, or a scanner app such as Fing on a phone on the same WiFi, which lists the maker as Raspberry Pi. arp -a only lists devices the laptop has talked to recently, so ping first.',
      },
      {
        title: 'Some networks hide it',
        body: 'Guest networks usually keep devices apart (client isolation), so the laptop can’t reach the Pi even with its address. Café WiFi with a sign-in page never lets the Pi online, because it can’t click Accept. Many office and campus networks block the multicast that .local names need. Put the laptop and the Pi on a phone hotspot instead, set to 2.4 GHz for a Zero 2W.',
      },
    ],
    takeaway: 'Try yourname.local first, then the router’s list. On guest, café or office WiFi, use a phone hotspot.',
  },
  'pi-models-compared': {
    tryIt: 'Tick what your project needs. See which board fits, what you give up, and which boards it rules out.',
    ideas: [
      {
        title: 'Zero 2W: small, frugal, 2.4 GHz',
        body: 'A quad-core 1 GHz board with 512 MB of memory, 65 by 30 mm, drawing well under a watt at idle. It has 2.4 GHz WiFi only, one mini-HDMI port, one micro-USB data port, and no Ethernet or headphone jack. Ideal for one job that runs all day, like the Volumio speaker at our space.',
      },
      {
        title: 'Pi 4: the all-rounder',
        body: 'Quad-core 1.8 GHz with 1 to 8 GB, both WiFi bands, Gigabit Ethernet, four full-size USB ports, two micro-HDMI ports and a headphone jack, on a 5.1 V 3 A USB-C supply. It is the usual board for RGB LED panels, which is why our two displays run on Pi 4s.',
      },
      {
        title: 'Pi 5: when you need speed',
        body: 'Quad-core 2.4 GHz and up to 16 GB, two to three times faster than a Pi 4, with the same ports except the headphone jack, plus a PCIe connector, a power button and a real-time clock. It wants a 5 A USB-C supply, and some older libraries and HATs don’t support it yet.',
      },
    ],
    takeaway: 'One small job on WiFi: Zero 2W. Ethernet, two screens or LED panels: Pi 4. Heavy computing: Pi 5.',
  },
  'pi-gpio-pinout': {
    tryIt: 'Tap a pin to see what it does. Switch between physical pin numbers and GPIO numbers, and use the filters to find I2C, SPI, UART and PWM.',
    ideas: [
      {
        title: 'Two ways to number a pin',
        body: 'Physical numbers count the header itself: pin 1 in one corner, odd pins down one row and even pins down the other. GPIO numbers, also called BCM numbers, are the chip’s names for the pins, and they are what code uses: in gpiozero, LED(17) means GPIO 17, which is physical pin 11. The layout is the same on the Zero 2W, Pi 4 and Pi 5.',
      },
      {
        title: '3.3 V only, and not much current',
        body: 'GPIO pins work at 3.3 V and are not 5 V tolerant: 5 V on a GPIO pin can permanently damage the Pi. A pin can give up to 16 mA, and all of them together 50 mA, so light an LED through a resistor and switch anything bigger with a transistor. Two pins are 5 V, two are 3.3 V, and the eight ground pins are all connected.',
      },
      {
        title: 'Pins with a second job',
        body: 'GPIO 2 and 3 are I2C, with built-in pull-up resistors. GPIO 7 to 11 are SPI, 14 and 15 are the serial port (UART), and 12, 13, 18 and 19 can do hardware PWM. GPIO 0 and 1 are kept for HAT ID chips. Turn on I2C, SPI or the serial port in sudo raspi-config, under Interface Options.',
      },
    ],
    takeaway: 'Code uses GPIO numbers, not pin numbers. Everything is 3.3 V: never put 5 V on a GPIO pin.',
  },
  // Raspberry Pi batch 2: Zero USB ports, Pi 4 HDMI, heat (#0724)
  'pi-zero-usb-ports': {
    tryIt: 'Pick a device and a port and see what happens. Start with the classic mistake: a keyboard in the power port.',
    ideas: [
      {
        title: 'Two ports, one job each',
        body: 'The Zero 2W has two micro-USB ports side by side. The one at the corner, marked PWR IN, takes power and nothing else. The one marked USB is the only data port. A keyboard, a drive or a USB sound card in PWR IN gets power but no data, so nothing happens: the keyboard stays dead, the drive never appears.',
      },
      {
        title: 'You need an adapter, or a hub',
        body: 'Keyboards and drives have full-size USB plugs. A micro-USB OTG adapter (a micro-USB plug with a USB-A socket) puts one device on the USB port; a hub on that port gives you several. A hard drive draws more than the port can supply, so give it a powered hub.',
      },
      {
        title: 'The video port is mini-HDMI',
        body: 'The third port is mini-HDMI, not micro-HDMI like the Pi 4. A Pi 4 cable won’t fit: you need a mini-HDMI to HDMI cable or adapter.',
      },
    ],
    takeaway: 'Power in PWR IN, everything else in USB through an OTG adapter or a hub.',
  },
  'pi4-micro-hdmi': {
    tryIt: 'Pick the port, when the screen is switched on and the cable, and see whether you get a picture and why.',
    ideas: [
      {
        title: 'Two ports, and HDMI0 comes first',
        body: 'A Pi 4 has two micro-HDMI ports. HDMI0, the one next to the USB-C power socket, is the first output: with one screen, use it. If one port gives nothing, try the other.',
      },
      {
        title: 'Switch the screen on first',
        body: 'At boot the Pi asks the screen what it can show. Most screens answer even when they come on later, but a few say nothing while they are off, and the Pi starts with no picture. Turn the screen on before the Pi, especially when both share a power strip. Very cheap cables can leave out the wire that tells the Pi a screen is there.',
      },
      {
        title: 'Forcing a picture on Bookworm',
        body: 'Bookworm’s KMS graphics driver ignores the old hdmi_force_hotplug line in config.txt. To force an output, add video=HDMI-A-1:1280x720@60D to the end of the single line in /boot/firmware/cmdline.txt (HDMI-A-2 for the second port), then reboot. And mini-HDMI is the Zero’s connector: a Zero cable won’t fit a Pi 4.',
      },
    ],
    takeaway: 'HDMI0 next to the power socket, the screen on before the Pi, a decent micro-HDMI cable.',
  },
  'pi4-heat-throttling': {
    temps: true,
    tryIt: 'Pick what the Pi is doing and how it is cooled, and watch ten minutes of temperature and clock speed. The numbers are an illustrative model.',
    ideas: [
      {
        title: 'The Pi protects itself',
        body: 'Between {temp:80} and {temp:85} a Pi 4 slows its Arm cores step by step; at {temp:85} it slows the GPU too. Nothing breaks, but everything gets slower: a compile takes longer, an LED panel flickers, music stutters.',
      },
      {
        title: 'Check it',
        body: 'vcgencmd measure_temp prints the chip temperature (always in Celsius). vcgencmd get_throttled shows whether it has been capped or throttled; the under-voltage guide decodes it. If it is throttling but under-voltage isn’t set, it is heat.',
      },
      {
        title: 'Give the heat somewhere to go',
        body: 'A long busy job, like a compile or driving an RGB panel, heats the chip for minutes. A bare board in a closed box is the worst case: the air inside just gets hotter. Stick-on heatsinks help, a case with vents helps, and a small fan fixes it.',
      },
    ],
    takeaway: 'Under a long load, give a Pi 4 a heatsink and moving air; never a bare board in a sealed box.',
  },
  // Raspberry Pi batch 2: WiFi dropouts, run on boot, SD backup (#0725)
  'pi-wifi-dropouts': {
    tryIt: 'Answer the questions in order. Each one is a command or a look at the router, and each Yes ends at the likely cause and its fix.',
    ideas: [
      {
        title: 'Rule out the power first',
        body: 'WiFi is one of the first things to fail when the supply sags. vcgencmd get_throttled prints 0x0 when the power has been fine since boot; anything with an under-voltage flag means fix the supply before anything else.',
      },
      {
        title: 'Power saving makes a quiet Pi go deaf',
        body: 'The WiFi chip can doze between packets. A Pi that mostly waits for SSH or a web page can stop answering. Check with iw wlan0 get power_save; turn it off for the connection with nmcli connection modify (connection name) 802-11-wireless.powersave 2. The value 2 means off, and it survives a reboot.',
      },
      {
        title: 'Sometimes it never left',
        body: 'The router may give it a new address, so the old one stops answering. Use the name, mypi.local, or reserve its address in the router. Weak signal (the Zero 2W’s small antenna, a metal case) and routers that move devices between 2.4 and 5 GHz under one network name cause real drops; a separate 2.4 GHz name fixes the second.',
      },
    ],
    takeaway: 'Check get_throttled, then power saving, then the address. Most dropouts are one of those three.',
  },
  'pi-run-on-boot': {
    tryIt: 'All seven lines start on and the service works. Turn one off, pick whether the Pi boots or the program crashes, and see what systemd does.',
    ideas: [
      {
        title: 'A service file is a short recipe',
        body: 'It lives in /etc/systemd/system/, named after the service. [Unit] says what it is and what to wait for; [Service] says what to run, where, as whom, and what to do when it stops; [Install] says when to start it. Then sudo systemctl daemon-reload and sudo systemctl enable --now (name).',
      },
      {
        title: 'The lines that matter',
        body: 'Full paths in ExecStart, because a service doesn’t start in your home folder. After= and Wants=network-online.target together, so it waits for the network. Restart=on-failure with a RestartSec of a few seconds, because Restart is off by default. WantedBy=multi-user.target, or enable has nothing to hook into.',
      },
      {
        title: 'Why not rc.local or cron @reboot',
        body: 'Both start a program once and forget it: no restart after a crash, no waiting for the network, and output that goes nowhere. A service gets all three, and systemctl status and journalctl -u (name) -f show what it’s doing.',
      },
    ],
    takeaway: 'Full paths, wait for the network, Restart=on-failure, and an [Install] section. Then enable it.',
  },
  'pi-backup-sd-card': {
    tryIt: 'Pick your computer, then the source and the destination. Copy the card to pi.img and see the command; pick your own disk as the destination and see why dd won’t be shown.',
    ideas: [
      {
        title: 'Copy the whole card, not just your files',
        body: 'An image of the card brings back the system exactly as it was: settings, installed programs, your project. Take one when it works, before an upgrade or a big change.',
      },
      {
        title: 'dd copies whatever you point it at',
        body: 'Find the card by its size with diskutil list on a Mac or lsblk on Linux, unmount it, then dd if= the card of= pi.img. if is the input, of is the output. Swap them, or pick the wrong disk number, and dd overwrites that disk without asking. On a Mac, the rdisk name reads much faster than disk. Windows has no dd: Win32 Disk Imager’s Read button saves the card to an .img file instead. Compress the image with gzip afterwards: it is as big as the card.',
      },
      {
        title: 'Other ways in and out',
        body: 'On the Pi’s desktop, SD Card Copier copies the running card to a second card in a USB reader. To restore, Raspberry Pi Imager’s Use custom writes pi.img or pi.img.gz to a new card, and lists only removable drives.',
      },
    ],
    takeaway: 'Image the card before you change anything. Check the disk number twice, and restore with Imager’s Use custom.',
  },
  // Raspberry Pi batch 2: Zero audio, RGB panel basics and power (#0726)
  'pi-zero-audio-out': {
    tryIt: 'Pick how the sound gets out and what matters most to you, and see the wiring, the setup step and where each way falls short.',
    ideas: [
      {
        title: 'No jack, four ways out',
        body: 'A Pi Zero 2W has no headphone jack and no analog audio at all. The sound has to leave as digital and become analog somewhere else: on a DAC board on the GPIO header, in a USB DAC, in the TV or receiver at the end of an HDMI cable, or in a Bluetooth speaker.',
      },
      {
        title: 'A DAC HAT is the cleanest',
        body: 'An I2S DAC HAT or pHAT sits on the 40-pin header and has its own converter chip. Enable it with one dtoverlay line at the end of /boot/firmware/config.txt; the board’s maker tells you which line, then reboot and check with aplay -l. A USB DAC needs no setup at all, but plugs into the Zero’s only data port through an OTG adapter.',
      },
      {
        title: 'HDMI and Bluetooth',
        body: 'HDMI carries sound to a TV or AV receiver over the mini-HDMI port, and an HDMI audio extractor splits it out for an amplifier. Bluetooth needs no wires to the speaker, but pairing takes a few commands, the sound is compressed and it arrives late: fine for music, bad for video. For a Volumio speaker, a DAC HAT or a USB DAC is the usual choice.',
      },
    ],
    takeaway: 'For music, a DAC HAT or a USB DAC. HDMI if a TV or receiver is already there. Bluetooth when wires are the bigger problem than delay.',
  },
  'pi-rgb-matrix-basics': {
    tryIt: 'Pick a panel size, then add panels to the chain and parallel chains, and watch the resolution, the command line and the refresh rate change.',
    ideas: [
      {
        title: 'Rows, columns and scan',
        body: 'A HUB75 panel is named by its pixels: 64×32 is 64 columns and 32 rows, set with --led-cols=64 --led-rows=32. It never lights every row at once. A 64×32 panel lights two rows at a time and steps through all 16 pairs, fast enough that you see a full picture: that is its 1:16 scan.',
      },
      {
        title: 'Chains and parallel chains',
        body: 'Panels chain from OUT to IN with a ribbon cable, and --led-chain says how many: three 64×32 panels in a chain make one 192×32 display. Parallel chains run side by side from separate outputs, set with --led-parallel. The library drives up to three on a 40-pin Pi, but only if the adapter board has the outputs; many single-chain HATs and bonnets have one.',
      },
      {
        title: 'More pixels, lower refresh',
        body: 'Every refresh clocks every pixel of the chain out over GPIO, so a longer chain refreshes more slowly; below about 100 Hz you can see it flicker. Parallel chains are clocked out together, so six panels as three chains of two refresh much faster than one chain of six. --led-show-refresh prints the real number.',
      },
    ],
    takeaway: 'Size sets the rows and columns, the chain makes it wider, parallel chains make it taller without slowing it down.',
  },
  'pi-rgb-matrix-power': {
    tryIt: 'Set the panels, the brightness and what they show, and pick a supply. See the current, what to buy and how thick the wires should be.',
    ideas: [
      {
        title: 'Amps, not milliamps',
        body: 'A 64×32 panel at full white and full brightness can draw around 4 A at 5 V, a 32-wide one about half that. The math is the same as for an LED strip: the full-white current times how much of each colour is lit times the brightness. Check your panel’s label or datasheet for its own figure.',
      },
      {
        title: 'Most frames draw far less',
        body: 'A typical picture lights a fraction of the LEDs, and text on black even less, so a sign may average a few hundred milliamps per panel. But one white frame, a flash or a test pattern draws the full amount, so size the supply for full white at the brightness you run, plus about 20% spare. --led-brightness turns the whole panel down and the current with it.',
      },
      {
        title: 'Wire it like a power tool, not a gadget',
        body: 'Give the panels their own 5 V supply. Run a pair of thick wires from the supply to each panel rather than through one panel to the next, and join the supply’s ground to a ground pin on the Pi. Never feed panels from the Pi’s 5 V pin: it can only pass what the Pi’s own supply can spare.',
      },
    ],
    takeaway: 'Budget about 4 A per 64×32 panel at full white, give them their own 5 V supply with thick wires to every panel, and share ground with the Pi.',
  },
  // Homelab: what it is, an always-on server, Tailscale (#0765)
  'homelab-what-is-it': {
    tryIt: 'Pick a machine and the jobs you want it to do. See whether it’s a comfortable fit, and what it costs to leave on all month at your electricity price.',
    ideas: [
      {
        title: 'A computer that works for you',
        body: 'A homelab is simply a computer at home, running all the time, doing jobs for you: streaming your films, backing up the family’s photos, keeping files in sync, running the house. It isn’t a rack of servers or expensive networking gear. Most people start with one small machine they already own.',
      },
      {
        title: 'Four good starting machines',
        body: 'An old laptop is free and its battery rides out short power cuts. A used ex-office mini PC is cheap, quiet and has an SSD. A Raspberry Pi is tiny and sips power, but wants a USB SSD rather than an SD card for a server. A Mac mini is fast and quiet at idle, and costs the most. Linux on cheap hardware is a perfectly good choice.',
      },
      {
        title: 'It costs a few dollars a month',
        body: 'A small machine left on draws roughly 3 to 15 watts at idle, which is most of the day. Watts times 720 hours, divided by 1000, is kilowatt-hours a month; times your price per kWh is the bill. Even at San Francisco prices that is a few dollars a month.',
      },
      {
        title: 'What it can do for you',
        body: 'The rest of this set covers the everyday jobs: reaching it from anywhere for free with Tailscale, streaming with Plex and Jellyfin, phone photo backup with Immich, file sync with Syncthing, backing up every computer, Home Assistant, watching every device’s health, and letting Claude help run it all.',
      },
    ],
    takeaway: 'Start with the computer you have. One small, quiet machine left on can do most of what you need for a few dollars a month.',
  },
  'homelab-always-on-server': {
    tryIt: 'Pick the operating system and leave every setting on. Then switch one off, pick what happens, and see what breaks.',
    ideas: [
      {
        title: 'Install a server system',
        body: 'On a PC or laptop, even one that came with Windows, install Ubuntu Server or Debian in its place; on a Pi, Raspberry Pi OS Lite, written with Raspberry Pi Imager. They have no desktop, so they use less memory and power. A Mac keeps macOS.',
      },
      {
        title: 'No screen, log in over SSH',
        body: 'Once it’s set up, put it on a shelf by the router and log in from your computer with ssh and its name plus .local: in Terminal on a Mac, a terminal on Linux, or PowerShell on Windows 10 and 11. Turn on the SSH server while installing, and you never need a screen on it again.',
      },
      {
        title: 'Never sleep, and come back on',
        body: 'A desktop system goes to sleep when nobody touches it, and a server that sleeps answers nothing. Turn sleep off, set a laptop to ignore the lid, and set the BIOS or Energy setting that starts it again after a power cut. A Pi does both by itself.',
      },
      {
        title: 'A fixed address and automatic updates',
        body: 'Ask your router to always give it the same address with a DHCP reservation, so bookmarks keep working after the router restarts. Turn on automatic security updates, so it stays patched while you forget about it.',
      },
    ],
    takeaway: 'SSH on, sleep off, start after power loss, a reserved address and automatic updates. Then it can sit on a shelf for years.',
  },
  'tailscale-homelab': {
    tryIt: 'Switch between port forwarding and Tailscale, and pick a connection. See which of your devices get through, and what a stranger on the internet can reach.',
    ideas: [
      {
        title: 'A private network of your own devices',
        body: 'Tailscale joins your phone, laptop and home machines into one private network, called a tailnet, built on WireGuard encryption. Each device gets a name and an address that work wherever it is: at home, on cellular or in a café.',
      },
      {
        title: 'Nothing opened on the router',
        body: 'Port forwarding punches a hole in your router for each service, and the whole internet can knock on it; bots try passwords on open SSH ports all day. With Tailscale the router stays closed: your devices make outgoing connections and find each other.',
      },
      {
        title: 'Free for personal use',
        body: 'The free Personal plan covers up to six people and an unlimited number of their own devices, for non-commercial use (Tailscale’s pricing page, December 2026). Install it on each device and sign in with the same account. MagicDNS, on by default, lets you type a machine’s name instead of its address.',
      },
      {
        title: 'Log in without passwords',
        body: 'On Linux, sudo tailscale set --ssh lets Tailscale handle SSH logins for your own devices. Or make an SSH key once with ssh-keygen and copy it to each machine with ssh-copy-id. Windows 10 and 11 have ssh and ssh-keygen in PowerShell (the OpenSSH Client optional feature) but no ssh-copy-id, so paste the .pub key into ~/.ssh/authorized_keys on the server yourself. To log in to a Mac, turn on Remote Login on it and use a key.',
      },
    ],
    takeaway: 'Install Tailscale on every device, keep the router closed, and reach your homelab by name from anywhere.',
  },
  // Homelab: Plex and Jellyfin, Immich, Syncthing (#0759)
  'plex-and-jellyfin': {
    tryIt: 'Pick a situation and the computer the server runs on, and see how Plex and Jellyfin each handle it, and whether it costs anything. Then pick what’s inside a .mkv and see how to convert it once so it plays everywhere.',
    ideas: [
      {
        title: 'One folder, two servers',
        body: 'Your homelab is any computer at home that works for you: an old laptop, a mini PC, a Raspberry Pi or a Mac mini. Put your movies and shows in one folder on it and point both Plex and Jellyfin at it. Neither copies your files, so running both costs a little memory and processor, not a second library. Name things the way both expect: Movies/Title (Year)/Title (Year).mkv, and Shows/Name (Year)/Season 01/Name (Year) S01E01.mkv. Both servers run as their own user, so make sure that user can read the folder.',
      },
      {
        title: 'What each does best',
        body: 'Plex has polished apps on almost every TV and streaming stick and makes sharing with family easy, but it needs a Plex account, and streaming your own videos from outside your home needs a Plex Pass on the server or a Remote Watch Pass for each viewer (since April 2025; at home it is free). Jellyfin is free and open source, needs no account with any company, keeps everything on your network and puts nothing behind a subscription. Away from home, reach it over Tailscale (see the Tailscale guide in this set) for free. That is why running both makes sense: Plex for the TV and the family, Jellyfin for you, anywhere.',
      },
      {
        title: 'Direct play is easy, converting is hard',
        body: 'When the TV or phone can play the file as it is, the server just sends it, and even a Raspberry Pi does that. When it can’t, the server converts the video on the fly (transcoding). A processor alone struggles; a graphics chip built for it does it easily. Jellyfin uses hardware transcoding for free; in Plex it is a Plex Pass feature. A Pi can’t keep up, so convert files ahead of time into formats your players handle.',
      },
      {
        title: 'What’s inside the .mkv decides',
        body: 'A .mkv is a container, not a video format: whether a TV, phone or browser can play it depends on the video, audio and subtitles inside. The safest target is an .mp4 with H.264 video (MPEG-4 AVC, which plays almost everywhere) and AAC stereo audio. HEVC (H.265, MPEG-H Part 2) makes files about half the size at the same quality, but Chrome, Edge and Firefox play it only on some computers. AV1 is efficient too, but it comes from the Alliance for Open Media, not MPEG. Convert a file once and the server can send it as it is (direct play) instead of converting it every time someone watches.',
      },
      {
        title: 'Remux or re-encode, once',
        body: 'If the video inside is already H.264, a remux copies it into an .mp4 in seconds with no loss of quality; audio such as DTS or TrueHD is converted to AAC on the way. Any other video has to be re-encoded: it takes much longer and loses a little quality, but you only do it once. A .mkv ripped from a Blu-ray is big because it keeps the disc’s video and lossless audio, often tens of gigabytes for a film; a remux keeps that size, while a re-encode usually brings it down to a few gigabytes with little difference you’d notice on a TV, and HEVC roughly halves it again. HandBrake, free for Mac, Windows and Linux (on Linux from Flathub), re-encodes with presets: Fast 1080p30 gives H.264 and AAC in an .mp4. It always re-encodes the video, so for a remux use ffmpeg, a free command-line tool for all three: brew install ffmpeg on a Mac with Homebrew, winget install Gyan.FFmpeg on Windows, or sudo apt install ffmpeg on Debian or Ubuntu. Blu-ray subtitles (PGS) are pictures and can’t go into an .mp4: burn them into the picture, or keep that film as a .mkv. Text subtitles can sit beside the film as Title (Year).en.srt. Plex’s Optimize feature can also make a converted copy on the server.',
      },
    ],
    takeaway: 'Keep one well-named media folder and run both: Plex for the TVs and the family, Jellyfin for free streaming anywhere over Tailscale.',
  },
  'immich-photo-backup': {
    tryIt: 'Set how many photos and videos your household takes each month and the disk you have, and see how many years until it fills.',
    ideas: [
      {
        title: 'Your own photo library',
        body: 'Immich is a self-hosted photo and video library with phone apps for iPhone and Android that back up new photos automatically to a computer you own. It has a timeline, search by what is in a picture, faces grouped by person, shared albums, and partner sharing so a household sees each other’s photos.',
      },
      {
        title: 'Installing it',
        body: 'Immich runs in Docker. Follow its own instructions: download its docker-compose.yml and example.env, set where the photos go (UPLOAD_LOCATION), a database password and your time zone in .env, then docker compose up -d. It wants a 64-bit Linux computer with 6 GB of memory or more (4 GB works with the machine-learning features turned off) and runs on Intel and ARM machines. Keep the database on a local disk, not a network share. Sign in to the web page, then point the phone app at the server.',
      },
      {
        title: 'Backup settings on the phone, and the catch',
        body: 'In the app, pick the albums to back up and turn on backup. By default it uploads only on Wi-Fi; Android can also be limited to while charging, and on iPhone Background App Refresh must be on (Low Power Mode pauses it). Immich is one copy of your photos, not a backup of them: if its disk dies, they are gone, so back up the library too. The backups guide in this set covers a rotation of drives, a fireproof safe, a friend’s homelab and a cloud archive.',
      },
    ],
    takeaway: 'Immich gets your photos off the cloud and onto a disk you own. Then back that disk up.',
  },
  'syncthing-file-sync': {
    tryIt: 'Take computers offline, edit notes.txt on two of them, bring them back, and watch what syncs. Then turn the Raspberry Pi off and try again.',
    ideas: [
      {
        title: 'A folder that stays the same everywhere',
        body: 'Syncthing keeps a folder identical on your computers, sending changes directly between them, encrypted. There is no account, no company server and no fee. Each computer has a long device ID; add each other’s IDs, then share a folder. Install it on your Mac, your Windows PC and the Raspberry Pi you leave on. Its web page is at localhost:8384.',
      },
      {
        title: 'Which computers it runs on',
        body: 'Syncthing’s own downloads page has builds for macOS, Windows and Linux, including the ARM builds a Raspberry Pi needs, and also FreeBSD, OpenBSD, NetBSD and illumos. On Raspberry Pi OS, Debian or Ubuntu, install it with apt; Syncthing also runs its own apt repository at apt.syncthing.net for the newest release.',
      },
      {
        title: 'Why the always-on box helps',
        body: 'Two computers only sync when both are on and can reach each other. A Mac laptop and a Windows PC are rarely on together, so a change waits. An always-on Raspberry Pi or other homelab box in the middle takes every change and hands it on later. Folders can be Send & Receive, Send Only (changes go out, nothing comes in) or Receive Only, useful for a box that only keeps a copy. File versioning keeps old copies in a .stversions folder, but it is off until you turn it on.',
      },
      {
        title: 'Conflicts, and why sync is not a backup',
        body: 'If the same file changes on two devices before they sync, Syncthing keeps the newer one and renames the other to name.sync-conflict-date-time-device.ext on every device, so nothing is lost; open both and merge by hand. But a deletion syncs too: delete a file on one device and it is gone from all of them. Keep a real backup (see the backups guide in this set).',
      },
    ],
    takeaway: 'Put Syncthing on every computer and on an always-on box like a Raspberry Pi, turn on versioning, and still keep a backup.',
  },
  // Homelab: backups, Home Assistant, Grafana, Claude (#0760)
  'homelab-backups': {
    tryIt: 'Choose which copies you keep, from a nightly copy on the homelab to a monthly drive in a safe or at a friend’s, and whether your backups keep older versions. Then pick a disaster and see whether your files make it, and how much you would lose.',
    ideas: [
      {
        title: 'Three copies, two kinds, one away',
        body: 'The 3-2-1 rule: keep three copies of anything you care about (the original and two backups), on at least two kinds of storage, with one copy away from the house. A homelab machine is a good second copy because it is always on and backs everything up overnight; a drive at a friend’s or an encrypted cloud copy is the one that survives a fire or a burglary. Test a restore now and then: a backup you have never restored from is a guess.',
      },
      {
        title: 'Point every computer at it',
        body: 'A Mac backs up with Time Machine to a network folder: on another Mac, turn on File Sharing in System Settings, add a folder, and in its Advanced Options turn on “Share as a Time Machine backup destination”. A Linux box can offer the same thing with Samba and its fruit module (the settings are in the demo). On Windows, File History saves your files to a network location (Control Panel, System and Security, Save backup copies of your files with File History, then Select drive); the newer Windows Backup app saves to OneDrive instead. On a Linux desktop, Déjà Dup makes encrypted, scheduled backups to a network server; on any Linux box, a scheduled restic or borg job sends encrypted, versioned backups over SSH.',
      },
      {
        title: 'Back up the homelab too',
        body: 'The homelab now holds things that exist nowhere else: your photo library, your Home Assistant backups, your synced folders. Copy those off site as well, to an external drive you swap with a friend or to an encrypted cloud copy with restic, so one house fire cannot take the originals and the backups together.',
      },
      {
        title: 'A daily, weekly and monthly rotation',
        body: 'Three drives make a simple schedule. Every night, back up to one that stays connected at home, such as the homelab’s own disk. Once a week, copy to a second drive and unplug it again. Once a month, bring in a third drive, update it and take it back: to a fireproof safe at home or, better, away from home at a friend’s or in a storage unit. A dead disk then costs at most a day of work; ransomware, or a mistake you notice late, is caught by a drive that was unplugged at the time; and a fire or a burglary is survived by the monthly drive away from home, at most a month old. Most fire safes are rated only for paper, and drives fail at much lower temperatures, so pick one rated for data or digital media (UL 125, or ETL’s digital media rating). Time Machine on a Mac takes turns between several drives by itself; on Windows, change File History’s drive under Select drive; on Linux, point Déjà Dup or restic at whichever drive is plugged in. Drives fail, and a separate guide in this set shows how to get a warning first.',
      },
      {
        title: 'Back up to a friend’s homelab',
        body: 'If a friend or relative also runs a homelab, back up to each other and skip the monthly trip with a drive. Each of you keeps a disk for the other’s backups, and a schedule sends them every night. Connect with Tailscale: its node sharing lets your friend share just their backup machine with you, and you reach nothing else on their network. restic or rclone, both free for Mac, Windows and Linux, send the copy over SFTP to an SSH login on that machine, encrypted on your side first, so your friend stores your files but cannot read them. Lose restic’s password, or rclone’s crypt password, and the copy cannot be read, so keep it somewhere other than the computer it protects.',
      },
      {
        title: 'A cloud archive, the last resort',
        body: 'A cloud copy is the copy away from home that needs no drive carried and no friend. restic can send encrypted, versioned backups every night to ordinary cloud storage, such as Amazon S3 or Backblaze B2, and restore from them whenever you need. A cloud archive such as AWS’s S3 Glacier Deep Archive is far cheaper to keep, about $1 per terabyte a month (AWS’s price in December 2026), but slow and costly to get back: a restore takes up to 12 hours, or up to 48 for the cheapest option, and downloading a terabyte costs around $100. You also pay for at least 180 days of anything you put there. So it is the last resort, for the day every other copy is gone. rclone can copy a folder there, encrypted with its crypt option and with the storage class set to DEEP_ARCHIVE; restic’s support for archive storage is still experimental.',
      },
    ],
    takeaway: 'Three copies, two kinds of storage, one away from home, with older versions kept. Rotate drives daily, weekly and monthly, or back up to a friend’s homelab, and keep a cloud archive as the last resort. Then restore something to prove it works.',
  },
  'homelab-home-automation': {
    tryIt: 'Pick a trigger, an optional condition and an action, then step through a simulated evening and see when the automation runs and when the condition stops it.',
    ideas: [
      {
        title: 'The homelab is the foundation',
        body: 'Home automation needs something that is always on, always home and always yours to decide what happens. A cloud app can do some of it, but when the internet or the company’s servers go down, so do your lights and rules, and every sensor reading leaves the house. A homelab machine (a Raspberry Pi, a mini PC, an old laptop) runs the automations locally, so they keep working offline, respond instantly and keep your data at home.',
      },
      {
        title: 'Home Assistant is the clear choice',
        body: 'Home Assistant is free, open source and runs entirely on your own machine. It works with almost every device and brand (thousands of integrations, from smart plugs and lights to TVs, speakers, thermostats and printers) and finds many of them on your network by itself during setup. A huge community writes integrations, answers questions and shares automations. The easy install is Home Assistant OS on a Raspberry Pi 4 or 5 or a small mini PC. If a box already runs other things, the container install works too, but it has no app store (Home Assistant’s name for its add-ons), so a few extras need setting up by hand.',
      },
      {
        title: 'A first automation: trigger, condition, action',
        body: 'Every automation has three parts. The trigger starts it: sunset, someone arriving home, a door opening. A condition is an optional check that must also be true: only after 10 pm, only when nobody is home. The action is what happens: a light turns on, your phone gets a notification. Notifications to your phone and knowing when you arrive home come from the Home Assistant Companion app for iPhone and Android (on Android, turn on Zone Based Tracking in the app’s settings). Build them under Settings, Automations and scenes, without writing code. Back up Home Assistant to another machine, and reach it from away over Tailscale rather than opening your router. Choosing devices that work locally, adding sensors, and using recorded history to decide what to automate each have their own guide.',
      },
    ],
    takeaway: 'An always-on machine at home makes automation local and reliable; Home Assistant is the one to run on it. Every automation is a trigger, an optional condition and an action.',
  },
  'homelab-grafana-health': {
    temps: true,
    tryIt: 'Drag a machine’s disk use or temperature past its threshold, or take it offline, and watch its panel and the alert on your phone change. The values are simulated.',
    ideas: [
      {
        title: 'What to watch',
        body: 'A few numbers tell you whether a machine is healthy: free disk space, temperature, memory, how long it has been up, and whether it answers at all. The ones that actually bite are a disk filling up, a Pi running hot, and a machine that has gone quiet. Watch those first.',
      },
      {
        title: 'Collect it with free tools',
        body: 'Prometheus is a free program that asks every machine for its numbers every 15 seconds and keeps the history. On each Linux box and Pi, install node_exporter, which serves those numbers on port 9100. The machine running Home Assistant OS can report itself through Home Assistant’s System Monitor integration (turn on the sensors you want; they start disabled). Grafana, also free, draws the graphs from both.',
      },
      {
        title: 'One dashboard, a few alerts',
        body: 'Make one dashboard with a row per machine and look at it. Then add alert rules in Grafana for the three things that bite and send them to your phone, for example through Telegram, Pushover or email. Few alerts you trust beat many you learn to ignore.',
      },
    ],
    takeaway: 'Watch disk, temperature and whether each machine answers. Collect with Prometheus and node_exporter, draw it in Grafana, and alert on the few things that bite.',
  },
  'homelab-with-claude': {
    tryIt: 'Pick a question and see the steps Claude would take. Reads run right away; anything that changes a machine waits until you approve it. An illustration, not a recording.',
    ideas: [
      {
        title: 'Ask in plain English',
        body: 'Instead of remembering commands, ask: which machine is lowest on disk space, why did the Pi reboot last night, is everything up to date. Claude reads the logs and numbers, explains what it finds in plain words, and suggests a fix. You learn the commands by watching it work.',
      },
      {
        title: 'Two ways in',
        body: 'Claude Code runs commands on your machines over SSH from your own computer, the way you would. Home Assistant’s Model Context Protocol integration lets Claude read your device states (and, if you allow it, control the devices you expose). Add the integration under Settings, Devices and services, turn on its Read-only option to start, and connect Claude Code to the address Home Assistant shows under Settings, System, AI. Claude Code only connects over HTTPS, so Home Assistant needs an https address first.',
      },
      {
        title: 'It asks before it changes anything',
        body: 'Reading is safe. A restart, an update, a config edit or a deletion should always wait for your yes, and Claude Code asks before it runs a command; keep it that way rather than approving everything in advance. Use a normal user, not root; keep passwords and tokens out of the chat; back up before letting it edit a config file; and start with read-only questions.',
      },
    ],
    takeaway: 'Let Claude read and explain; you approve every change. Start read-only, back up first, and never give it root.',
  },
  // Homelab: local-first devices, sensors, history to automations (#0762)
  'homelab-local-first-devices': {
    tryIt: "Mark each device as cloud only or local. Then cut the internet, or have a maker shut down its servers, and see which devices and automations keep working.",
    ideas: [
      {
        title: "The cloud is someone else’s computer",
        body: "Many smart devices send every button press to their maker’s server and back, even when you are standing next to them. When your internet drops they stop answering, and when the company shuts its servers down for good they can stop forever.",
      },
      {
        title: "Zigbee and Thread: a small radio on your homelab",
        body: "Zigbee and Thread devices talk over their own low-power radio instead of Wi-Fi. Plug a small USB radio into your homelab (for Zigbee it is called a coordinator; for Thread it acts as a border router) and the bulbs, sensors and switches talk to it directly. Battery sensors on these radios last a long time.",
      },
      {
        title: "Matter: one standard across brands",
        body: "Matter is the cross-brand standard many new devices support. It is local by design, works over Wi-Fi or Thread, and one Matter device works with Home Assistant, Apple Home and Google Home alike.",
      },
      {
        title: "Wi-Fi devices with a local way in",
        body: "Some Wi-Fi devices offer a local API, and many plugs and sensors built on ESP chips can run ESPHome, which talks to Home Assistant directly with no cloud at all.",
      },
    ],
    takeaway: "Before you buy, look for Matter, Zigbee, Works with Home Assistant or ESPHome on the box. A device that only works through an app account will one day stop working.",
  },
  'homelab-sensors-at-home': {
    tryIt: "Place each sensor somewhere in the home. See which everyday questions it can answer, and which spots will give you bad readings.",
    ideas: [
      {
        title: "An automation only knows what is measured",
        body: "A rule like “turn on the fan when the bedroom is warm” needs something in the bedroom measuring temperature. Every useful automation starts with a sensor in the right place.",
      },
      {
        title: "The everyday six",
        body: "Temperature and humidity, motion, door and window contacts, water leaks, power use through a smart plug, and light level answer most everyday questions: is anyone home, did I leave a window open, is the laundry done.",
      },
      {
        title: "Placement is half the job",
        body: "A temperature sensor in the sun reads hot when the room is not. A motion sensor facing a window sees the street. A leak sensor belongs on the floor, where water ends up.",
      },
      {
        title: "Battery or plugged in, bought or built",
        body: "Zigbee and Thread sensors run on a small battery for a long time; Wi-Fi sensors usually want power. Or build one with an ESP32 and ESPHome for a few dollars (“From a sensor on your desk to Home Assistant with ESPHome”).",
      },
    ],
    takeaway: "Decide which question you want answered, then put the right sensor where it can actually see the answer.",
  },
  'homelab-history-to-automations': {
    temps: true,
    tryIt: "First pick a sensor and spot the pattern in a week of readings. Then switch the three conditions on and off and step through a day to see when the lights come on.",
    ideas: [
      {
        title: "Your homelab keeps a diary",
        body: "Because it is always on, your homelab records every reading and every change: when the washer stopped, when the hallway got busy, when you left home. Home Assistant shows this as history, and Grafana can chart months of it.",
      },
      {
        title: "Watch first, then write the rule",
        body: "Look at a week before you automate anything. The hallway gets busy at 7 am on weekdays; the washer drops to almost nothing when it finishes; the bedroom passes {temp:26} most afternoons. A pattern you have seen is a rule worth writing.",
      },
      {
        title: "One data point makes a crude rule",
        body: "“Turn the lights on when I get home” also fires at lunchtime and after a walk to the mailbox. “Turn the lights on at sunset” lights an empty house.",
      },
      {
        title: "The intersection makes a useful one",
        body: "Arriving home, and away more than 30 minutes, and after sunset: together they turn the lights on at exactly the right moment. The 30 minutes only works because your homelab remembered when you left. Each extra data point you collect makes rules like this possible.",
      },
    ],
    takeaway: "Watch a week of history, write the pattern as “when this happens, and that is true, do this”, and start with one small automation.",
  },
  // Homelab: drive health (#0769)
  'homelab-drive-health': {
    tryIt: "Pick a kind of drive and set its readings, or load an example. See whether it is healthy, worth watching or due for replacing, what smartctl would show, and when the warning reaches your phone.",
    ideas: [
      {
        title: "Every drive wears out, and most say so first",
        body: "Hard drives wear mechanically and SSDs wear a little with every write, so every drive fails one day. Most report trouble first through SMART, the self-check built into the drive. Backblaze, which publishes data on its own fleet, found that 76.7% of its failed drives had first shown at least one of five warning signs, against 4.2% of drives still working. The other 23.3% failed with none of those signs, which is why a warning never replaces a backup.",
      },
      {
        title: "What a drive reports",
        body: "A hard drive or SATA SSD keeps numbered SMART attributes. Watch three: 5, reallocated sectors (bad spots already swapped for spares); 197, pending sectors it could not read; and 198, sectors it could not recover. An NVMe SSD keeps a health log instead: Percentage Used (its wear, which can pass 100 without the drive failing), Available Spare, Media and Data Integrity Errors, and a Critical Warning. Many USB cases do not pass any of this through, and the SD card in a Raspberry Pi reports almost nothing.",
      },
      {
        title: "Check a drive by hand",
        body: "Install the free smartmontools: on Raspberry Pi OS, Debian or Ubuntu with sudo apt install smartmontools; on a Mac with Homebrew, brew install smartmontools; on Windows with winget install smartmontools.smartmontools, or the installer on smartmontools’ GitHub releases page. Then run sudo smartctl -a /dev/sda on Linux (an NVMe SSD is /dev/nvme0), sudo smartctl -a disk0 on a Mac, or smartctl -a /dev/sda in PowerShell run as administrator on Windows; smartctl --scan lists the names. Each system also has a built-in view: GNOME Disks on Linux (SMART Data & Self-Tests), Disk Utility on a Mac (diskutil info disk0 prints SMART Status, a pass or fail only), and on Windows, Settings, System, Storage, Advanced storage settings, Disks & volumes, Properties, which shows Drive health for NVMe SSDs only.",
      },
      {
        title: "Get the warning in Home Assistant",
        body: "Home Assistant’s System Monitor shows disk space, not drive health, and its Glances integration has no SMART sensors either. Add Scrutiny: a free dashboard that runs in Docker on a Linux homelab, reads every drive with smartctl once a night, and flags a failing one using failure rates from real drives, not only the maker’s own thresholds. A Mac or Windows PC can report to it too, with Scrutiny’s collector for macOS or Windows and smartmontools installed. Then make a Home Assistant automation with a Webhook trigger and a notify action for the Companion app for iPhone and Android, and give Scrutiny the webhook’s address as its notification URL; the settings are in the demo. If your files live on a Synology NAS, its Home Assistant integration already has sensors for each drive’s bad sectors and remaining life.",
      },
      {
        title: "When the warning comes",
        body: "Don’t wait. Check that your latest backup finished and that a file restores from it, then replace the drive and restore onto the new one. If a drive is only worth watching, look again in a week: a count that stays put is fine, and one that climbs belongs to a drive on its way out. The backups guide in this set covers where the copies go.",
      },
    ],
    takeaway: "Check your drives with smartctl, let Scrutiny read them every night and Home Assistant warn your phone, and when it does, check the backup and replace the drive.",
  },
  // Sensors: IR receiver, ESPHome to Home Assistant (#0775)
  'sensors-ir-receiver': {
    tryIt: "Pick a remote and press its buttons. See the flashes it sends, what the receiver’s pin does and what the Serial Monitor prints. Then change the receiver’s frequency and the distance until the code stops coming through.",
    ideas: [
      {
        title: "Flashes you can’t see",
        body: "A remote has an infrared LED at its tip. Each button sends a short burst pattern: the LED flickers on and off 38,000 times a second (38 kHz) for a moment, pauses, flickers again, and the lengths of the bursts and pauses spell out a code. Your eyes can’t see infrared, but a phone camera can: most Android cameras show the tip flashing purple-white, and on an iPhone use the front camera, because the back ones filter most infrared.",
      },
      {
        title: "The receiver does the hard part",
        body: "A VS1838B or TSOP38238 receiver holds a light sensor, an amplifier and a filter tuned to 38 kHz, so it ignores sunlight and lamps and answers only to the flicker. Its OUT pin sits HIGH and drops LOW for as long as a burst lasts. Facing the dome, its legs are OUT, GND and VCC; on a small module board they are usually marked S, + and −. Both run on 3.3 V, so power it from the 3V3 pin and OUT can never go above 3.3 V. Wire OUT to GPIO 4, a pin with no other job (“Which ESP32-C3 pins are safe to use?”).",
      },
      {
        title: "IRremote turns the pulses into a code",
        body: "Add the library in platformio.ini with lib_deps = arduino-irremote/IRremote@^4.7.1 (“Your first PlatformIO project for the ESP32-C3” covers the rest of the file). The ^ keeps you on version 4; version 5, still in development, changes how the receiver starts. The sketch in the demo prints the protocol, address and command of every press. PlatformIO’s Serial Monitor shows it the same way on Mac, Windows and Linux; if it stays blank, see “Where did my Serial output go?”.",
      },
      {
        title: "Why some presses say UNKNOWN",
        body: "UNKNOWN means the pulses arrived but matched no protocol the library knows. Usually part of the frame was lost: the remote is too far away, it flashes at 36 or 40 kHz so a 38 kHz receiver hears it only up close (one at 56 kHz not at all), or sunlight or a noisy supply broke up the start of the frame. Move closer, use a receiver for the remote’s frequency, or add the datasheet’s 100 Ω in series with the receiver’s VCC and a 0.1 µF capacitor from VCC to GND beside it. An air conditioner’s remote sends its whole state, over 100 bits, on every press; IRremote reports it as PulseDistance instead of a name, and on an ESP32 its buffer is already big enough.",
      },
      {
        title: "Make a button do something",
        body: "Compare the protocol, address and command together, not the raw data, and skip presses flagged as a repeat: holding a button sends repeat codes, and without that check one press would toggle many times. The demo’s sketch toggles the SuperMini’s blue LED on GPIO 8, which lights when the pin is LOW, each time you press 1 on the small kit remote. Swap in your own button’s numbers from the Serial Monitor, and call IrReceiver.resume() after every code or nothing more arrives. Sending codes back out is a separate project; with WiFi on, send with the ESP32’s RMT hardware, not IRremote’s sender.",
      },
    ],
    takeaway: "A 38 kHz receiver on 3V3 with OUT on GPIO 4, IRremote 4 to print each button’s protocol, address and command, and all three matched to act on a press.",
  },
  'sensors-esphome-home-assistant': {
    tryIt: "Pick a sensor and read the YAML that describes it and the entity Home Assistant makes from it. Open the door or press the button, flip inverted and see the state go backwards, or change the I²C address until the sensor answers.",
    ideas: [
      {
        title: "Describe the board instead of programming it",
        body: "ESPHome builds the firmware for you from a short YAML file: which chip, your WiFi, and which sensor is on which pin. The same ESP32-C3 SuperMini works, with no sketch to write. For the SuperMini the chip line is esp32: variant: esp32c3, and the sensors in this set each need only a few more lines, shown in the demo.",
      },
      {
        title: "Install the Device Builder",
        body: "ESPHome Device Builder is the page where you create, edit and install devices. If you run Home Assistant OS, go to Settings, Apps, Install App, find ESPHome Device Builder, then Install, Start and Open Web UI. Otherwise install the desktop app for Mac, Windows or Linux from esphome.io; on Linux, add yourself to the dialout group (sudo usermod -a -G dialout $USER, then log out and in) so the USB port shows up. If you prefer the command line on any of the three, pip install esphome needs Python 3.12 or newer, esphome wizard desk-sensor.yaml writes a starting file, and esphome run desk-sensor.yaml builds and installs it.",
      },
      {
        title: "The first install goes over USB",
        body: "Create device, New Device Setup, choose the ESP32-C3 and enter your WiFi; the wizard writes the YAML with an encryption key. Add the sensor lines from the demo and Save, then Install with the SuperMini plugged into the computer you’re using. The browser flashes it over USB, which works in Chrome or Edge on Mac, Windows and Linux but not in Safari or Firefox. If the page isn’t on https, it hands the firmware to web.esphome.io, which flashes it from the same browser without sending it anywhere. No port listed? Try a cable that carries data, then “The BOOT and RESET buttons on the ESP32-C3”.",
      },
      {
        title: "After that, over WiFi",
        body: "Every later Install goes over the network, because the YAML’s ota: line keeps the board listening for updates (“Updating your ESP32 over WiFi” explains how an update lands safely). The Device Builder’s Logs view shows each reading as it arrives, a quick check that the sensor works before you look in Home Assistant. With I²C sensors, ESPHome also scans the bus at startup and logs every address it finds, as the scanner in “I²C in two wires: addresses, pull-ups and finding what’s connected” does.",
      },
      {
        title: "Home Assistant finds it",
        body: "Once the board is on your WiFi, Home Assistant shows it as discovered under Settings, Devices & services; it can take a few minutes. Add it, and paste the key from the YAML’s api: section if asked. Each sensor becomes an entity, like binary_sensor.desk_sensor_front_door, and it shows in the Home Assistant app on iPhone and Android too. If it never appears, your network may block discovery: Add Integration, ESPHome, and type desk-sensor.local or the board’s IP address. Building automations with it is the job of “Your homelab is the foundation for home automation”, and choosing what to measure and where is in “Sensors are your automations’ eyes: what to measure at home”.",
      },
    ],
    takeaway: "Describe the SuperMini and its sensor in YAML, install once by USB from Chrome or Edge, then over WiFi, and Home Assistant adds each sensor as an entity on its own.",
  },
  // Sensors: pull-ups, debouncing, I²C, level shifting (#0777)
  'sensors-pull-up-resistors': {
    tryIt: "Pick a resistor and how the button is wired, then press and release it and read the pin 20 times. See which setups give a clean HIGH and LOW, and which flicker.",
    ideas: [
      {
        title: "A pin with nothing on it floats",
        body: "An input pin draws almost no current, so with nothing holding it at 3.3 V or at ground, the wire acts like a tiny antenna. Your hand, a nearby wire or the board’s own WiFi tips it either way, and digitalRead() returns HIGH or LOW at random. A button alone connects the pin only while it is pressed; the rest of the time the pin floats.",
      },
      {
        title: "A resistor gives it a resting level",
        body: "A pull-up resistor connects the pin to 3.3 V, so it reads HIGH until something pulls it down; a pull-down connects it to ground, so it reads LOW until something lifts it. The resistor is large, often 10 kΩ, so a button easily overpowers it and only a tiny current flows: 3.3 V ÷ 10 kΩ is 0.33 mA (“Ohm’s law, series and parallel” has the sum).",
      },
      {
        title: "INPUT_PULLUP: the resistor is already inside",
        body: "Every GPIO on the ESP32-C3 has a pull-up and a pull-down built in, about 45 kΩ each. pinMode(4, INPUT_PULLUP) turns on the pull-up and INPUT_PULLDOWN the pull-down, so a button from GPIO 4 to GND needs no resistor at all. The board’s own BOOT button works this way on GPIO 9.",
      },
      {
        title: "Pressed reads LOW, and that’s normal",
        body: "With a pull-up and a button to ground, released reads HIGH and pressed reads LOW, so “pressed” is digitalRead(4) == LOW. It feels backwards, but it is the usual way: no wire to 3.3 V, and a wire that comes loose reads as “not pressed”. The sketch in the demo prints it; PlatformIO’s Serial Monitor shows it the same way on Mac, Windows and Linux, and “Where did my Serial output go?” helps if it stays blank.",
      },
      {
        title: "When an external resistor is better",
        body: "45 kΩ is weak. For a long wire to a door switch (“Is the door open? Reed switches and magnets”) or a button across the room, add a 10 kΩ pull-up to 3.3 V, which holds the pin more firmly against noise. I²C needs stronger pull-ups too, usually 4.7 kΩ, which most breakout boards already carry (“I²C in two wires: addresses, pull-ups and finding what’s connected”). Keep pull-downs and buttons to ground off GPIO 2, 8 and 9, which the chip reads at reset (“The pins that can stop your ESP32-C3 from booting”).",
      },
    ],
    takeaway: "Never leave an input floating: use INPUT_PULLUP with the button to ground, and read LOW as pressed.",
  },
  'sensors-debounce-button': {
    tryIt: "Pick a button and press it once. See the bounce up close, and how many presses a plain counter and a debounced one count. Then drag the debounce time and try a quick double press.",
    ideas: [
      {
        title: "Contacts bounce",
        body: "A button is two pieces of metal pressed together. When they meet they bounce apart and back several times within a few milliseconds before they settle, and again when you let go. loop() runs thousands of times a second, so it sees every bounce as a new press.",
      },
      {
        title: "Believe it once it stays put",
        body: "Debouncing means accepting a new level only after it has held for a while, usually 20 to 50 ms. Note when the reading last changed with millis(); once it has stayed the same for the debounce time and differs from the level you last accepted, accept it, and count a press when it goes LOW. The sketch is in the demo, with the button on GPIO 4 and INPUT_PULLUP (“Why an unconnected pin reads random values: pull-up and pull-down resistors” explains why pressed reads LOW).",
      },
      {
        title: "Subtract, and don’t overdo it",
        body: "Write millis() - lastChange >= DEBOUNCE_MS, never a comparison with a time in the future; “Why delay() makes your project ignore you” explains why only the subtraction survives millis() rolling over. A debounce time longer than a quick tap throws the tap away. 30 ms covers the bounce of most buttons and misses no real press.",
      },
      {
        title: "Or smooth it with a capacitor",
        body: "A 100 nF capacitor across the button slows the pin’s change, so short bounces never reach it; with a 10 kΩ pull-up it smooths out about 1 ms. “How a capacitor charges through a resistor” shows how the two set that time. Most projects debounce in code instead, because it costs nothing.",
      },
    ],
    takeaway: "Accept a new button level only after it has held for about 30 ms, timed with millis() - lastChange, not delay().",
  },
  'sensors-i2c-basics': {
    tryIt: "Add and remove boards on the bus, then read the scanner’s output. Add a second temperature sensor to cause a clash, and fix it with its address jumper.",
    ideas: [
      {
        title: "Two wires, shared by everyone",
        body: "I²C uses SDA for data and SCL for the clock, plus 3.3 V and ground. Every board connects to the same four wires. The ESP32-C3 starts each conversation by sending an address, and only the board with that address answers.",
      },
      {
        title: "Each chip has its address",
        body: "The address is set by the chip’s maker, often with a jumper or pin that picks a second one: a BME280 is 0x76 or 0x77, an SHT31 0x44 or 0x45, a BH1750 light sensor 0x23 or 0x5C, and a small SSD1306 OLED screen 0x3C or 0x3D. The board’s listing or the chip’s datasheet says which. Two boards of the same kind need different addresses. “Temperature and humidity: DHT22, SHT31 or BME280?” and “How much light? A photoresistor or a BH1750” cover the sensors themselves.",
      },
      {
        title: "The bus needs pull-ups",
        body: "Boards only ever pull SDA and SCL low; a resistor to 3.3 V on each line pulls them back up. The ESP32-C3’s internal pull-ups are too weak for this, so use about 4.7 kΩ. Most breakout boards already have them, so you rarely add any. With many boards, their pull-ups add up in parallel and get too strong; then remove some (most boards have a jumper or pads for it).",
      },
      {
        title: "Pick the pins, then scan",
        body: "The ESP32-C3 can put I²C on almost any pin. The Arduino default for this chip is GPIO 8 and 9, both read at reset, and 8 also drives the SuperMini’s LED, so choose your own with Wire.begin(5, 6): SDA on 5, SCL on 6. Then run the scanner sketch in the demo. It tries every address and prints the ones that answer, in PlatformIO’s Serial Monitor on Mac, Windows or Linux.",
      },
      {
        title: "When two boards share an address",
        body: "Both answer at once, so the scanner lists one address for two boards and their readings come out garbled. Move one: on most BME280 breakouts a solder jumper ties SDO high and gives 0x77. If a chip has no second address, an I²C multiplexer such as the TCA9548A gives each one its own bus.",
      },
    ],
    takeaway: "SDA and SCL with pull-ups, Wire.begin(5, 6) on the SuperMini, one address per board, and run the scanner first.",
  },
  'sensors-level-shifting': {
    tryIt: "Pick a sensor, or set its supply and its kind of output yourself. See what voltage reaches the pin, and whether to wire it straight in, add two resistors or use a level shifter.",
    ideas: [
      {
        title: "3.3 V is the limit",
        body: "The ESP32-C3 runs at 3.3 V and its pins are not 5 V tolerant: Espressif’s datasheet allows only a little over 3.3 V on a GPIO. A sensor powered from the SuperMini’s 5V pin that drives its output to 5 V can damage the pin, sometimes slowly, so it seems fine at first.",
      },
      {
        title: "Many 5 V sensors are safe anyway",
        body: "Check what the output does, not what the label says. Many modules also run on 3.3 V, so power them from the 3V3 pin. Some have their own regulator and send 3.3 V even on 5 V, like the HC-SR501 motion sensor (“A PIR motion sensor: what it sees, and why it keeps triggering”). And an open-drain output only ever pulls low: give it a pull-up to 3.3 V, or use INPUT_PULLUP, and it can never send more.",
      },
      {
        title: "One way in: two resistors",
        body: "A 5 V signal coming into the board, like the echo pin of an HC-SR04 distance sensor, comes down through a voltage divider: 10 kΩ from the sensor to the pin and 20 kΩ from the pin to ground give 3.3 V. “Reading analog voltages on the ESP32-C3” explains the divider. It only works in one direction, and it is too slow for fast signals.",
      },
      {
        title: "Both ways: a MOSFET level shifter",
        body: "I²C sends data both ways on the same wire, so a divider won’t do. A bidirectional level shifter board with small MOSFETs (often BSS138) has a low side, LV, for 3.3 V and a high side, HV, for 5 V. Connect both supplies and both grounds, and run SDA and SCL through two of its channels. Going the other way, a 3.3 V signal into a 5 V part works only if the part reads 3.3 V as HIGH: look up its input high voltage, VIH, in the datasheet. One that needs 0.7 × 5 V, which is 3.5 V, needs the shifter.",
      },
      {
        title: "Measure before you connect",
        body: "Not sure? Power the sensor without connecting its output to the board, and measure the output with a multimeter (“Measuring voltage with a multimeter”). More than 3.3 V means a divider or a shifter.",
      },
    ],
    takeaway: "Measure the sensor’s output first: 3.3 V or less goes straight in, a one-way 5 V signal gets two resistors, and I²C at 5 V gets a MOSFET level shifter.",
  },
  // Sensors: temperature, motion, doors and light (#0774)
  'sensors-temperature-humidity': {
    tryIt: 'Pick a sensor and see how it wires up and how close its readings are. Then move it right next to the board and watch it read warm and dry.',
    ideas: [
      {
        title: 'Three sensors, three jobs',
        body: 'The DHT22 measures temperature and humidity and costs the least. The SHT31 measures the same two, more closely. The BME280 adds air pressure, which a weather station wants. All three run from the ESP32-C3’s 3.3 V.',
      },
      {
        title: 'How close is close',
        body: 'Temperature is within about 0.5 degrees C (0.9 degrees F) on the DHT22, about 0.2 (0.4 F) on the SHT31 and about 1 (1.8 F) on the BME280, which does better near room temperature. Humidity is within about 2 percent on the DHT22 and SHT31 and 3 on the BME280. These are the makers’ typical figures: two sensors side by side still disagree a little.',
      },
      {
        title: 'One wire or two',
        body: 'The DHT22 talks over one data wire with its own timing, and gives a new reading at most every 2 seconds. The SHT31 and BME280 use I²C: two wires, SDA and SCL, shared with other sensors, each sensor at its own address. “I²C in two wires: addresses, pull-ups and finding what’s connected” covers the bus, its pull-ups and finding an address.',
      },
      {
        title: 'Why it reads warm',
        body: 'The ESP32-C3 warms up as it runs, more with WiFi on, and a sensor on the same breadboard measures the board instead of the room. Warmer air also makes the humidity read low. Put the sensor on wires a hand’s width away, outside any box, and read it once a minute rather than nonstop, because each reading warms the sensor a little too.',
      },
      {
        title: 'A BME280 that isn’t one',
        body: 'Boards sold as BME280 are sometimes a BMP280, which looks the same and has no humidity sensor. If the library can’t find a BME280 at the address an I²C scan shows, that is the likely reason.',
      },
    ],
    takeaway: 'SHT31 for the closest temperature and humidity, BME280 if you want pressure too, and keep any of them away from the board.',
    temps: true,
  },
  'sensors-pir-motion': {
    tryIt: 'Set the two knobs and the jumper, then send a person or a cat through the room, or switch on the heater. Watch when the output goes high.',
    ideas: [
      {
        title: 'It sees warmth move, not motion',
        body: 'Behind the white dome, which is a lens, a PIR sensor has two halves that each see slices of the room. A warm body crossing from one slice to the next makes the halves disagree, and that is a trigger. Walking across its view triggers it best, walking straight at it much less, and a warm thing that keeps still not at all.',
      },
      {
        title: 'Two knobs and a jumper',
        body: 'On the HC-SR501 one knob sets the range, about 3 to 7 meters; on most boards clockwise gives more. The other sets how long the output stays high after a trigger, from about 5 seconds to about 5 minutes. The jumper picks single trigger (L), where the output drops when the time is up even if you are still moving, or repeat trigger (H), where every movement starts the time again. After the output drops it ignores everything for a few seconds.',
      },
      {
        title: 'Give it a minute',
        body: 'For about a minute after power-on it settles to the room and can trigger by itself. Ignore it for that first minute in your code, and keep it powered: switching it off to save power means waiting again.',
      },
      {
        title: 'Why it keeps triggering',
        body: 'A heater switching on, sun moving across the floor, a warm air vent and a pet are all warmth that moves. Point it away from windows and vents, turn the range down, or mount it high and aim it down so the floor where a cat walks is out of view.',
      },
      {
        title: 'Safe on a 3.3 V pin',
        body: 'The HC-SR501 wants 4.5 to 20 V, so power it from the SuperMini’s 5V pin, but its output is 3.3 V, safe to wire straight to a GPIO. Some other motion modules output 5 V: measure the output with a multimeter first, and if it is 5 V, “5 V sensors on a 3.3 V board: when you need a level shifter” shows what to do.',
      },
    ],
    takeaway: 'Aim it across the path, away from heaters and windows, and give it a minute after power-on.',
  },
  'sensors-reed-switch': {
    tryIt: 'Slide the door open and shut and watch the gap, the switch and what the pin reads. Then try the other kind of switch, and cut the wire.',
    ideas: [
      {
        title: 'Two strips and a magnet',
        body: 'A reed switch is two thin iron strips sealed in a glass tube. A magnet nearby makes them magnets too, and they snap together; take it away and they spring apart. Nothing rubs, so it lasts a long time. The glass is fragile: bend the legs with pliers, holding them away from the glass.',
      },
      {
        title: 'Normally open or normally closed',
        body: '“Normally” means with no magnet near. A normally open switch closes when the magnet comes close; a normally closed one opens. Door sensors sold for alarms are often labelled with the door shut, magnet beside them, so an alarm contact marked “NC” can be the same switch as a bare one marked normally open. Check with the demo’s logic, or a multimeter.',
      },
      {
        title: 'Wire it with INPUT_PULLUP',
        body: 'Connect one leg to a GPIO and the other to GND, and set the pin to INPUT_PULLUP. The pull-up holds the pin HIGH while the switch is open, and the closed switch pulls it LOW. With a normally open switch, LOW means the door is shut. “Why an unconnected pin reads random values: pull-up and pull-down resistors” explains why the pin needs one. Use GPIO 10, or 4 to 7: a switch holding GPIO 9 low at reset starts the board in download mode instead of your program.',
      },
      {
        title: 'Mind the gap',
        body: 'A small reed switch and magnet work up to about a centimeter apart; a door sensor’s bigger magnet reaches a little further. Mount the switch on the frame and the magnet on the door, lined up, with the gap when shut well inside that reach, so a door that sags still reads shut. Near the limit the switch flickers as the door rattles; “One press, not five: debouncing a button” shows how code ignores that.',
      },
      {
        title: 'Why alarms want the switch closed when the door is shut',
        body: 'Then a cut or loose wire reads HIGH, the same as an open door, so you notice. Wire it the other way round and a cut wire looks like a door that is always shut. The door sensors you can buy work the same way inside, with a radio added; “Sensors are your automations’ eyes: what to measure at home” covers where they go.',
      },
    ],
    takeaway: 'Switch on the frame, magnet on the door, INPUT_PULLUP, and LOW means shut.',
  },
  'sensors-light-level': {
    tryIt: 'Drag the light from night to full sun. Compare the photoresistor’s voltage with the BH1750’s lux, then try another fixed resistor.',
    ideas: [
      {
        title: 'A resistor that light turns down',
        body: 'A photoresistor’s resistance falls as the light rises: over a megaohm in the dark, around 10 kΩ in a dim room, a few hundred ohms in daylight. In a voltage divider with a fixed resistor, the middle point rises with the light, and analogReadMilliVolts() reads it. “Reading analog voltages on the ESP32-C3” covers the divider and the ADC; this one only picks the resistor.',
      },
      {
        title: 'The fixed resistor sets what it can tell apart',
        body: 'With 10 kΩ the voltage swings most between night and a dim room, and a lit living room already reads the same as sunlight, because the ADC stops tracking above about 2.5 V. With 1 kΩ it can tell an office from daylight but sees dusk as dark. With 100 kΩ it tells moonlight from a dark room and little else.',
      },
      {
        title: 'Good for dark or light, not for lux',
        body: 'Photoresistors vary from one to the next and drift with temperature, so the same light gives different numbers on two of them. That is fine for “turn the porch light on at dusk”: pick the threshold by testing in place.',
      },
      {
        title: 'A BH1750 reports lux',
        body: 'The BH1750 sees light about the way your eye does and reports lux over I²C, from 1 up to about 54,600 at its default setting, within about 20 percent. Direct sun is brighter than that, so there it reads its maximum. Its address is 0x23, or 0x5C with the ADDR pin high; “I²C in two wires: addresses, pull-ups and finding what’s connected” covers the bus.',
      },
      {
        title: 'Which one',
        body: 'Want to know whether it is dark? A photoresistor and a 10 kΩ resistor. Want to log daylight, compare rooms, or dim a lamp to a level? A BH1750.',
      },
    ],
    takeaway: 'A photoresistor for dark or light, a BH1750 for lux.',
  },
};

export const TOPICS: Topic[] = TOPIC_GUIDES.map((m) => {
  const body = TOPIC_BODIES[m.slug];
  if (!body) throw new Error(`topics: no body for catalog topic ${m.slug}`);
  return { ...m, ...body };
});

export function topicBySlug(slug: string): Topic | undefined {
  return TOPICS.find((t) => t.slug === slug);
}
