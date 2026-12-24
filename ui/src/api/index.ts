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
  STEP_UP_HEADER,
  type StepUpPrompt,
  setActionRefusedCallback,
  setSessionExpiredCallback,
  setStepUpPrompt,
  withSession,
} from './client';
