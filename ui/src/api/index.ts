/**
 * API Module
 *
 * Exports the API client and related utilities for backend communication.
 */
export {
  ApiError,
  api,
  beginSession,
  type CertificateFormat,
  clearCSRFToken,
  downloadCertificate,
  SessionExpiredError,
  setSessionExpiredCallback,
} from './client';
