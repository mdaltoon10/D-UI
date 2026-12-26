export function formatMultiplierBadge(trafficMultiplier?: number): string {
  const mult =
    typeof trafficMultiplier === 'number' &&
    Number.isFinite(trafficMultiplier) &&
    trafficMultiplier > 0
      ? trafficMultiplier
      : 1;
  return mult === 1 ? '' : `(${mult}x)`;
}

export function formatConfigMultiplierBadge(trafficMultiplier?: number): string {
  const mult =
    typeof trafficMultiplier === 'number' &&
    Number.isFinite(trafficMultiplier) &&
    trafficMultiplier > 0
      ? trafficMultiplier
      : 1;
  return mult === 1 ? '' : `(${mult})`;
}

/**
 * Display label for an inbound: the remark when one is set, otherwise the
 * inbound tag. Appends `(<mult>x)` when trafficMultiplier is set and !== 1.
 * Falls back to an empty string when neither is present.
 */
export function formatInboundLabel(
  tag?: string,
  remark?: string,
  trafficMultiplier?: number,
): string {
  const remarkText = (remark || '').trim();
  const base = remarkText || (tag || '').trim();
  const badge = formatMultiplierBadge(trafficMultiplier);
  if (!badge) return base;
  return base ? `${base} ${badge}` : badge;
}

export function formatTunnelConfigMeta(
  inbound: { id?: number; tag?: string; remark?: string; trafficMultiplier?: number },
  email?: string,
  totalCount = 1,
  endpoint = '',
  showMultiplier = true,
): {
  label?: string;
  fileName: string;
  qrRemark: string;
} {
  const baseInboundName =
    formatInboundLabel(inbound.tag, inbound.remark) ||
    (inbound.id != null ? `inbound-${inbound.id}` : '');
  const inboundName =
    formatInboundLabel(inbound.tag, inbound.remark, inbound.trafficMultiplier) ||
    (inbound.id != null ? `inbound-${inbound.id}` : '');
  const baseName = [baseInboundName, endpoint].filter(Boolean).join(' - ');
  const name = [inboundName, endpoint].filter(Boolean).join(' - ');
  const label = totalCount > 1 ? name : undefined;
  const suffix = [
    inbound.remark || inbound.tag || (inbound.id != null ? `${inbound.id}` : ''),
    endpoint,
  ]
    .filter(Boolean)
    .join('-');
  const safeSuffix = suffix ? `-${suffix.replace(/[^\w.-]+/g, '_')}` : '';
  const emailPrefix = email || 'client';
  const fileName = `${emailPrefix}${totalCount > 1 ? safeSuffix : ''}.conf`;
  const baseQrRemark = totalCount > 1 && baseName ? [baseName, email].filter(Boolean).join(' - ') : email || '';
  const badge = showMultiplier ? formatConfigMultiplierBadge(inbound.trafficMultiplier) : '';
  const qrRemark = badge ? (baseQrRemark ? `${baseQrRemark} ${badge}` : badge) : baseQrRemark;

  return { label, fileName, qrRemark };
}
