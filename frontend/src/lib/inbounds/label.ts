/**
 * Display label for an inbound: the remark when one is set, otherwise the
 * inbound tag. Appends `<mult>x` when trafficMultiplier is set and !== 1.
 * Falls back to an empty string when neither is present.
 */
export function formatInboundLabel(
  tag?: string,
  remark?: string,
  trafficMultiplier?: number,
): string {
  const remarkText = (remark || '').trim();
  const base = remarkText || (tag || '').trim();
  const mult =
    typeof trafficMultiplier === 'number'
    && Number.isFinite(trafficMultiplier)
    && trafficMultiplier > 0
      ? trafficMultiplier
      : 1;
  if (mult === 1) return base;
  const badge = `${mult}x`;
  return base ? `${base} ${badge}` : badge;
}

export function formatTunnelConfigMeta(
  inbound: { id?: number; tag?: string; remark?: string; trafficMultiplier?: number },
  email?: string,
  totalCount = 1,
): {
  label?: string;
  fileName: string;
  qrRemark: string;
} {
  const inboundName =
    formatInboundLabel(inbound.tag, inbound.remark, inbound.trafficMultiplier) ||
    (inbound.id != null ? `inbound-${inbound.id}` : '');
  const label = totalCount > 1 ? inboundName : undefined;
  const suffix = inbound.remark || inbound.tag || (inbound.id != null ? `${inbound.id}` : '');
  const safeSuffix = suffix ? `-${suffix.replace(/[^\w.-]+/g, '_')}` : '';
  const emailPrefix = email || 'client';
  const fileName = `${emailPrefix}${totalCount > 1 ? safeSuffix : ''}.conf`;
  const qrRemark =
    totalCount > 1 && inboundName ? [inboundName, email].filter(Boolean).join(' - ') : email || '';

  return { label, fileName, qrRemark };
}
