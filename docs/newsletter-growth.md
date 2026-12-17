# Growing the newsletter

Notes from a planning discussion on 2026-12-16: why people should join the
mailing list, what the numbers said that day, and the posts planned to grow it.
Post copy follows [`social-posts.md`](social-posts.md).

## Why join: topic picks shape the workshops

The reason to join is not "get our emails". When someone joins the newsletter
they **pick the topics they care about** on the signup form (and can change
them later in the preference center). Those picks are the clearest signal of
what to teach next: each new subscriber's topics feed into which workshops get
planned. Readers do not vote after an issue goes out; the choice happens when
they join.

So the pitch in every post is the same: join, pick your topics, and your picks
help decide our next events. Several new subscribers in a month is enough to
see which topics they chose and let that steer the next workshops.

## The topics

The signup form's topics, as `list_interests` returned them on 2026-12-16 (all
active), with active subscribers per topic that day:

| Topic | Slug | Subscribers |
|---|---|---|
| Microcontrollers (ESP32, Arduino, RP2040) | `microcontrollers` | 11 |
| Absolute Beginner Sessions | `beginner` | 9 |
| Homelab & Self-Hosting | `homelab` | 8 |
| Sensors & IoT | `sensors-iot` | 8 |
| Soldering & Assembly | `soldering` | 7 |
| Home Automation | `home-automation` | 7 |
| PCB Design & Fabrication | `pcb-design` | 7 |
| Robotics & Motion | `robotics` | 6 |
| Radio & RF | `radio-rf` | 6 |
| 3D Printing & Enclosures | `3d-printing` | 6 |
| Retro Computing & Repair | `retro-computing` | 5 |
| Test Equipment & Measurement | `test-equipment` | 3 |

Re-read both before quoting them: `list_interests` for the topics and
`get_subscriber_summary` for the counts. A post must only name topics that are
on the form.

## Where things stood on 2026-12-16

- **14 active subscribers, 4 pending** (signed up, never confirmed). Net +2 in
  the last 30 days; the last confirmed signup was on 2026-12-09.
- **Guide posts get clicks but no signups.** Every guide page ends with a
  signup form with the guide's topics pre-selected
  (`web/src/lib/GuideEnd.svelte`), yet roughly 950 guide clicks over three
  months produced no signups. People who click see the form; they are not
  given a reason to use it.
- **Self-hosting and remote access draw the most clicks.** The standalone
  post on reaching a Raspberry Pi from anywhere got 165 clicks; homelab guides
  averaged about 34 clicks each, against about 31 for ESP32 guides and 15–24
  for beginner electronics guides.
- **Many clicks and replies come from outside San Francisco** (Germany,
  Australia, North Carolina). Clicks are not local demand; attendance and
  confirmed signups are.

## Planned posts

Three standalone posts, each linking to the subscribe page, each with a
generated image once standalone posts can carry one (`#0780`). Every one fits
Bluesky's 300 characters with the link and the tag line.

**A: which workshop next** (around 2026-12-21)

> What should our next San Francisco workshop be? Home Assistant, Meshtastic radios, soldering, or a Raspberry Pi homelab?
>
> When you join our newsletter you pick the topics you want, and those picks shape what we teach next.

The four options match topics on the form: Home Automation, Radio & RF,
Soldering & Assembly, and Homelab & Self-Hosting. Meshtastic is there because
the LoRa mesh post on 2026-11-30 drew more replies than any other post.

**B: how we choose workshops** (early January)

> How we choose workshops: when people join our newsletter, they pick the topics they care about, and the most-picked topics become our next events. Robotics, PCB design, 3D printing: if you want one, join and pick it.

**C: tied to the home automation guides** (2026-12-23, the day before the
series starts)

> Our home automation guides run all week from Christmas Eve. Want a hands-on Home Assistant workshop in San Francisco? Join the newsletter and pick Home Automation: new members' picks shape our next events.

All three end with `#sanfrancisco #electronics`.

## Making the leads good

A good lead is someone in the Bay Area who joins, picks topics, and later
comes to an event.

1. **Show that picks matter.** When a topic leads to a workshop, say so in a
   post and in the newsletter: "Home Automation was the most-picked topic, so
   it's our February workshop." Without that, the next "pick your topics"
   post is just another plug.
2. **Sign people up in person.** Attendees are the best leads. Offer the
   newsletter at the door check-in, and put a QR code to the subscribe page
   on the bench and on flyers.
3. **Tell local from remote.** An optional "Are you in the Bay Area?" box on
   the signup form would keep out-of-town picks from steering local events.
   Not built yet.
4. **Link to a topic.** The subscribe page cannot pre-select a topic from a
   link yet, so post C's readers have to find Home Automation themselves. A
   link like `/subscribe?topics=home-automation` would fix that. Not built
   yet.
5. **Measure signups, not clicks.** Judge these posts by confirmed signups
   from the form (`get_subscriber_growth`, `new_by_source.signup_form`), and
   later by attendance.

## What not to do

- Don't add "join the newsletter" to every guide post. The guide copy is
  already near Bluesky's limit, the guide page already offers the form, and it
  has not converted.
- Don't put two links in one post (for example the calendar feed and the
  subscribe page). Bluesky's limit doesn't allow it, and one link per post is
  the house rule.
