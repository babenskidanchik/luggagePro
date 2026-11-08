ALTER TABLE bookings
ADD COLUMN expires_at TIMESTAMPTZ;

UPDATE bookings
SET expires_at = NOW() + INTERVAL '15 minutes'
WHERE status = 'pending';

CREATE INDEX booking_pending_expires_idx
ON bookings (expires_at)
WHERE status = 'pending';