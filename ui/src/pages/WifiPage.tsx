import { useTranslation } from 'react-i18next';
import { WiFiCard } from '../components/cards/WiFiCard';
import { WifiChannelGraph } from '../components/cards/WiFiChannelGraph';
import { RequireFeature } from '../components/ui/RequireFeature';
import { WiFiAirspaceCard } from '../components/wifi/WiFiAirspaceCard';
import { WiFiAnomaliesCard } from '../components/wifi/WiFiAnomaliesCard';
import { WiFiCaptureCard } from '../components/wifi/WiFiCaptureCard';
import { useAppContext } from '../contexts/AppContext';
import { useUpgradeHint } from '../hooks/useUpgradeHint';
import { useWifiCapture } from '../hooks/useWifiVisibility';
import { CardAbsent, CardGrid } from '../ui/CardGrid';

/**
 * Wi-Fi — Card grid.
 *
 * No rollup: each card carries its own state, and a band above them would
 * only restate whichever one is loudest.
 *
 * Two kinds of conditional membership meet here. A wired interface has no
 * wireless link of its own, which the page says once. The
 * tier-gated cards are absent for a different reason — the licence, not the
 * hardware — and say so, because "this needs a tier you do not have" and
 * "this needs a radio you do not have" have different fixes.
 */
export function WifiPage() {
  const { t } = useTranslation('pages');
  const { cards, loading, isWifi, channelGraphData, channelGraphLoading } = useAppContext();

  const capturing = useWifiCapture().data?.state === 'on';

  /* A capture runs best on a host whose interface is the cable, so its card and
     what it hears are here for a wired interface too. The rest of the page is
     about the selected interface's own link. */
  return (
    <CardGrid>
      {isWifi ? (
        <>
          <WiFiCard data={cards.wifi} loading={loading} visible={true} />
          <WifiChannelGraph data={channelGraphData} loading={channelGraphLoading} visible={true} />
        </>
      ) : (
        <CardAbsent
          id="wireless-data"
          label={t('wifi.wiredLabel')}
          reason={t('wifi.wiredReason')}
        />
      )}
      <WiFiCaptureCard />
      {isWifi || capturing ? <AirspaceCards /> : null}
    </CardGrid>
  );
}

function AirspaceCards() {
  const { t } = useTranslation('pages');
  const upgradeHint = useUpgradeHint('Starter');
  const tierHint = `${t('wifi.tierHint')} ${upgradeHint}`;
  return (
    <>
      {/* Wi-Fi visibility (W5/W6, #2351): live airspace tree + anomaly stream
          from scan results, and from 802.11 management-frame capture when a
          monitor-capable interface feeds it (internal/wifi/visibility). Both
          cards are Starter-gated; the clients in the tree are Pro. */}
      <RequireFeature
        feature="wifi_analysis"
        fallback={<CardAbsent id="airspace" label={t('wifi.airspaceLabel')} reason={tierHint} />}
      >
        <WiFiAirspaceCard />
      </RequireFeature>

      <RequireFeature
        feature="wifi_analysis"
        fallback={
          <CardAbsent
            id="association-anomalies"
            label={t('wifi.anomaliesLabel')}
            reason={tierHint}
          />
        }
      >
        <WiFiAnomaliesCard />
      </RequireFeature>
    </>
  );
}
