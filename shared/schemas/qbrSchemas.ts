// shared/schemas/qbrSchemas.ts
// Runtime Zod contracts shared across API validation and TypeScript UI layers.

import { z } from 'zod';

const emptyToUndefined = <T extends z.ZodTypeAny>(schema: T) =>
  z.preprocess((val) => (val === '' ? undefined : val), schema.optional());

export const SeverityEnum = z.enum(['CRITICAL', 'HIGH', 'MEDIUM', 'LOW']);
export const AuditSeverityEnum = z.enum(['INFO', 'WARN', 'CRITICAL']);
export const ConnectorProviderEnum = z.enum(['meraki', 'catalyst_center', 'generic']);

export const DateRangeSchema = z
  .object({
    start_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'Must be YYYY-MM-DD'),
    end_date: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, 'Must be YYYY-MM-DD'),
  })
  .refine((val) => val.start_date <= val.end_date, {
    message: 'start_date must be on or before end_date',
    path: ['end_date'],
  });

export const AnomalySchema = z.object({
  id: z.string().min(1),
  severity: SeverityEnum,
  type: z.string().min(1),
  entity: z.object({
    site: z.string().optional(),
    device: z.string().optional(),
    ticket: z.string().optional(),
  }),
  message: z.string().min(1),
  evidence: z.record(z.string(), z.unknown()).optional(),
  recommendation: z.string().optional(),
});

export const AnomalySummarySchema = z.object({
  total: z.number().int().nonnegative(),
  critical: z.number().int().nonnegative(),
  high: z.number().int().nonnegative(),
  medium: z.number().int().nonnegative(),
  low: z.number().int().nonnegative(),
});

export const ImpactWeightedRcaSchema = z.object({
  rca: z.string().min(1),
  totalMinutes: z.number().nonnegative(),
  percentage: z.string().regex(/^\d+(\.\d+)?%$/),
});

export const WebhookConnectorCreateSchema = z.object({
  clientId: emptyToUndefined(z.string().min(1)),
  tenantId: emptyToUndefined(z.string().min(1)),
  provider: ConnectorProviderEnum,
  name: z.string().trim().min(1, 'Connector name is required').max(120),
  sharedSecret: emptyToUndefined(z.string().min(1).max(256)),
  webhookSecret: emptyToUndefined(z.string().min(8).max(256)),
});

export const WebhookConnectorUpdateSchema = z.object({
  clientId: emptyToUndefined(z.string().min(1)),
  enabled: z.boolean().optional(),
  name: emptyToUndefined(z.string().trim().min(1, 'Connector name cannot be empty').max(120)),
  rotateSecret: z.boolean().optional(),
  sharedSecret: emptyToUndefined(z.string().max(256)),
});

export const AuditQuerySchema = z.object({
  tenantId: emptyToUndefined(z.string().min(1)),
  eventType: emptyToUndefined(z.string().min(1)),
  severity: emptyToUndefined(AuditSeverityEnum),
  userId: emptyToUndefined(z.string().min(1)),
  action: emptyToUndefined(z.string().min(1)),
  status: emptyToUndefined(z.enum(['SUCCESS', 'FAILURE'])),
  startDate: emptyToUndefined(z.string().min(1)),
  endDate: emptyToUndefined(z.string().min(1)),
  limit: z.preprocess((v) => (v === '' ? undefined : v), z.coerce.number().int().min(1).max(500).optional()),
  offset: z.preprocess((v) => (v === '' ? undefined : v), z.coerce.number().int().min(0).optional()),
});

export const AuthLoginSchema = z.object({
  email: z.string({ message: 'Email and password are required.' }).trim().min(1, 'Email and password are required.'),
  password: z.string({ message: 'Email and password are required.' }).min(1, 'Email and password are required.'),
});

export const AuthRevokeSchema = z
  .object({
    userId: emptyToUndefined(z.string().min(1)),
    jti: emptyToUndefined(z.string().min(1)),
  })
  .refine((val) => Boolean(val.userId || val.jti), {
    message: 'Either userId or jti is required for revocation.',
  });

export const ScheduleConfigSchema = z
  .object({
    id: emptyToUndefined(z.string().min(1)),
    name: emptyToUndefined(z.string().trim().min(1).max(160)),
    cadence: emptyToUndefined(z.enum(['daily', 'weekly', 'monthly', 'quarterly', 'custom'])),
    cronExpression: emptyToUndefined(z.string().trim().min(5).max(100)),
    timezone: emptyToUndefined(z.string().trim().min(1).max(80)),
    enabled: z.boolean().optional(),
    recipients: z.array(z.string().trim().min(1)).optional(),
    updatedAt: z.string().nullable().optional(),
  })
  .passthrough();

export const InventoryClientQuerySchema = z.object({
  clientId: z.preprocess(
    (v) => (typeof v === 'string' ? v.trim().toLowerCase() : ''),
    z.enum(['jfl', 'mmtc'], { message: 'clientId required (jfl|mmtc)' })
  ),
  include: emptyToUndefined(z.string().min(1)),
});

export const SyncIdParamSchema = z.object({
  syncId: z.coerce
    .number({ message: 'invalid syncId' })
    .int('invalid syncId')
    .positive('invalid syncId'),
});

export type ValidatedAnomaly = z.infer<typeof AnomalySchema>;
export type ValidatedConnectorCreate = z.infer<typeof WebhookConnectorCreateSchema>;
export type ValidatedConnectorUpdate = z.infer<typeof WebhookConnectorUpdateSchema>;
export type ValidatedAuditQuery = z.infer<typeof AuditQuerySchema>;
export type ValidatedDateRange = z.infer<typeof DateRangeSchema>;
export type ValidatedAuthLogin = z.infer<typeof AuthLoginSchema>;
export type ValidatedAuthRevoke = z.infer<typeof AuthRevokeSchema>;
export type ValidatedScheduleConfig = z.infer<typeof ScheduleConfigSchema>;
export type ValidatedInventoryClientQuery = z.infer<typeof InventoryClientQuerySchema>;
export type ValidatedSyncIdParam = z.infer<typeof SyncIdParamSchema>;
