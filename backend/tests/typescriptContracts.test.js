require('./_setup');
// backend/tests/typescriptContracts.test.js
// Verifies compiled shared TypeScript + Zod contracts and Phase 1 TS module hygiene.

const { describe, it, before } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const { execSync } = require('child_process');

const ROOT_DIR = path.resolve(__dirname, '../..');
const DIST_SCHEMAS_PATH = path.join(ROOT_DIR, 'shared', 'dist', 'schemas', 'qbrSchemas.js');

describe('Phase 1 TypeScript + Zod Shared Contracts', () => {
  let schemas;

  before(() => {
    if (!fs.existsSync(DIST_SCHEMAS_PATH)) {
      execSync('npx tsc -p tsconfig.shared.json', { cwd: ROOT_DIR, stdio: 'pipe' });
    }
    assert.ok(fs.existsSync(DIST_SCHEMAS_PATH), 'Compiled shared Zod schemas must exist');
    schemas = require(DIST_SCHEMAS_PATH);
  });

  it('validates custom DateRangeSchema boundaries cleanly', () => {
    const valid = schemas.DateRangeSchema.safeParse({
      start_date: '2026-07-01',
      end_date: '2026-07-31',
    });
    assert.equal(valid.success, true);

    const sameDay = schemas.DateRangeSchema.safeParse({
      start_date: '2026-07-15',
      end_date: '2026-07-15',
    });
    assert.equal(sameDay.success, true);

    const reversed = schemas.DateRangeSchema.safeParse({
      start_date: '2026-07-31',
      end_date: '2026-07-01',
    });
    assert.equal(reversed.success, false);

    const malformed = schemas.DateRangeSchema.safeParse({
      start_date: '01/07/2026',
      end_date: '2026-07-31',
    });
    assert.equal(malformed.success, false);
  });

  it('validates AnomalySchema, AnomalySummarySchema, and ImpactWeightedRcaSchema', () => {
    const anomaly = schemas.AnomalySchema.safeParse({
      id: 'anom-flap-001',
      severity: 'CRITICAL',
      type: 'DEVICE_FLAPPING',
      entity: { site: 'Mumbai-HQ', device: 'SW-CORE-01' },
      message: 'Repeated link state flaps detected in reporting period',
      evidence: { incidentCount: 6, totalMinutes: 145 },
      recommendation: 'Inspect SFP optics and uplink port negotiation',
    });
    assert.equal(anomaly.success, true);

    const badSeverity = schemas.AnomalySchema.safeParse({
      id: 'anom-bad',
      severity: 'EXTREME',
      type: 'DEVICE_FLAPPING',
      entity: {},
      message: 'Invalid severity',
    });
    assert.equal(badSeverity.success, false);

    const summary = schemas.AnomalySummarySchema.safeParse({
      total: 3,
      critical: 1,
      high: 1,
      medium: 1,
      low: 0,
    });
    assert.equal(summary.success, true);

    const impact = schemas.ImpactWeightedRcaSchema.safeParse({
      rca: 'Power Issue',
      totalMinutes: 420.5,
      percentage: '62.5%',
    });
    assert.equal(impact.success, true);
  });

  it('validates WebhookConnectorCreateSchema providers and name trimming', () => {
    const created = schemas.WebhookConnectorCreateSchema.parse({
      provider: 'meraki',
      name: '  Meraki Production Alerts  ',
      clientId: 'jfl',
    });
    assert.equal(created.name, 'Meraki Production Alerts');
    assert.equal(created.provider, 'meraki');

    const badProvider = schemas.WebhookConnectorCreateSchema.safeParse({
      provider: 'unknown_vendor',
      name: 'Invalid',
    });
    assert.equal(badProvider.success, false);

    const emptyName = schemas.WebhookConnectorCreateSchema.safeParse({
      provider: 'catalyst_center',
      name: '   ',
    });
    assert.equal(emptyName.success, false);
  });

  it('coerces and bounds AuditQuerySchema query parameters including empty UI filters', () => {
    const parsed = schemas.AuditQuerySchema.parse({
      severity: 'WARN',
      status: 'FAILURE',
      limit: '100',
      offset: '20',
      userId: 'usr-admin',
      eventType: '',
    });
    assert.equal(parsed.limit, 100);
    assert.equal(parsed.offset, 20);
    assert.equal(parsed.userId, 'usr-admin');
    assert.equal(parsed.eventType, undefined);

    const overLimit = schemas.AuditQuerySchema.safeParse({ limit: '1000' });
    assert.equal(overLimit.success, false);
  });

  it('validates AuthLoginSchema, AuthRevokeSchema, and WebhookConnectorUpdateSchema', () => {
    assert.equal(schemas.AuthLoginSchema.safeParse({ email: 'a@b.com', password: 'secret' }).success, true);
    assert.equal(schemas.AuthLoginSchema.safeParse({ email: 'a@b.com' }).success, false);

    assert.equal(schemas.AuthRevokeSchema.safeParse({ userId: 'u-1' }).success, true);
    assert.equal(schemas.AuthRevokeSchema.safeParse({}).success, false);

    assert.equal(schemas.WebhookConnectorUpdateSchema.safeParse({ enabled: false, rotateSecret: true }).success, true);
    assert.equal(schemas.WebhookConnectorUpdateSchema.safeParse({ name: '   ' }).success, false);
  });

  it('enforces Express Zod middleware on /api/v1 auth, audit, and connector endpoints', async () => {
    process.env.NODE_ENV = 'test';
    process.env.ALLOW_DEMO_ACCOUNTS = 'true';
    const app = require('../index');
    const server = await new Promise((resolve) => {
      const s = app.listen(0, '127.0.0.1', () => resolve(s));
    });
    const baseUrl = `http://127.0.0.1:${server.address().port}`;

    try {
      if (typeof app.resetRateLimits === 'function') app.resetRateLimits();

      const badLogin = await fetch(`${baseUrl}/api/v1/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email: 'admin@portal.com' }),
      });
      assert.equal(badLogin.status, 400);
      const badLoginBody = await badLogin.json();
      assert.equal(badLoginBody.code, 'VALIDATION_ERROR');
      assert.equal(badLoginBody.error, 'Email and password are required.');

      const loginRes = await fetch(`${baseUrl}/api/v1/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          email: 'admin@portal.com',
          password: process.env.ADMIN_PASSWORD || 'admin123',
        }),
      });
      assert.equal(loginRes.status, 200);
      const { token } = await loginRes.json();

      const badAudit = await fetch(`${baseUrl}/api/v1/audit?severity=BOGUS`, {
        headers: { Authorization: `Bearer ${token}` },
      });
      assert.equal(badAudit.status, 400);
      const badAuditBody = await badAudit.json();
      assert.equal(badAuditBody.code, 'VALIDATION_ERROR');

      const badConnector = await fetch(`${baseUrl}/api/v1/connectors`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({ clientId: 'client-jfl', provider: 'invalid_vendor', name: 'Bad' }),
      });
      assert.equal(badConnector.status, 400);
      const badConnectorBody = await badConnector.json();
      assert.equal(badConnectorBody.code, 'VALIDATION_ERROR');

      const badSchedule = await fetch(`${baseUrl}/api/v1/tenants/client-jfl/schedules`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({ name: 'Bad Schedule', cadence: 'hourly', cronExpression: '0 6 * * *' }),
      });
      assert.equal(badSchedule.status, 400);
      const badScheduleBody = await badSchedule.json();
      assert.equal(badScheduleBody.code, 'VALIDATION_ERROR');

      const badInvClient = await fetch(`${baseUrl}/api/v1/inventory/current?clientId=invalid`, {
        headers: { Authorization: `Bearer ${token}` },
      });
      assert.equal(badInvClient.status, 400);
      const badInvClientBody = await badInvClient.json();
      assert.equal(badInvClientBody.code, 'VALIDATION_ERROR');

      const badSyncId = await fetch(`${baseUrl}/api/v1/inventory/sync/not-a-number`, {
        headers: { Authorization: `Bearer ${token}` },
      });
      assert.equal(badSyncId.status, 400);
      const badSyncIdBody = await badSyncId.json();
      assert.equal(badSyncIdBody.code, 'VALIDATION_ERROR');
    } finally {
      await new Promise((resolve) => server.close(resolve));
    }
  });

  it('ensures migrated TS/TSX frontend files have no legacy JS/JSX shadow files', () => {
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/config/api.js')), 'Runtime ESM api.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/config/api.d.ts')), 'TypeScript declaration api.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/utils/reportHelpers.js')), 'Runtime ESM reportHelpers.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/utils/reportHelpers.d.ts')), 'TypeScript declaration reportHelpers.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/lineageView.js')), 'Runtime ESM lineageView.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/lineageView.d.ts')), 'TypeScript declaration lineageView.d.ts must exist');
    // Phase 10: validator runtime ESM JS + .d.ts + .ts triplets
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/anomalyView.js')), 'Runtime ESM anomalyView.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/anomalyView.d.ts')), 'TypeScript declaration anomalyView.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/anomalyView.ts')), 'TypeScript source anomalyView.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/correlationView.js')), 'Runtime ESM correlationView.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/correlationView.d.ts')), 'TypeScript declaration correlationView.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/correlationView.ts')), 'TypeScript source correlationView.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/crossValidationView.js')), 'Runtime ESM crossValidationView.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/crossValidationView.d.ts')), 'TypeScript declaration crossValidationView.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/crossValidationView.ts')), 'TypeScript source crossValidationView.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/forecastView.js')), 'Runtime ESM forecastView.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/forecastView.d.ts')), 'TypeScript declaration forecastView.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/forecastView.ts')), 'TypeScript source forecastView.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/useValidationReport.js')), 'Runtime ESM useValidationReport.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/useValidationReport.d.ts')), 'TypeScript declaration useValidationReport.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/useValidationReport.ts')), 'TypeScript source useValidationReport.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/validationRunner.js')), 'Runtime ESM validationRunner.js must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/validationRunner.d.ts')), 'TypeScript declaration validationRunner.d.ts must exist');
    assert.ok(fs.existsSync(path.join(ROOT_DIR, 'frontend/src/validators/validationRunner.ts')), 'TypeScript source validationRunner.ts must exist');

    const pairs = [
      ['frontend/src/main.tsx', 'frontend/src/main.jsx'],
      ['frontend/src/context/AuthContext.tsx', 'frontend/src/context/AuthContext.jsx'],
      ['frontend/src/hooks/useTheme.ts', 'frontend/src/hooks/useTheme.js'],
      ['frontend/src/hooks/useKeyboardShortcuts.ts', 'frontend/src/hooks/useKeyboardShortcuts.js'],
      ['frontend/src/utils/siteUtils.ts', 'frontend/src/utils/siteUtils.js'],
      ['frontend/src/utils/aiSummaryGenerator.ts', 'frontend/src/utils/aiSummaryGenerator.js'],
      ['frontend/src/utils/filterDashboardBySite.ts', 'frontend/src/utils/filterDashboardBySite.js'],
      ['frontend/src/components/AuditLogsPanel.tsx', 'frontend/src/components/AuditLogsPanel.jsx'],
      ['frontend/src/components/ConnectorsPanel.tsx', 'frontend/src/components/ConnectorsPanel.jsx'],
      ['frontend/src/components/KpiCard.tsx', 'frontend/src/components/KpiCard.jsx'],
      ['frontend/src/components/Topbar.tsx', 'frontend/src/components/Topbar.jsx'],
      ['frontend/src/components/Sidebar.tsx', 'frontend/src/components/Sidebar.jsx'],
      ['frontend/src/components/TicketsDetailPage.tsx', 'frontend/src/components/TicketsDetailPage.jsx'],
      ['frontend/src/components/AISectionSummary.tsx', 'frontend/src/components/AISectionSummary.jsx'],
      ['frontend/src/components/DashboardSkeleton.tsx', 'frontend/src/components/DashboardSkeleton.jsx'],
      ['frontend/src/components/ErrorBoundary.tsx', 'frontend/src/components/ErrorBoundary.jsx'],
      ['frontend/src/components/MFALogin.tsx', 'frontend/src/components/MFALogin.jsx'],
      ['frontend/src/components/LoginModal.tsx', 'frontend/src/components/LoginModal.jsx'],
      ['frontend/src/components/OverviewPage.tsx', 'frontend/src/components/OverviewPage.jsx'],
      ['frontend/src/components/SiteSummaryTable.tsx', 'frontend/src/components/SiteSummaryTable.jsx'],
      ['frontend/src/components/TrendChart.tsx', 'frontend/src/components/TrendChart.jsx'],
      ['frontend/src/components/Chart.tsx', 'frontend/src/components/Chart.jsx'],
      ['frontend/src/components/DataTable.tsx', 'frontend/src/components/DataTable.jsx'],
      ['frontend/src/components/NotificationBell.tsx', 'frontend/src/components/NotificationBell.jsx'],
      ['frontend/src/components/Navbar.tsx', 'frontend/src/components/Navbar.jsx'],
      ['frontend/src/components/AISummaryPanel.tsx', 'frontend/src/components/AISummaryPanel.jsx'],
      ['frontend/src/components/ChartsSection.tsx', 'frontend/src/components/ChartsSection.jsx'],
      ['frontend/src/components/QoQCompareModal.tsx', 'frontend/src/components/QoQCompareModal.jsx'],
      ['frontend/src/components/ReportsView.tsx', 'frontend/src/components/ReportsView.jsx'],
      ['frontend/src/components/EnterpriseInsightCard.tsx', 'frontend/src/components/EnterpriseInsightCard.jsx'],
      ['frontend/src/components/LineageModal.tsx', 'frontend/src/components/LineageModal.jsx'],
      ['frontend/src/components/SheetMappingModal.tsx', 'frontend/src/components/SheetMappingModal.jsx'],
      ['frontend/src/components/ExcelAnalyzer.tsx', 'frontend/src/components/ExcelAnalyzer.jsx'],
      ['frontend/src/components/ReportHistory.tsx', 'frontend/src/components/ReportHistory.jsx'],
      ['frontend/src/components/SiteInspector.tsx', 'frontend/src/components/SiteInspector.jsx'],
      ['frontend/src/components/MFASetup.tsx', 'frontend/src/components/MFASetup.jsx'],
      ['frontend/src/components/DataHealthModal.tsx', 'frontend/src/components/DataHealthModal.jsx'],
      ['frontend/src/components/ScheduleManagerModal.tsx', 'frontend/src/components/ScheduleManagerModal.jsx'],
      ['frontend/src/components/AIChatbot.tsx', 'frontend/src/components/AIChatbot.jsx'],
      ['frontend/src/components/ClientManager.tsx', 'frontend/src/components/ClientManager.jsx'],
      ['frontend/src/components/InventorySyncPage.tsx', 'frontend/src/components/InventorySyncPage.jsx'],
      ['frontend/src/components/VulnerabilitiesPage.tsx', 'frontend/src/components/VulnerabilitiesPage.jsx'],
      ['frontend/src/components/FileUploader.tsx', 'frontend/src/components/FileUploader.jsx'],
      ['frontend/src/hooks/useChatSession.ts', 'frontend/src/hooks/useChatSession.js'],
      ['frontend/src/i18n/index.ts', 'frontend/src/i18n/index.js'],
      ['frontend/src/components/OverviewDashboard.tsx', 'frontend/src/components/OverviewDashboard.jsx'],
      ['frontend/src/App.tsx', 'frontend/src/App.jsx'],
    ];

    for (const [tsRel, legacyRel] of pairs) {
      assert.ok(fs.existsSync(path.join(ROOT_DIR, tsRel)), `Missing TypeScript module: ${tsRel}`);
      assert.equal(
        fs.existsSync(path.join(ROOT_DIR, legacyRel)),
        false,
        `Legacy shadow file should be removed: ${legacyRel}`
      );
    }
  });
});
