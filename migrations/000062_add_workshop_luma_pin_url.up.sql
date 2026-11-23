-- #0650: an admin-pinned Luma event link that Outreach's Luma check uses
-- instead of matching by date and title. Stored as luma.EventURL writes it.
-- NULL means match automatically. ALTER TABLE because 000020 is frozen.
ALTER TABLE workshops ADD COLUMN luma_pin_url TEXT
  CHECK (luma_pin_url IS NULL OR luma_pin_url ~ '^https://luma\.com/[A-Za-z0-9_-]+$');
