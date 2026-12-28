-- Migration: erp/20261226230200_erp_pos_appointment_slot_races.sql
-- The ERP's transactions run at repeatable read, where the advisory lock makes
-- the later of two bookings wait but does not show it the one it waited for: its
-- count still came from before that one was saved, and both were kept. With the
-- staff member's row, or the service's where nobody is named, written as well,
-- the later booking fails to serialize instead, is tried again and is then told
-- that the time is taken.

CREATE OR REPLACE FUNCTION erp.enforce_appointment_slot()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
DECLARE
  svc_found boolean := false;
  svc_duration integer;
  svc_capacity integer;
  svc_status text;
  slot_capacity integer;
  staff_key text;
  service_key text;
  conflicting integer;
  same_slot integer;
BEGIN
  IF NEW.appointment_start IS NULL THEN
    RETURN NEW;
  END IF;

  staff_key := NULLIF(btrim(COALESCE(NEW.staff_id, '')), '');
  service_key := NULLIF(btrim(COALESCE(NEW.service_id, '')), '');

  IF service_key IS NOT NULL THEN
    SELECT s.duration_minutes, s.capacity, s.status
      INTO svc_duration, svc_capacity, svc_status
      FROM booking_services AS s
     WHERE s.id = service_key
       AND s.tenant_id IS NOT DISTINCT FROM NEW.tenant_id
       AND s.company_id IS NOT DISTINCT FROM NEW.company_id;
    svc_found := FOUND;
  END IF;

  IF NEW.appointment_end IS NULL THEN
    NEW.appointment_end := NEW.appointment_start
      + make_interval(mins => CASE WHEN svc_duration > 0 THEN svc_duration ELSE 30 END);
  END IF;

  IF NEW.appointment_end <= NEW.appointment_start THEN
    RAISE EXCEPTION 'appointment_end must be after appointment_start'
      USING ERRCODE = '23514';
  END IF;

  IF NEW.status IS NULL OR NEW.status NOT IN ('scheduled', 'confirmed')
     OR COALESCE(NEW.voided, false) OR COALESCE(NEW.archived, false) THEN
    RETURN NEW;
  END IF;

  IF TG_OP = 'UPDATE'
     AND NEW.appointment_start IS NOT DISTINCT FROM OLD.appointment_start
     AND NEW.appointment_end IS NOT DISTINCT FROM OLD.appointment_end
     AND NEW.staff_id IS NOT DISTINCT FROM OLD.staff_id
     AND NEW.service_id IS NOT DISTINCT FROM OLD.service_id
     AND OLD.status IN ('scheduled', 'confirmed')
     AND NOT COALESCE(OLD.voided, false)
     AND NOT COALESCE(OLD.archived, false) THEN
    RETURN NEW;
  END IF;

  IF service_key IS NOT NULL
     AND (TG_OP = 'INSERT' OR NEW.service_id IS DISTINCT FROM OLD.service_id) THEN
    IF NOT svc_found THEN
      RAISE EXCEPTION 'booking service % was not found', service_key
        USING ERRCODE = '23514';
    END IF;
    IF svc_status IS DISTINCT FROM 'active' THEN
      RAISE EXCEPTION 'booking service is not active'
        USING ERRCODE = '23514';
    END IF;
  END IF;

  slot_capacity := CASE WHEN svc_capacity > 0 THEN svc_capacity ELSE 1 END;

  IF staff_key IS NOT NULL THEN
    PERFORM pg_advisory_xact_lock(hashtextextended(
      'appointment-staff:' || COALESCE(NEW.tenant_id::text, '') || ':'
        || COALESCE(NEW.company_id, '') || ':' || staff_key, 0));
    UPDATE employees SET updated_at = updated_at
     WHERE id = staff_key AND tenant_id = NEW.tenant_id;

    -- A staff member can only hold one session at a time; several customers
    -- may share that session (same service, same slot) up to its capacity.
    SELECT count(*) FILTER (
             WHERE a.service_id IS DISTINCT FROM NEW.service_id
                OR a.appointment_start <> NEW.appointment_start
                OR a.appointment_end <> NEW.appointment_end),
           count(*) FILTER (
             WHERE a.service_id IS NOT DISTINCT FROM NEW.service_id
               AND a.appointment_start = NEW.appointment_start
               AND a.appointment_end = NEW.appointment_end)
      INTO conflicting, same_slot
      FROM appointments AS a
     WHERE a.tenant_id = NEW.tenant_id
       AND a.company_id = NEW.company_id
       AND btrim(COALESCE(a.staff_id, '')) = staff_key
       AND a.status IN ('scheduled', 'confirmed')
       AND a.id <> NEW.id
       AND NOT COALESCE(a.voided, false)
       AND NOT COALESCE(a.archived, false)
       AND a.appointment_start < NEW.appointment_end
       AND a.appointment_end > NEW.appointment_start;

    IF conflicting > 0 THEN
      RAISE EXCEPTION 'staff member is already booked for an overlapping appointment'
        USING ERRCODE = '23514';
    END IF;
    IF same_slot >= slot_capacity THEN
      RAISE EXCEPTION 'this appointment slot is fully booked'
        USING ERRCODE = '23514';
    END IF;
  ELSIF service_key IS NOT NULL THEN
    PERFORM pg_advisory_xact_lock(hashtextextended(
      'appointment-service:' || COALESCE(NEW.tenant_id::text, '') || ':'
        || COALESCE(NEW.company_id, '') || ':' || service_key, 0));
    UPDATE booking_services SET updated_at = updated_at
     WHERE id = service_key AND tenant_id = NEW.tenant_id;

    SELECT count(*)
      INTO same_slot
      FROM appointments AS a
     WHERE a.tenant_id = NEW.tenant_id
       AND a.company_id = NEW.company_id
       AND btrim(COALESCE(a.service_id, '')) = service_key
       AND a.status IN ('scheduled', 'confirmed')
       AND a.id <> NEW.id
       AND NULLIF(btrim(COALESCE(a.staff_id, '')), '') IS NULL
       AND NOT COALESCE(a.voided, false)
       AND NOT COALESCE(a.archived, false)
       AND a.appointment_start < NEW.appointment_end
       AND a.appointment_end > NEW.appointment_start;

    IF same_slot >= slot_capacity THEN
      RAISE EXCEPTION 'this appointment slot is fully booked'
        USING ERRCODE = '23514';
    END IF;
  END IF;

  RETURN NEW;
END;
$$;
