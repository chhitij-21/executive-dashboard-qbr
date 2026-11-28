// backend/middleware/zodValidate.js
// Runtime Express validation middleware powered by compiled shared/schemas/qbrSchemas.ts contracts.

'use strict';

const fs = require('fs');
const path = require('path');
const { execSync } = require('child_process');

const ROOT_DIR = path.resolve(__dirname, '../..');
const DIST_SCHEMAS_PATH = path.join(ROOT_DIR, 'shared', 'dist', 'schemas', 'qbrSchemas.js');

let _schemas = null;

function getSharedSchemas() {
  if (_schemas) return _schemas;
  if (!fs.existsSync(DIST_SCHEMAS_PATH)) {
    execSync('npx tsc -p tsconfig.shared.json', { cwd: ROOT_DIR, stdio: 'pipe' });
  }
  _schemas = require(DIST_SCHEMAS_PATH);
  return _schemas;
}

function formatZodIssues(zodError) {
  const issues = Array.isArray(zodError?.issues) ? zodError.issues : [];
  return issues.map((issue) => ({
    path: Array.isArray(issue.path) ? issue.path.join('.') : '',
    message: issue.message || 'Invalid value',
    code: issue.code || 'invalid',
  }));
}

function buildValidationErrorPayload(schemaName, result, errorCode = 'VALIDATION_ERROR') {
  const issues = formatZodIssues(result.error);
  const firstMessage = issues[0]?.message || `Validation failed for ${schemaName}`;
  return {
    success: false,
    error: firstMessage,
    code: errorCode,
    issues,
  };
}

function validateBody(schemaName, options = {}) {
  const { errorCode = 'VALIDATION_ERROR' } = options;
  return (req, res, next) => {
    const schemas = getSharedSchemas();
    const schema = schemas[schemaName];
    if (!schema) {
      return next(new Error(`Unknown Zod body schema: ${schemaName}`));
    }
    const parsed = schema.safeParse(req.body || {});
    if (!parsed.success) {
      return res.status(400).json(buildValidationErrorPayload(schemaName, parsed, errorCode));
    }
    req.validatedBody = parsed.data;
    return next();
  };
}

function validateQuery(schemaName, options = {}) {
  const { errorCode = 'VALIDATION_ERROR' } = options;
  return (req, res, next) => {
    const schemas = getSharedSchemas();
    const schema = schemas[schemaName];
    if (!schema) {
      return next(new Error(`Unknown Zod query schema: ${schemaName}`));
    }
    const parsed = schema.safeParse(req.query || {});
    if (!parsed.success) {
      return res.status(400).json(buildValidationErrorPayload(schemaName, parsed, errorCode));
    }
    req.validatedQuery = parsed.data;
    return next();
  };
}

function validateParams(schemaName, options = {}) {
  const { errorCode = 'VALIDATION_ERROR' } = options;
  return (req, res, next) => {
    const schemas = getSharedSchemas();
    const schema = schemas[schemaName];
    if (!schema) {
      return next(new Error(`Unknown Zod params schema: ${schemaName}`));
    }
    const parsed = schema.safeParse(req.params || {});
    if (!parsed.success) {
      return res.status(400).json(buildValidationErrorPayload(schemaName, parsed, errorCode));
    }
    req.validatedParams = parsed.data;
    return next();
  };
}

module.exports = {
  getSharedSchemas,
  validateBody,
  validateQuery,
  validateParams,
};
