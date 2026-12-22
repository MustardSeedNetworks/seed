/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface TestsSettingsResponse {
  dnsHostname: string;
  dnsServers: DNSServerResponse[];
  pingTargets: PingTargetResponse[];
  tcpPorts: TCPPortResponse[];
  udpPorts: UDPPortResponse[];
  httpEndpoints: HTTPEndpointResponse[];
  rtspEndpoints: RTSPEndpointResponse[];
  dicomEndpoints: DICOMEndpointResponse[];
  hl7Endpoints: HL7EndpointResponse[];
  fhirEndpoints: FHIREndpointResponse[];
  sqlEndpoints: SQLEndpointResponse[];
  fileShareEndpoints: FileShareEndpointResponse[];
  ldapEndpoints: LDAPEndpointResponse[];
  ltiEndpoints: LTIEndpointResponse[];
  opcuaEndpoints: OPCUAEndpointResponse[];
  modbusEndpoints: ModbusEndpointResponse[];
  speedtest: SpeedtestSettingsResponse;
  iperf: IperfSettingsResponse;
  runPerformance: boolean;
  runSpeedtest: boolean;
  runIperf: boolean;
  runDiscovery: boolean;
}
export interface DNSServerResponse {
  address: string;
  enabled: boolean;
}
export interface PingTargetResponse {
  name: string;
  host: string;
  enabled: boolean;
}
export interface TCPPortResponse {
  name: string;
  host: string;
  port: number;
  enabled: boolean;
}
export interface UDPPortResponse {
  name: string;
  host: string;
  port: number;
  enabled: boolean;
}
export interface HTTPEndpointResponse {
  authType: 'none' | 'basic' | 'bearer';
  credentials?: CheckCredentials;
  clearCredentials?: boolean;
  credentialsSet?: boolean;
  name: string;
  url: string;
  expectedStatus: number;
  enabled: boolean;
  bodyMatch?: string;
  bodyMatchIsRegex?: boolean;
  checkSecurityHeaders?: boolean;
  followRedirects?: boolean;
  maxRedirects?: number;
}
export interface CheckCredentials {
  username?: string;
  password?: string;
  bearerToken?: string;
}
export interface RTSPEndpointResponse {
  name: string;
  url: string;
  enabled: boolean;
}
export interface DICOMEndpointResponse {
  name: string;
  host: string;
  port: number;
  calledAe: string;
  callingAe: string;
  enabled: boolean;
}
export interface HL7EndpointResponse {
  name: string;
  host: string;
  port: number;
  sendingApp: string;
  sendingFacility: string;
  receivingApp: string;
  receivingFacility: string;
  enabled: boolean;
}
export interface FHIREndpointResponse {
  authType: 'none' | 'basic' | 'bearer';
  credentials?: CheckCredentials;
  clearCredentials?: boolean;
  credentialsSet?: boolean;
  name: string;
  baseUrl: string;
  enabled: boolean;
}
export interface SQLEndpointResponse {
  name: string;
  driver: string;
  host: string;
  port: number;
  database?: string;
  enabled: boolean;
}
export interface FileShareEndpointResponse {
  name: string;
  protocol: string;
  host: string;
  enabled: boolean;
}
export interface LDAPEndpointResponse {
  name: string;
  host: string;
  port: number;
  useTls: boolean;
  enabled: boolean;
}
export interface LTIEndpointResponse {
  authType: 'none' | 'basic' | 'bearer';
  credentials?: CheckCredentials;
  clearCredentials?: boolean;
  credentialsSet?: boolean;
  name: string;
  launchUrl: string;
  enabled: boolean;
}
export interface OPCUAEndpointResponse {
  name: string;
  endpointUrl: string;
  enabled: boolean;
}
export interface ModbusEndpointResponse {
  name: string;
  host: string;
  port: number;
  unitId: number;
  testRegister: number;
  registerType?: 'holding' | 'input' | 'coil' | 'discrete';
  enabled: boolean;
}
export interface SpeedtestSettingsResponse {
  serverId: string;
  autoRunOnLink: boolean;
}
export interface IperfSettingsResponse {
  autoRunOnLink: boolean;
}
