-- SQLC equivalents of 20261202213500_erp_batch_expiry_calendar_date.sql and
-- 20261202230000_erp_attendance_intervals.sql. Keep the schema changes here.
-- PostgreSQL runs the original backfills with the runtime search path.

ALTER TABLE supply.batches ALTER COLUMN expiry_date TYPE date;

ALTER TABLE people.attendance DROP CONSTRAINT attendance_employee_id_work_date_key;
CREATE UNIQUE INDEX attendance_employee_day_marker ON people.attendance (employee_id, work_date)
    WHERE clock_in IS NULL AND deleted_at IS NULL AND NOT archived;
CREATE UNIQUE INDEX attendance_employee_clock_in ON people.attendance (employee_id, clock_in)
    WHERE clock_in IS NOT NULL AND deleted_at IS NULL AND NOT archived;

ALTER TABLE people.timesheet_entries ADD COLUMN attendance_id text;
CREATE UNIQUE INDEX timesheet_entries_attendance_day ON people.timesheet_entries (attendance_id, employee_id, work_date)
    WHERE source = 'attendance' AND attendance_id IS NOT NULL;
