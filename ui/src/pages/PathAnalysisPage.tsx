import { MultiPathCard } from '../components/cards/MultiPathCard';
import { NetworkDiscoveryCard } from '../components/cards/NetworkDiscoveryCard';
import { PacketCaptureCard } from '../components/cards/PacketCaptureCard';
import { PathDiscoveryCard } from '../components/cards/PathDiscoveryCard';
import { PathMonitorCard } from '../components/cards/PathMonitorCard';
import { PathMTUCard } from '../components/cards/PathMTUCard';
import { PathAnalysisPreview } from '../components/previews/PathAnalysisPreview';
import { GatedPreview } from '../components/ui/GatedPreview';
import { useAppContext } from '../contexts/AppContext';
import { layout } from '../styles/theme';

/**
 * Discover & Trace — what is on this segment, and how traffic leaves it.
 *
 * Discovery and packet capture sit outside the path-analysis gate on purpose:
 * they are not Pro features, and the last time discovery's only mount was
 * behind this gate a fresh install showed the operator nothing (#2674). Only
 * the trace cards are gated.
 */
export function PathAnalysisPage() {
  const {
    cards,
    loading,
    isWifi,
    currentInterface,
    cardSettings,
    networkDiscovery,
    scanError,
    triggerDeviceScan,
    registerTraceHopHandler,
    registerPathMonitorHandler,
    openSettings,
  } = useAppContext();

  return (
    <>
      <div className={layout.grid.cards}>
        {/* Renders with discovery switched off as well, saying so: hiding it
            was half of #2674 — nothing found and no page saying why. */}
        <NetworkDiscoveryCard
          data={networkDiscovery}
          loading={loading}
          scanError={scanError}
          onScan={triggerDeviceScan}
          discoveryEnabled={cardSettings.networkDiscovery.enabled}
          onOpenSettings={openSettings}
        />
        <PacketCaptureCard defaultInterface={currentInterface} />
      </div>
      <GatedPreview feature="path_analysis" preview={<PathAnalysisPreview />}>
        {(!isWifi || cards.wifi) && (
          <div className={layout.grid.cards}>
            <PathDiscoveryCard
              gateway={cards.gateway?.gateway}
              dnsServer={cards.dns?.servers?.[0] ?? cards.dns?.server}
              onRegisterTraceHandler={registerTraceHopHandler}
            />
            <PathMonitorCard
              defaultTarget={cards.gateway?.gateway ?? ''}
              linkDown={!isWifi && cards.link?.linkUp === false}
              subscribe={registerPathMonitorHandler}
            />
            <MultiPathCard />
            <PathMTUCard />
          </div>
        )}
      </GatedPreview>
    </>
  );
}
