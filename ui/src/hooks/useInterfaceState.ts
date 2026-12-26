/**
 * The interface the page shows. Ethernet and Wi-Fi each keep the one last shown,
 * so switching between the two goes back to it (#754).
 */

import { useEffect, useRef, useState } from 'react';

export type InterfaceMode = 'ethernet' | 'wifi';

export interface InterfaceState {
  ethernetInterface: string;
  wifiInterface: string;
  currentInterface: string;
  isWifi: boolean;
  currentInterfaceRef: React.MutableRefObject<string>;
  setEthernetInterfaceState: React.Dispatch<React.SetStateAction<string>>;
  setWifiInterfaceState: React.Dispatch<React.SetStateAction<string>>;
  setActiveMode: React.Dispatch<React.SetStateAction<InterfaceMode>>;
}

export function useInterfaceState(): InterfaceState {
  const [ethernetInterface, setEthernetInterfaceState] = useState('');
  const [wifiInterface, setWifiInterfaceState] = useState('');
  const [activeMode, setActiveMode] = useState<InterfaceMode>('ethernet');
  const isWifi = activeMode === 'wifi';
  const currentInterface = isWifi ? wifiInterface : ethernetInterface;

  const currentInterfaceRef = useRef(currentInterface);
  useEffect(() => {
    currentInterfaceRef.current = currentInterface;
  }, [currentInterface]);

  return {
    ethernetInterface,
    wifiInterface,
    currentInterface,
    isWifi,
    currentInterfaceRef,
    setEthernetInterfaceState,
    setWifiInterfaceState,
    setActiveMode,
  };
}
