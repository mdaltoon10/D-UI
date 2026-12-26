import { describe, it, expect } from 'vitest';
import { AllSettingSchema } from '@/schemas/setting';
import { formatInboundRemarkWithMultiplier } from '@/lib/xray/inbound-link';
import { formatTunnelConfigMeta } from '@/lib/inbounds/label';

describe('subShowTrafficMultiplier', () => {
  it('accepts boolean values in the settings schema', () => {
    for (const v of [true, false]) {
      const r = AllSettingSchema.safeParse({ subShowTrafficMultiplier: v });
      expect(r.success, `subShowTrafficMultiplier=${v}`).toBe(true);
    }
  });

  it('rejects non-boolean values', () => {
    for (const v of ['true', 1, null]) {
      expect(AllSettingSchema.safeParse({ subShowTrafficMultiplier: v }).success).toBe(false);
    }
  });

  it('toggles multiplier badge in config remarks', () => {
    expect(formatInboundRemarkWithMultiplier('Germany-user', 4, true)).toBe('Germany-user (4x)');
    expect(formatInboundRemarkWithMultiplier('Germany-user', 4, false)).toBe('Germany-user');
    expect(formatTunnelConfigMeta({ id: 1, remark: 'WG', trafficMultiplier: 4 }, 'alice', 2, '', true).qrRemark).toBe('WG - alice (4x)');
    expect(formatTunnelConfigMeta({ id: 1, remark: 'WG', trafficMultiplier: 4 }, 'alice', 2, '', false).qrRemark).toBe('WG - alice');
  });
});
