-- guard-care 000007_caregiver_fulfillment DOWN

ALTER TABLE incidents DROP COLUMN IF EXISTS sos;
DROP TABLE IF EXISTS order_locations;
DROP TABLE IF EXISTS service_records;
