import { useState, type FormEvent } from 'react';
import { Btn, Chip, Field, INPUT_CLS, Sheet, TextInput, useToast } from '@linearbits/sdk/ui';
import { checkTenantHostAvailability, provisionNewTenant } from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';

/**
 * The platform console's form for a new tenant workspace. The operator names
 * its owner by email: a workspace nobody owns has nobody to run it, and the
 * operator never owns one.
 */
export function ProvisionTenantSheet({
  open,
  onClose,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [storeName, setStoreName] = useState('');
  const [ownerEmail, setOwnerEmail] = useState('');
  const [host, setHost] = useState('');
  const [industry, setIndustry] = useState('retail');
  const [country, setCountry] = useState('');
  const [currency, setCurrency] = useState('');
  const [phone, setPhone] = useState('');
  const [hostCheck, setHostCheck] = useState<{
    checked: string;
    available: boolean;
    reason?: string | undefined;
  } | null>(null);
  const [checkingHost, setCheckingHost] = useState(false);

  const close = () => {
    setHostCheck(null);
    onClose();
  };

  const handleCheckHost = async () => {
    const clean = host
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9-]/g, '');
    if (!clean) return;
    setHost(clean);
    setCheckingHost(true);
    try {
      const res = await checkTenantHostAvailability(clean);
      setHostCheck({ checked: clean, available: Boolean(res.available), reason: res.reason });
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Host check failed.', 'error');
    } finally {
      setCheckingHost(false);
    }
  };

  const handleProvision = async (e: FormEvent) => {
    e.preventDefault();
    if (!storeName.trim() || !host.trim() || !ownerEmail.trim()) return;
    setBusy(true);
    try {
      await provisionNewTenant({
        store_name: storeName.trim(),
        host: host.trim().toLowerCase(),
        owner_email: ownerEmail.trim().toLowerCase(),
        industry,
        country: country.trim() || undefined,
        currency: currency.trim().toUpperCase() || undefined,
        phone: phone.trim() || undefined,
      });
      toast.push(`Provisioned workspace "${storeName.trim()}".`, 'success');
      close();
      setStoreName('');
      setOwnerEmail('');
      setHost('');
      setPhone('');
      invalidateErpResources('platform:tenants');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Tenant provisioning failed.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={close}
      title="Provision new tenant workspace"
      subtitle="Creates a tenant, initial company, chart of accounts, and default tax/industry setup."
    >
      <form onSubmit={(e) => void handleProvision(e)} className="flex flex-col gap-3">
        <Field label="Store / workspace name">
          <TextInput
            value={storeName}
            onChange={(e) => setStoreName(e.target.value)}
            placeholder="e.g. Spice House Market"
            required
          />
        </Field>
        <Field
          label="Owner email"
          hint="The owner signs in with LinearBits at this address and runs the workspace."
        >
          <TextInput
            type="email"
            value={ownerEmail}
            onChange={(e) => setOwnerEmail(e.target.value)}
            placeholder="owner@example.com"
            required
          />
        </Field>
        <Field label="Subdomain host" hint="Lowercase letters, numbers, and hyphens.">
          <div className="flex gap-2">
            <TextInput
              value={host}
              onChange={(e) => {
                setHost(e.target.value);
                setHostCheck(null);
              }}
              placeholder="spicehouse"
              className="flex-1 font-mono"
              required
            />
            <Btn
              type="button"
              size="sm"
              variant="quiet"
              disabled={checkingHost || !host.trim()}
              onClick={() => void handleCheckHost()}
            >
              {checkingHost ? 'Checking…' : 'Check host'}
            </Btn>
          </div>
          {hostCheck && (
            <div className="mt-1.5">
              <Chip tone={hostCheck.available ? 'good' : 'bad'}>
                {hostCheck.available
                  ? `${hostCheck.checked} is available`
                  : hostCheck.reason || `${hostCheck.checked} is taken`}
              </Chip>
            </div>
          )}
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Industry">
            <select
              className={INPUT_CLS}
              value={industry}
              onChange={(e) => setIndustry(e.target.value)}
            >
              <option value="retail">Retail</option>
              <option value="fnb">Café / Restaurant</option>
              <option value="wholesale">B2B Wholesale</option>
              <option value="ecommerce">E-commerce / Online</option>
              <option value="services">Services & Bookings</option>
            </select>
          </Field>
          <Field label="Currency" hint="Optional; auto from country.">
            <TextInput
              value={currency}
              maxLength={3}
              onChange={(e) => setCurrency(e.target.value.toUpperCase())}
              placeholder="Auto (e.g. USD, EGP)"
            />
          </Field>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Country" hint="Sets currency, time zone & tax.">
            <TextInput
              value={country}
              onChange={(e) => setCountry(e.target.value)}
              placeholder="e.g. Egypt, United States"
            />
          </Field>
          <Field label="Phone">
            <TextInput value={phone} onChange={(e) => setPhone(e.target.value)} />
          </Field>
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Btn type="button" variant="ghost" onClick={close} disabled={busy}>
            Cancel
          </Btn>
          <Btn
            type="submit"
            variant="primary"
            disabled={busy || !storeName.trim() || !host.trim() || !ownerEmail.trim()}
          >
            {busy ? 'Provisioning…' : 'Provision workspace'}
          </Btn>
        </div>
      </form>
    </Sheet>
  );
}
