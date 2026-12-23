import type { HealthCheckRunResponse } from '../types/generated/health-check-run-response';

/**
 * The widest realistic probe results: long check names, FQDN hosts and full
 * URLs, with the failing row configured last in every section, which is where
 * an operator's newest (and most likely broken) check lands.
 */

const LONG_HOST = 'pacs-archive-primary.radiology.east-campus.example-hospital.org';

const PING_PASSING = 'core-router-1.example.org';
const PING_FAILING = `Radiology PACS archive (${LONG_HOST})`;
const TCP_PASSING = 'erp.example.org:443';
const TCP_FAILING = `${LONG_HOST}:11112`;
const UDP_PASSING = 'ntp.example.org:123';
const UDP_FAILING = `${LONG_HOST}:514`;
const HTTP_PASSING = 'https://intranet.example.org/status';
const HTTP_FAILING = `https://${LONG_HOST}/wado-rs/studies`;

const ok = { success: true } as const;
const failed = { success: false, error: `dial tcp ${LONG_HOST}:443: i/o timeout` } as const;

export const HEALTH_CHECK_RESULTS = {
  hasTests: true,
  pingResults: [
    { name: PING_PASSING, latency: 1.4, packetLoss: 0, jitter: 0.2, ...ok },
    {
      name: PING_FAILING,
      latency: 0,
      packetLoss: 100,
      ...failed,
    },
  ],
  tcpResults: [
    { name: TCP_PASSING, latency: 12, ...ok },
    { name: TCP_FAILING, latency: 0, ...failed },
  ],
  udpResults: [
    { name: UDP_PASSING, latency: 3, ...ok },
    { name: UDP_FAILING, latency: 0, ...failed },
  ],
  httpResults: [
    {
      name: HTTP_PASSING,
      latency: 180,
      status: 200,
      dnsLatency: 10,
      tcpConnect: 20,
      tlsLatency: 40,
      ttfbLatency: 90,
      tlsVersion: 'TLS 1.3',
      certDaysLeft: 200,
      certStatus: 'success',
      certExpiry: '2027-04-18',
      certIssuer: 'DigiCert Global G2 TLS RSA SHA256 2020 CA1',
      ...ok,
    },
    { name: HTTP_FAILING, latency: 0, ...failed },
  ],
  enterpriseResults: {
    sqlResults: [
      {
        name: 'Billing database',
        driver: 'postgres',
        host: 'billing-db.example.org',
        port: 5432,
        connectTimeMs: 4,
        queryTimeMs: 2,
        totalTimeMs: 6,
        serverVersion: 'PostgreSQL 17.2 on x86_64-pc-linux-gnu, compiled by gcc 14.2.0',
        ...ok,
      },
      {
        name: 'Radiology information system database',
        driver: 'sqlserver',
        host: LONG_HOST,
        port: 1433,
        connectTimeMs: 0,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
    fileShareResults: [
      {
        name: 'Home directories',
        protocol: 'smb',
        host: 'files.example.org',
        share: 'home',
        connectTimeMs: 8,
        readSpeedMbps: 112.4,
        writeSpeedMbps: 98.1,
        ...ok,
      },
      {
        name: 'Imaging export share',
        protocol: 'nfs',
        host: LONG_HOST,
        share: 'exports/imaging/outbound',
        connectTimeMs: 0,
        ...failed,
      },
    ],
    ldapResults: [
      {
        name: 'Directory',
        host: 'dc01.corp.example.org',
        port: 636,
        useTls: true,
        connectTimeMs: 5,
        bindTimeMs: 3,
        totalTimeMs: 8,
        serverInfo: 'Microsoft Active Directory, forest functional level 2016',
        ...ok,
      },
      {
        name: 'Clinical directory',
        host: LONG_HOST,
        port: 636,
        useTls: true,
        connectTimeMs: 0,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
  },
  videoResults: {
    rtspResults: [
      {
        name: 'Lobby camera',
        url: 'rtsp://cam-lobby.example.org:554/stream1',
        connectTimeMs: 30,
        codec: 'H.264',
        resolution: '1920x1080',
        ...ok,
      },
      {
        name: 'Operating theatre 4 camera',
        url: `rtsp://${LONG_HOST}:554/live/theatre-4/main`,
        connectTimeMs: 0,
        ...failed,
      },
    ],
  },
  medicalResults: {
    dicomResults: [
      {
        name: 'Modality worklist',
        host: 'mwl.example.org',
        port: 104,
        aeTitle: 'SEED_SCU',
        echoTimeMs: 2,
        totalTimeMs: 5,
        serverAeTitle: 'MWL_SCP',
        ...ok,
      },
      {
        name: 'PACS archive',
        host: LONG_HOST,
        port: 11112,
        aeTitle: 'SEED_DIAGNOSTIC_SCU',
        totalTimeMs: 5000,
        ...failed,
      },
    ],
    hl7Results: [
      {
        name: 'ADT feed',
        host: 'hl7-engine.example.org',
        port: 2575,
        totalTimeMs: 15,
        ackCode: 'AA',
        serverVersion: '2.5.1',
        ...ok,
      },
      {
        name: 'Results interface',
        host: LONG_HOST,
        port: 2575,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
    fhirResults: [
      {
        name: 'Patient API',
        baseUrl: 'https://fhir.example.org/r4',
        totalTimeMs: 80,
        fhirVersion: '4.0.1',
        resourceCount: 145,
        serverName: 'HAPI FHIR Server',
        ...ok,
      },
      {
        name: 'Imaging study API',
        baseUrl: `https://${LONG_HOST}/fhir/r4`,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
  },
  educationResults: {
    ltiResults: [
      {
        name: 'Learning platform',
        launchUrl: 'https://lms.example.edu/lti/launch',
        totalTimeMs: 90,
        ltiVersion: '1.3',
        ...ok,
      },
      {
        name: 'Clinical training portal',
        launchUrl: `https://${LONG_HOST}/lti/1.3/launch`,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
  },
  industrialResults: {
    opcuaResults: [
      {
        name: 'Chiller plant',
        endpointUrl: 'opc.tcp://chiller-plc.example.org:4840',
        totalTimeMs: 20,
        securityMode: 'SignAndEncrypt',
        serverState: 'Running',
        productName: 'Siemens SIMATIC S7-1500 OPC UA Server',
        ...ok,
      },
      {
        name: 'Medical gas monitoring',
        endpointUrl: `opc.tcp://${LONG_HOST}:4840/freeopcua/server`,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
    modbusResults: [
      {
        name: 'Generator controller',
        host: 'genset.example.org',
        port: 502,
        unitId: 1,
        totalTimeMs: 6,
        registerValue: 4660,
        ...ok,
      },
      {
        name: 'Isolation room pressure',
        host: LONG_HOST,
        port: 502,
        unitId: 17,
        totalTimeMs: 5000,
        ...failed,
      },
    ],
  },
} satisfies HealthCheckRunResponse;

/** The names of the failing row and the passing row in each section. */
export const HEALTH_CHECK_SECTIONS: { title: string; failing: string; passing: string }[] = [
  { title: 'Ping', failing: PING_FAILING, passing: PING_PASSING },
  { title: 'TCP Ports', failing: TCP_FAILING, passing: TCP_PASSING },
  { title: 'UDP Ports', failing: UDP_FAILING, passing: UDP_PASSING },
  // A passing HTTP row carries its status code after the URL.
  { title: 'HTTP', failing: HTTP_FAILING, passing: `${HTTP_PASSING} (200)` },
  {
    title: 'Database',
    failing: 'Radiology information system database',
    passing: 'Billing database',
  },
  { title: 'File Shares', failing: 'Imaging export share', passing: 'Home directories' },
  { title: 'LDAP', failing: 'Clinical directory', passing: 'Directory' },
  { title: 'RTSP Video', failing: 'Operating theatre 4 camera', passing: 'Lobby camera' },
  { title: 'DICOM', failing: 'PACS archive', passing: 'Modality worklist' },
  { title: 'HL7 MLLP', failing: 'Results interface', passing: 'ADT feed' },
  { title: 'FHIR R4', failing: 'Imaging study API', passing: 'Patient API' },
  { title: 'LTI/LMS', failing: 'Clinical training portal', passing: 'Learning platform' },
  { title: 'OPC-UA', failing: 'Medical gas monitoring', passing: 'Chiller plant' },
  { title: 'Modbus TCP', failing: 'Isolation room pressure', passing: 'Generator controller' },
];
