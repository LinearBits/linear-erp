/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { ReceiptIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DateRangePicker, resolveDateRangePreset } from './DateRangePicker';
import { Dropzone, formatDropzoneBytes, validateDropzoneFile } from './Dropzone';
import { ExpandingTextArea } from './ExpandingTextArea';
import { FormBoxEmpty } from './FormBoxEmpty';
import { FormSectionCollapse } from './FormSectionCollapse';
import { MultiSelect } from './MultiSelect';
import { TwoOptionToggle } from './TwoOptionToggle';

afterEach(cleanup);

describe('studio/forms components', () => {
  it('MultiSelect toggles values, creates custom tags, and removes chips', () => {
    const onChange = vi.fn();
    render(
      <MultiSelect
        options={[
          { value: 'retail', label: 'Retail' },
          { value: 'wholesale', label: 'Wholesale' },
        ]}
        values={['retail']}
        creatable
        onValuesChange={onChange}
      />,
    );

    fireEvent.click(screen.getByRole('combobox'));
    fireEvent.click(screen.getByRole('option', { name: 'Wholesale' }));
    expect(onChange).toHaveBeenCalledWith(['retail', 'wholesale']);

    fireEvent.change(screen.getByPlaceholderText('Search…'), { target: { value: 'VIP' } });
    fireEvent.click(screen.getByRole('option', { name: /Create “VIP”/ }));
    expect(onChange).toHaveBeenCalledWith(['retail', 'VIP']);

    fireEvent.click(screen.getByRole('button', { name: 'Remove Retail' }));
    expect(onChange).toHaveBeenCalledWith([]);
  });

  it('ExpandingTextArea renders controlled textarea', () => {
    render(
      <ExpandingTextArea value={'Line 1\nLine 2'} onChange={() => undefined} aria-label="Notes" />,
    );
    expect((screen.getByRole('textbox', { name: 'Notes' }) as HTMLTextAreaElement).value).toBe(
      'Line 1\nLine 2',
    );
  });

  it('TwoOptionToggle switches active option and respects disabled option', () => {
    const onChange = vi.fn();
    render(
      <TwoOptionToggle
        options={[
          { value: 'net', label: 'Net' },
          { value: 'gross', label: 'Gross', disabled: true, disabledReason: 'Locked' },
        ]}
        activeOption="net"
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Gross' }));
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Net' }).getAttribute('aria-pressed')).toBe('true');
  });

  it('DateRangePicker resolves presets and calls onChange', () => {
    const sample = resolveDateRangePreset('7d', new Date('2026-12-10T12:00:00Z'));
    expect(sample.interval).toBe('1d');
    expect(sample.startIso.startsWith('2026-12-03')).toBe(true);

    const onChange = vi.fn();
    render(<DateRangePicker value="7d" onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: /Last 7 days/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Last 30 days' }));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ key: '30d', interval: '1d' }));
  });

  it('FormSectionCollapse hides content when closed and shows when open', () => {
    const { rerender } = render(
      <FormSectionCollapse open={false}>
        <p>Advanced tax code</p>
      </FormSectionCollapse>,
    );
    expect(screen.queryByText('Advanced tax code')).toBeNull();
    rerender(
      <FormSectionCollapse open>
        <p>Advanced tax code</p>
      </FormSectionCollapse>,
    );
    expect(screen.getByText('Advanced tax code')).toBeTruthy();
  });

  it('FormBoxEmpty renders icon and empty prompt', () => {
    render(<FormBoxEmpty icon={<ReceiptIcon />} text="No lines added yet" />);
    expect(screen.getByText('No lines added yet')).toBeTruthy();
  });

  it('Dropzone validates files, shows queue errors, and uploads valid files', () => {
    expect(formatDropzoneBytes(1500)).toBe('1.5 KB');
    const big = new File(['x'.repeat(500)], 'huge.exe', { type: 'application/octet-stream' });
    expect(validateDropzoneFile(big, { maxFileSize: 100, accept: ['.csv'] })).toHaveLength(2);

    const okFile = new File(['a,b'], 'items.csv', { type: 'text/csv' });
    const onFilesChange = vi.fn();
    const onUpload = vi.fn();
    render(
      <Dropzone
        files={[{ id: '1', file: okFile, errors: [], status: 'idle' }]}
        onFilesChange={onFilesChange}
        onUpload={onUpload}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Upload files' }));
    expect(onUpload).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole('button', { name: 'Remove items.csv' }));
    expect(onFilesChange).toHaveBeenCalledWith([]);
  });
});
