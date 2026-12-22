/**
 * Server-Sent Events (SSE) Connection Hook
 *
 * Manages SSE connections to the Seed backend for real-time updates.
 * SSE provides a simpler, more reliable alternative to WebSockets for
 * server-to-client streaming.
 *
 * Features:
 * - Automatic connection management with authentication (cookies)
 * - Reconnection, by the browser and after a refusal (openEventStream)
 * - Type-safe message handling
 * - Connection status tracking
 *
 * Advantages over WebSocket:
 * - Simpler protocol (standard HTTP)
 * - Works through HTTP proxies and load balancers
 * - No special upgrade handshake required
 *
 * Usage:
 * ```typescript
 * const { status, reconnect } = useSse({
 *   url: '/api/v1/events',
 *   licensed: hasFeature('live_telemetry'),
 *   onMessage: handleMessage,
 *   onCardUpdate: handleCardUpdate
 * });
 * ```
 */

import { useEffect, useRef, useState } from 'react';
import { type EventStreamState, openEventStream } from '../lib/eventStream';
import { LogComponents, logger } from '../lib/logger';
import {
  parseSseCardUpdate,
  parseSseMessage,
  type SseCardUpdate as SseCardUpdateSchemaType,
  type SseMessage as SseMessageSchemaType,
} from '../schemas/sse';

/** SSE connection status states */
export type SseConnectionStatus =
  | 'connecting' // Attempting to establish connection
  | 'connected' // Successfully connected
  | 'disconnected' // Not connected (intentional or after failure)
  | 'error' // Connection error occurred
  | 'off'; // The licence has no live_telemetry: the stream is not opened (#4149)

/**
 * Base message structure for SSE communication. Re-exports the type
 * derived from the valibot schema in `@/schemas/sse` — adding fields
 * means updating the schema and the type falls out automatically.
 */
export type SseMessage = SseMessageSchemaType;

/**
 * Card update message for real-time UI updates. Re-exports the
 * schema-derived type from `@/schemas/sse`.
 */
export type SseCardUpdate = SseCardUpdateSchemaType;

/** Configuration options for useSse hook */
interface UseSseOptions {
  /** SSE endpoint URL */
  url: string;
  /** Whether the user is authenticated (controls connection behavior) */
  isAuthenticated?: boolean;
  /**
   * Whether the licence includes the stream (`live_telemetry`). Without it
   * the daemon refuses the stream, so it is never opened.
   */
  licensed: boolean;
  /** Callback invoked for general messages */
  onMessage?: (message: SseMessage) => void;
  /** Callback invoked specifically for card update messages */
  onCardUpdate?: (update: SseCardUpdate) => void;
}

const statusOf: Record<EventStreamState, SseConnectionStatus> = {
  connecting: 'connecting',
  open: 'connected',
  closed: 'disconnected',
};

/** Return value from useSse hook */
interface UseSseReturn {
  /** Current connection status */
  status: SseConnectionStatus;
  /** Manually trigger reconnection */
  reconnect: () => void;
}

// Frame-level validation lives in @/schemas/sse via valibot safeParse.
// The hand-rolled isValidMessage / isValidCardUpdate guards that used
// to live here drifted independently from the Go side; the schemas now
// keep the runtime check and the static type in one place.

/**
 * Custom hook for managing SSE connections with automatic reconnection.
 *
 * @param options - SSE configuration options
 * @returns Object containing connection status and reconnect function
 */
export function useSse(options: UseSseOptions): UseSseReturn {
  const { url, onMessage, onCardUpdate } = options;
  const isAuthenticated = options.isAuthenticated ?? true;
  const { licensed } = options;
  const [status, setStatus] = useState<SseConnectionStatus>('disconnected');
  const closeRef = useRef<(() => void) | null>(null);

  // Store callbacks in refs to avoid recreating connect() when callbacks change
  const onMessageRef = useRef(onMessage);
  const onCardUpdateRef = useRef(onCardUpdate);

  // Keep refs up to date with latest callbacks
  useEffect(() => {
    onMessageRef.current = onMessage;
  }, [onMessage]);

  useEffect(() => {
    onCardUpdateRef.current = onCardUpdate;
  }, [onCardUpdate]);

  /**
   * Processes an SSE message and routes it to appropriate handlers.
   */
  const handleSseMessage = (data: string): void => {
    let raw: unknown;
    try {
      raw = JSON.parse(data);
    } catch (error) {
      logger.error(LogComponents.SSE, 'Failed to parse SSE message', error, { data });
      return;
    }

    const message = parseSseMessage(raw);
    if (!message) {
      logger.warn(LogComponents.SSE, 'Invalid SSE envelope', { data });
      return;
    }

    // Handle card update messages specially with per-type validation.
    // The envelope's payload is `unknown` until we narrow it via the
    // card-update schema; dropping invalid card_update frames is
    // safer than dispatching them and crashing the subscriber.
    if (message.type === 'card_update') {
      const update = parseSseCardUpdate(message.payload);
      if (!update) {
        logger.warn(LogComponents.SSE, 'Invalid card_update payload', {
          payloadType: typeof message.payload,
        });
        return;
      }
      if (onCardUpdateRef.current) {
        onCardUpdateRef.current(update);
      }
    }

    // Always invoke general message handler with the validated envelope.
    if (onMessageRef.current) {
      onMessageRef.current(message);
    }
  };

  /**
   * Opens the stream; openEventStream keeps it open.
   *
   * Authentication is handled via httpOnly cookies (sent automatically).
   */
  const connect = (): void => {
    // Don't connect if not authenticated
    if (!isAuthenticated) {
      logger.info(LogComponents.SSE, 'Skipping SSE connection - not authenticated');
      setStatus('disconnected');
      return;
    }
    if (!licensed) {
      setStatus('off');
      return;
    }

    setStatus('connecting');
    closeRef.current = openEventStream(url, {
      on: { message: (event) => handleSseMessage(event.data) },
      onState: (state) => {
        setStatus(statusOf[state]);
        logger.info(LogComponents.SSE, `SSE ${state}`, { url });
      },
    });
  };

  /**
   * Cleanly disconnects the SSE connection.
   */
  const disconnect = (): void => {
    closeRef.current?.();
    closeRef.current = null;
    setStatus('disconnected');
  };

  /**
   * Manually trigger reconnection.
   */
  const reconnect = (): void => {
    disconnect();
    connect();
  };

  // Connect on mount, disconnect on unmount
  useEffect(() => {
    connect();
    return () => disconnect();
  }, [connect, disconnect]);

  return { status, reconnect };
}

export default useSse;
