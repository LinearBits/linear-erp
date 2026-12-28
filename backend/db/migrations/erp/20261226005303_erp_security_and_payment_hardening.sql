-- Migration: erp/20261226005303_erp_security_and_payment_hardening.sql
-- 1. Revoke default PUBLIC EXECUTE on privileged SECURITY DEFINER ERP maintenance functions.
-- 2. Add redacted_at to erp.privacy_requests and harden erp.redact_erased_person to:
--    - refuse replay after redacted_at is stamped,
--    - validate every account id against erp.workspace_members for the request's person,
--    - scope every UPDATE/DELETE to the request's company_id when set.
-- 3. Support 'failed' status on erp.online_payment_refunds, add created_at index on
--    erp.online_payment_events for retention pruning, and add fee_minor / fee_currency
--    to erp.online_payment_attempts.

REVOKE EXECUTE ON FUNCTION erp.archive_audit_logs(integer, integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION erp.purge_audit_logs(integer, integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION erp.cleanup_old_audit_logs(integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION erp.erase_workspace_rows(uuid, text[], integer) FROM PUBLIC;
REVOKE EXECUTE ON FUNCTION erp.redact_erased_person(text, text[], text[], text[], text[]) FROM PUBLIC;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'erp' AND table_name = 'privacy_requests' AND column_name = 'redacted_at'
    ) THEN
        ALTER TABLE erp.privacy_requests ADD COLUMN redacted_at timestamp with time zone;
    END IF;
END
$$;

CREATE OR REPLACE FUNCTION erp.redact_erased_person(request text, row_ids text[], fields text[], names text[], accounts text[]) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'pg_catalog', 'erp', 'public', 'pg_temp'
    AS $$
DECLARE
    workspace uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    r_company_id text;
    r_person_kind text;
    r_person_id text;
    log regclass;
    changed bigint;
    total bigint := 0;
    account_uuids uuid[];
    invalid_account boolean := false;
BEGIN
    SELECT r.company_id, r.person_kind, r.person_id
      INTO r_company_id, r_person_kind, r_person_id
      FROM erp.privacy_requests r
     WHERE r.id = request
       AND r.tenant_id = workspace
       AND r.kind = 'erase'
       AND r.status = 'completed'
       AND r.redacted_at IS NULL
       AND r.person_id = ANY (row_ids);
    IF NOT FOUND THEN
        RAISE EXCEPTION 'there is no approved request to erase this person' USING ERRCODE = 'insufficient_privilege';
    END IF;

    IF COALESCE(cardinality(accounts), 0) > 0 THEN
        SELECT array_agg(x::uuid) INTO account_uuids
          FROM unnest(accounts) x
         WHERE x ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$';

        IF COALESCE(cardinality(account_uuids), 0) <> cardinality(accounts) THEN
            RAISE EXCEPTION 'account id must be a valid uuid' USING ERRCODE = 'insufficient_privilege';
        END IF;

        SELECT EXISTS (
            SELECT 1
              FROM unnest(account_uuids) AS req_id(id)
             WHERE NOT EXISTS (
                 SELECT 1
                   FROM erp.workspace_members m
                  WHERE m.tenant_id = workspace
                    AND m.id = req_id.id
                    AND (
                        (r_person_kind = 'employee' AND m.employee_id = r_person_id)
                        OR (r_person_kind = 'customer' AND m.customer_id = r_person_id)
                    )
             )
        ) INTO invalid_account;
        IF invalid_account THEN
            RAISE EXCEPTION 'account id does not belong to the erased person' USING ERRCODE = 'insufficient_privilege';
        END IF;
    END IF;

    FOREACH log IN ARRAY ARRAY[to_regclass('erp.audit_logs'), to_regclass('erp.audit_logs_archive')] LOOP
        CONTINUE WHEN log IS NULL;
        EXECUTE format($sql$
            UPDATE %s SET metadata = erp.redact_json_fields(metadata, $3),
                   changes = erp.redact_json_fields(changes, $3),
                   before_json = erp.redact_json_fields(before_json, $3),
                   after_json = erp.redact_json_fields(after_json, $3),
                   entity_name = CASE WHEN entity_name = ANY ($4) THEN '[removed]' ELSE entity_name END
             WHERE tenant_id = $1 AND entity_id = ANY ($2)
               AND ($5 IS NULL OR company_id IS NULL OR company_id = $5)
               AND (metadata <> '{}'::jsonb OR changes NOT IN ('{}'::jsonb, '[]'::jsonb)
                    OR before_json IS NOT NULL OR after_json IS NOT NULL OR entity_name = ANY ($4))$sql$, log)
        USING workspace, row_ids, fields, names, r_company_id;
        GET DIAGNOSTICS changed = ROW_COUNT;
        total := total + changed;
        CONTINUE WHEN COALESCE(cardinality(accounts), 0) = 0;
        EXECUTE format($sql$
            UPDATE %s SET actor_email = NULL, user_email = NULL, user_name = NULL, ip_address = NULL, user_agent = NULL
             WHERE tenant_id = $1 AND (user_id = ANY ($2) OR actor_id = ANY ($2))
               AND ($3 IS NULL OR company_id IS NULL OR company_id = $3)
               AND (actor_email IS NOT NULL OR user_email IS NOT NULL OR user_name IS NOT NULL
                    OR ip_address IS NOT NULL OR user_agent IS NOT NULL)$sql$, log)
        USING workspace, accounts, r_company_id;
        GET DIAGNOSTICS changed = ROW_COUNT;
        total := total + changed;
    END LOOP;

    UPDATE erp.entity_revisions SET previous_data = erp.redact_json_fields(previous_data, fields),
           new_data = erp.redact_json_fields(new_data, fields)
     WHERE tenant_id = workspace AND entity_id = ANY (row_ids)
       AND (r_company_id IS NULL OR company_id IS NULL OR company_id = r_company_id);
    GET DIAGNOSTICS changed = ROW_COUNT;
    total := total + changed;

    UPDATE erp.event_outbox SET payload_json = erp.redact_json_fields(payload_json, fields)
     WHERE tenant_id = workspace AND entity_id = ANY (row_ids)
       AND (r_company_id IS NULL OR company_id IS NULL OR company_id = r_company_id);
    GET DIAGNOSTICS changed = ROW_COUNT;
    total := total + changed;

    UPDATE erp.event_outbox_dead SET payload_json = erp.redact_json_fields(payload_json, fields)
     WHERE tenant_id = workspace AND entity_id = ANY (row_ids)
       AND (r_company_id IS NULL OR company_id IS NULL OR company_id = r_company_id);
    GET DIAGNOSTICS changed = ROW_COUNT;
    total := total + changed;

    UPDATE erp.webhook_logs SET payload_snapshot = erp.redact_json_fields(payload_snapshot, fields)
     WHERE tenant_id = workspace AND payload_snapshot ->> 'entity_id' = ANY (row_ids)
       AND (r_company_id IS NULL OR company_id IS NULL OR company_id = r_company_id);
    GET DIAGNOSTICS changed = ROW_COUNT;
    total := total + changed;

    UPDATE erp.webhook_delivery_queue SET payload = erp.redact_json_fields(payload, fields)
     WHERE tenant_id = workspace AND payload ->> 'entity_id' = ANY (row_ids)
       AND (r_company_id IS NULL OR company_id IS NULL OR company_id = r_company_id);
    GET DIAGNOSTICS changed = ROW_COUNT;
    total := total + changed;

    IF COALESCE(cardinality(account_uuids), 0) > 0 THEN
        DELETE FROM erp.workflow_collaborators WHERE tenant_id = workspace AND user_id = ANY (account_uuids);
        GET DIAGNOSTICS changed = ROW_COUNT;
        total := total + changed;
    END IF;

    DELETE FROM erp.notifications WHERE tenant_id = workspace AND entity_id = ANY (row_ids)
       AND (r_company_id IS NULL OR company_id IS NULL OR company_id = r_company_id);
    GET DIAGNOSTICS changed = ROW_COUNT;
    RETURN total + changed;
END
$$;

DO $$
BEGIN
    IF to_regclass('erp.online_payment_refunds') IS NOT NULL THEN
        ALTER TABLE erp.online_payment_refunds DROP CONSTRAINT IF EXISTS online_payment_refunds_status_check;
        ALTER TABLE erp.online_payment_refunds ADD CONSTRAINT online_payment_refunds_status_check
            CHECK ((status = ANY (ARRAY['asked'::text, 'done'::text, 'failed'::text])));
    END IF;
    IF to_regclass('erp.online_payment_attempts') IS NOT NULL THEN
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'erp' AND table_name = 'online_payment_attempts' AND column_name = 'fee_minor'
        ) THEN
            ALTER TABLE erp.online_payment_attempts ADD COLUMN fee_minor bigint DEFAULT 0 NOT NULL;
        END IF;
        IF NOT EXISTS (
            SELECT 1 FROM information_schema.columns
            WHERE table_schema = 'erp' AND table_name = 'online_payment_attempts' AND column_name = 'fee_currency'
        ) THEN
            ALTER TABLE erp.online_payment_attempts ADD COLUMN fee_currency text DEFAULT ''::text NOT NULL;
        END IF;
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS online_payment_events_created_idx
    ON erp.online_payment_events (created_at);
