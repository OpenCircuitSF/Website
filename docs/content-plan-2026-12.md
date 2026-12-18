# New content plan: December 2026 – January 2027

Three new kinds of content to sit beside the guides, built and published over the six weeks from Dec 14 to Jan 24.

| Kind | Page | What it is | Why |
|---|---|---|---|
| Tutorial | `/tutorials` | A hands-on build from loose parts to something working, in order, with a photo of each step | Gets beginners started; doubles as the workshop handout |
| History | `/history` | A short story: a board, a person or a protocol, who made it and why | Easy to read and reply to; replies have been our best engagement |
| Project | `/projects` | A finished build: parts and cost, real photos, steps, code | Shows what people can make; built at Hack Night, so it gives each one a theme |

Guides stay as they are: one idea, one interactive demo. The new pages link to guides for the "why" rather than explaining it again, and every page ends with the mailing-list signup, as guides do now.

## What we learned that this plan responds to

- Hack Night had about 2 visitors in total, for short tours, despite 30–60 clicks per event. Clicks aren't attendance.
- Most people who reply online are not in San Francisco. Online posts build a following and signups; local turnout needs a reason to come and local channels.
- Posts that ask a question or tell a story get replies (LoRa mesh, the Jeff Geerling quote, capacitors). Plain "event on Monday" posts get the fewest clicks.
- The mailing list added 1 subscriber in December so far, from about 1,400 clicks.

## Tutorials: the starter series

Each builds on the one before. Hardware: a breadboard, LEDs, resistors, a push button and the ESP32-C3 SuperMini used at the workshops.

| # | Tutorial | Needs code | Links to guides |
|---|---|---|---|
| T1 | Light an LED on a breadboard | No | `led-basics`, `led-resistor-calculator` |
| T2 | Add a button that turns the LED on | No | `led-basics` |
| T3 | Blink the LED from an ESP32-C3 | Yes | `platformio-first-project`, `esp32-c3-reserved-pins` |
| T4 | Read the button with the ESP32-C3 | Yes | `sensors-pull-up-resistors`, `sensors-debounce-button` |
| T5 | Print what the button does to the serial monitor | Yes | `baud-rate`, `esp32-c3-serial-output` |

Each tutorial: parts list, 5–10 numbered steps each with one photo, a "check it works" step, a "what went wrong" section, and links on to the next tutorial and the related guides.

## History: the first six pages

| # | Page | The story |
|---|---|---|
| H1 | Arduino | Built at a design school in Ivrea, Italy, in 2005 so students who weren't engineers could make things |
| H2 | Raspberry Pi | Cambridge, 2012: a cheap computer to get kids programming again |
| H3 | ESP32 | Espressif, Shanghai: cheap Wi-Fi chips hobbyists adopted before the company expected them to |
| H4 | I²C | Philips, early 1980s: two wires so chips inside a TV could talk to each other |
| H5 | USB | Intel and partners, 1996: one plug to replace a drawer of different cables |
| H6 | A person: Limor Fried | Founded Adafruit, making parts and tutorials for hobbyists |

Later candidates: RS-232 and UART, SPI, 1-Wire, CAN, JTAG; Volta, Ohm, Faraday; the Bell Labs transistor; Kilby and Noyce; Eben Upton, Massimo Banzi, Paul Stoffregen, bunnie Huang.

Each page: 400–700 words, one picture, a timeline of three to five dates, "why it matters to you today", and links to the guides, tutorials and projects that use it. Facts about real people are checked against two sources before publishing.

## Projects: the first two

| # | Project | Built at | Notes |
|---|---|---|---|
| P1 | LoRa mesh node | Hack Night, Jan 11 (theme night) | Uses the LoRa hardware we already have. The mesh post drew the most replies; Bay Area MeshCore and Meshtastic groups are a natural partner. |
| P2 | Lighting up the shop | December, alongside the video plan | The LED strips going up in the space, with the photos already being taken for the short videos |

## Week by week

| Week of | Events | Build (site) | Write | Post |
|---|---|---|---|---|
| Dec 14 | Programming LEDs and Hack Night, Dec 14 | File issues; build the `/tutorials` page type | Draft T1, T2; draft H1 | Existing schedule |
| Dec 21 | Tours and ornament decorating | Build `/history` | Photograph T1–T3; publish T1, T2; draft H2 | Tue: H1 Arduino. Thu: T1 |
| Dec 28 | — | Build `/projects` | Publish T3; draft H3, H4 | Tue: H2 Raspberry Pi. Thu: T2. Announce Jan 11 as LoRa mesh night |
| Jan 4 | — | — | Publish T4; draft H5; P2 write-up | Tue: H3 ESP32. Thu: T3. Hack Night outreach with the theme |
| Jan 11 | Hack Night: LoRa mesh night | — | Photograph the P1 build; publish T5 | Tue: H4 I²C. Thu: T4. Fri: P2 Lighting up the shop |
| Jan 18 | Programming LEDs, Jan 18 (handout: T1–T5) | — | Publish P1; draft H6 | Tue: H5 USB. Thu: T5. Fri: P1 LoRa mesh node |

The January newsletter introduces the three new sections and carries the share prompt from `#0779`.

## Posting

- History on Tuesdays and tutorials on Thursdays, 9:00 AM Pacific, on Bluesky and Mastodon, as standalone posts in the `posts-YYYY-MM` campaign. Guide posts continue as scheduled.
- History posts end with a question to invite replies ("What was the first board you programmed?").
- Hashtags per `docs/social-posts.md`: `#electronics` plus one of `#esp32`, `#raspberrypi` or `#sanfrancisco`.
- Project and tutorial posts lead with a photo.

## Photos

- One photo per step for tutorials, taken from above on a plain surface, with good light.
- Hack Night: the room, hands on the build, the finished thing. Ask before photographing anyone's face.
- Every published photo gets alt text.

## Measuring it

- **Attendance at every event:** a headcount, plus "how did you hear about us?" on the night. This is the number that matters.
- **Mailing list:** new subscribers per week, and how they signed up.
- **Posts:** clicks and replies for history and tutorial posts against guides. Check how many clicks are bots before comparing.
- Review on Jan 19, the day after Programming LEDs, and decide what to keep doing.

## Assumptions

- Tutorials use the ESP32-C3 SuperMini, the workshop board.
- Brennan takes the build photos. Claude drafts tutorial and history text for review, and builds the page types through the issue pipeline.
- Jan 11 Hack Night becomes LoRa mesh night. If the hardware isn't ready, swap in "fix-it night: bring something broken".
