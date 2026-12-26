import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../api/client';
import type { WiFiAirspaceResponse } from '../types/generated/wifi-airspace-response';
import type { WiFiAnomaliesResponse } from '../types/generated/wifi-anomalies-response';
import type { WiFiCaptureResponse } from '../types/generated/wifi-capture-response';
import type { WiFiCaptureStartRequest } from '../types/generated/wifi-capture-start-request';

// Live read endpoints for the Pro-gated Wi-Fi visibility feature. Both poll on a
// short interval so the airspace tree and anomaly stream track the capture loop.
const airspaceEndpoint = '/api/v1/wifi/airspace';
const anomaliesEndpoint = '/api/v1/wifi/anomalies';
const captureEndpoint = '/api/v1/wifi/capture';

// refetchIntervalMs balances freshness against load; the backend evaluates the
// airspace on a similar cadence.
const refetchIntervalMs = 10_000;

export const wifiVisibilityKeys = {
  all: ['wifi-visibility'] as const,
  airspace: () => [...wifiVisibilityKeys.all, 'airspace'] as const,
  anomalies: () => [...wifiVisibilityKeys.all, 'anomalies'] as const,
  capture: () => [...wifiVisibilityKeys.all, 'capture'] as const,
};

/** useWifiAirspace polls the cross-referenced SSID -> AP -> BSSID -> client tree. */
export function useWifiAirspace() {
  return useQuery({
    queryKey: wifiVisibilityKeys.airspace(),
    queryFn: () => api.get<WiFiAirspaceResponse>(airspaceEndpoint),
    refetchInterval: refetchIntervalMs,
  });
}

/** useWifiAnomalies polls the deduped, severity-ranked Wi-Fi anomaly stream. */
export function useWifiAnomalies() {
  return useQuery({
    queryKey: wifiVisibilityKeys.anomalies(),
    queryFn: () => api.get<WiFiAnomaliesResponse>(anomaliesEndpoint),
    refetchInterval: refetchIntervalMs,
  });
}

/** useWifiCapture polls the monitor-mode capture and the cards it can use. */
export function useWifiCapture() {
  return useQuery({
    queryKey: wifiVisibilityKeys.capture(),
    queryFn: () => api.get<WiFiCaptureResponse>(captureEndpoint),
    refetchInterval: refetchIntervalMs,
  });
}

/** useSetWifiCapture starts a capture on the card it is given, or stops it on null. */
export function useSetWifiCapture() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (card: string | null) =>
      card === null
        ? api.post<WiFiCaptureResponse>(`${captureEndpoint}/stop`)
        : api.post<WiFiCaptureResponse>(`${captureEndpoint}/start`, {
            card,
          } satisfies WiFiCaptureStartRequest),
    onSettled: () => queryClient.invalidateQueries({ queryKey: wifiVisibilityKeys.all }),
  });
}
