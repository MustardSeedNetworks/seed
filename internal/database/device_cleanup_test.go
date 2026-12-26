package database_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/polling"
)

const cleanupDays = 450

// storeMissed stores a device with one open finding that was missed on days days.
func storeMissed(t *testing.T, db *database.DB, id, mac string, days int) {
	t.Helper()
	execSQL(t, db, `INSERT OR IGNORE INTO device_networks (id, prefix, gateway_mac)
		VALUES (1, '192.0.2.0/24', '02:00:00:00:00:AA')`)
	execSQL(t, db, `INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen, network_id, missed_days,
			heard_over_ipv4)
		VALUES (?, '192.0.2.9', ?, '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1, ?, 1)`, id, mac, days)
	execSQL(t, db, `INSERT INTO device_vulnerabilities (device_id, cve_id, severity, status, detected_at)
		VALUES (?, 'CVE-2025-1', 'high', 'new', '2025-01-01T00:00:00Z')`, id)
	execSQL(t, db, `INSERT INTO vulnerability_status_history (vulnerability_id, from_status, to_status, changed_at)
		SELECT id, 'new', 'new', '2025-01-01T00:00:00Z' FROM device_vulnerabilities WHERE device_id = ?`, id)
}

func execSQL(t *testing.T, db *database.DB, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(t.Context(), query, args...)
	require.NoError(t, err)
}

func deleteMissed(t *testing.T, db *database.DB) int64 {
	t.Helper()
	deleted, err := db.Devices().DeleteMissed(t.Context(), cleanupDays, time.Now())
	require.NoError(t, err)
	return deleted
}

func TestADeviceGoesOnTheDayThePeriodIsOver(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, liveMAC, liveMAC, cleanupDays-1)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays)

	require.Equal(t, int64(1), deleteMissed(t, db))
	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM devices WHERE id = '`+liveMAC+`'`))
	for _, table := range []string{"devices", "device_vulnerabilities", "vulnerability_status_history", "device_networks"} {
		require.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM "+table), table)
	}
	var details string
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT new_value_json FROM audit_log WHERE action = 'devices.expired'`).Scan(&details))
	require.JSONEq(t, `{"deleted":1,"scanDaysNotHeard":450,"keptNetworkNotKnown":0,"keptLinkLocalNotKnown":0}`, details)

	require.Zero(t, deleteMissed(t, db))
	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM audit_log WHERE action = 'devices.expired'`))
}

func TestTheScanDaysOfANetworkGoWithItsLastDevice(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays)
	execSQL(t, db, `INSERT INTO device_scan_days VALUES (1, '2026-01-01')`)
	require.Equal(t, int64(1), deleteMissed(t, db))
	require.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM device_scan_days"))
}

func TestDevicesThatStay(t *testing.T) {
	t.Parallel()
	const judge = `INSERT INTO vulnerability_status_history
		(vulnerability_id, from_status, to_status, actor, changed_at)
		SELECT id, 'new', 'acknowledged', 'alice', '2025-02-01T00:00:00Z' FROM device_vulnerabilities`
	const move = `INSERT INTO vulnerability_status_history
		(vulnerability_id, from_status, to_status, reason, changed_at)
		SELECT id, 'acknowledged', 'resolved', 'moved to ` + liveMAC + `', '2025-03-01T00:00:00Z'
		FROM device_vulnerabilities`
	const alert = `INSERT INTO alerts (type, severity, title, message, source, metadata_json, created_at)
		VALUES ('security', 'warning', 't', 'm', '%s', '%s', '2025-02-01T00:00:00Z')`
	const other = `INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen)
		VALUES ('` + liveMAC + `', '192.0.2.9', '` + liveMAC + `', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`
	const same = `INSERT INTO device_vulnerabilities (device_id, cve_id, severity, status, detected_at)
		VALUES ('` + liveMAC + `', '%s', 'high', 'acknowledged', '2025-01-01T00:00:00Z')`
	const judgeSame = `INSERT INTO vulnerability_status_history
		(vulnerability_id, from_status, to_status, actor, changed_at)
		SELECT id, 'new', 'acknowledged', 'alice', '2025-02-01T00:00:00Z'
		FROM device_vulnerabilities WHERE device_id = '` + liveMAC + `'`
	const target = `INSERT INTO polling_targets (id, name, ip_address, created_at, updated_at) VALUES ('t1', 'n', '%s', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`
	const foundTarget = `UPDATE polling_targets SET found = 1`
	const onNetwork = `UPDATE polling_targets SET network_prefix = '192.0.2.0/24', network_gateway_mac = 'none'`
	const sshCredential = `INSERT INTO device_credentials (id, client_id, name, kind, ssh_user, ssh_password_enc,
		created_at, updated_at) VALUES ('c1', 'default', 'n', 'ssh', 'u', CAST('enc:v1:x' AS BLOB), 't', 't')`
	const configTarget = `INSERT INTO device_config_targets (id, client_id, name, host, port, platform,
		credentials_id, created_at, updated_at) VALUES ('t1', 'default', 'n', '%s', 22, 'cisco-ios', 'c1', 't', 't')`
	const winrmCredential = `INSERT INTO device_credentials (id, client_id, name, kind, winrm_user,
		winrm_password_enc, created_at, updated_at) VALUES ('c1', 'default', 'n', 'winrm', 'u',
		CAST('enc:v1:x' AS BLOB), 't', 't')`
	const wmiTarget = `INSERT INTO wmi_targets (id, client_id, name, host, port, credentials_id, created_at,
		updated_at) VALUES ('t1', 'default', 'n', '%s', 5986, 'c1', 't', 't')`
	const named = `UPDATE devices SET hostname = 'Core.example.net'`
	const own6 = `INSERT INTO device_ipv6_addresses VALUES ('` + quietMAC + `', 'fe80::9', '2025-02-01T00:00:00Z', '2025-02-01T00:00:00Z')`
	const note = `UPDATE device_vulnerabilities SET notes = 'known, see the ticket'`
	for name, tt := range map[string]struct {
		change []string
		goes   bool
	}{
		"nothing keeps it":           {nil, true},
		"its class":                  {[]string{`INSERT INTO device_authorizations VALUES ('` + quietMAC + `', 'authorized', 'alice', '2025-02-01T00:00:00Z')`}, false},
		"an alert":                   {[]string{`INSERT INTO alerts (device_id, type, severity, title, message, created_at) VALUES ('` + quietMAC + `', 'x', 'warning', 't', 'm', '2025-02-01T00:00:00Z')`}, false},
		"an alert's source":          {[]string{fmt.Sprintf(alert, strings.ToLower(quietMAC), "")}, false},
		"an alert's address":         {[]string{fmt.Sprintf(alert, "192.0.2.9", "{}")}, false},
		"an alert's port":            {[]string{fmt.Sprintf(alert, "192.0.2.9:49152", "")}, false},
		"an alert's IPv6 port":       {[]string{`UPDATE devices SET ip_address = 'fe80::9'`, fmt.Sprintf(alert, "[FE80::9]:162", "")}, false},
		"an alert's other IPv6":      {[]string{own6, fmt.Sprintf(alert, "fe80::9", "")}, false},
		"with a port and a zone":     {[]string{own6, fmt.Sprintf(alert, "[fe80::9%en0]:162", "")}, false},
		"with a zone":                {[]string{own6, fmt.Sprintf(alert, "fe80::9%en0", "")}, false},
		"another one's IPv6":         {[]string{own6, fmt.Sprintf(alert, "[fe80::99]:162", "")}, true},
		"another one's port":         {[]string{fmt.Sprintf(alert, "192.0.2.99:162", "")}, true},
		"an alert's subject":         {[]string{fmt.Sprintf(alert, "x", `{"subjectId":"`+quietMAC+`"}`)}, false},
		"another one's alert":        {[]string{fmt.Sprintf(alert, liveMAC, `{"subjectId":"x"}`)}, true},
		"its polling target's":       {[]string{`INSERT INTO polling_targets (id, name, ip_address, created_at, updated_at) VALUES ('t1', 'n', '192.0.2.9', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`, fmt.Sprintf(alert, "t1", "")}, false},
		"a polling target":           {[]string{fmt.Sprintf(target, "192.0.2.9")}, false},
		"a polling target over IPv6": {[]string{own6, fmt.Sprintf(target, "FE80::9")}, false},
		"a polling target, spaces":   {[]string{fmt.Sprintf(target, " 192.0.2.9\t")}, false},
		"one over IPv6 in brackets":  {[]string{own6, fmt.Sprintf(target, " [fe80::9]")}, false},
		"a configuration backup":     {[]string{sshCredential, fmt.Sprintf(configTarget, "192.0.2.9")}, false},
		"one over IPv6, spelled out": {[]string{own6, sshCredential, fmt.Sprintf(configTarget, "FE80:0:0:0::9")}, false},
		"another one's backup":       {[]string{sshCredential, fmt.Sprintf(configTarget, "192.0.2.99")}, true},
		"a backup by its name":       {[]string{named, sshCredential, fmt.Sprintf(configTarget, "CORE.example.net")}, false},
		"a backup by a longer name":  {[]string{named, sshCredential, fmt.Sprintf(configTarget, "core.example.net.au")}, true},
		"a backup, a final dot":      {[]string{named, sshCredential, fmt.Sprintf(configTarget, "core.example.net.")}, false},
		"an inventory, a final dot":  {[]string{named, winrmCredential, fmt.Sprintf(wmiTarget, "core.example.net.")}, false},
		"a target, a final dot":      {[]string{named, fmt.Sprintf(target, "core.example.net.")}, false},
		"a target, a dot and a port": {[]string{named, fmt.Sprintf(target, "core.example.net.:161")}, false},
		"a device's final dot":       {[]string{`UPDATE devices SET hostname = 'core.example.net.'`, fmt.Sprintf(target, "core.example.net")}, false},
		"a target in capitals":       {[]string{named, fmt.Sprintf(target, "CORE.EXAMPLE.NET")}, false},
		"an inventory in capitals":   {[]string{named, winrmCredential, fmt.Sprintf(wmiTarget, "CORE.EXAMPLE.NET")}, false},
		"another one's, a zone":      {[]string{own6, fmt.Sprintf(target, "fe80::1%eth0")}, true},
		"its target with a zone":     {[]string{own6, fmt.Sprintf(target, "fe80::9%eth0")}, false},
		"a backup by a short name":   {[]string{named, sshCredential, fmt.Sprintf(configTarget, "core")}, true},
		"an inventory by its name":   {[]string{named, winrmCredential, fmt.Sprintf(wmiTarget, "core.example.net")}, false},
		"a polling target by name":   {[]string{named, fmt.Sprintf(target, "core.example.net:161")}, false},
		"a target without a host":    {[]string{fmt.Sprintf(target, " ")}, true},
		"a polling target's port":    {[]string{fmt.Sprintf(target, "192.0.2.9:161")}, false},
		"one over IPv6 with a port":  {[]string{own6, fmt.Sprintf(target, "[fe80::9%en0]:161")}, false},
		"a target with zeros":        {[]string{fmt.Sprintf(target, "192.000.02.009")}, false},
		"a Windows inventory":        {[]string{winrmCredential, fmt.Sprintf(wmiTarget, "192.0.2.9")}, false},
		"an inventory over IPv6":     {[]string{own6, winrmCredential, fmt.Sprintf(wmiTarget, "fe80::9")}, false},
		"another one's inventory":    {[]string{winrmCredential, fmt.Sprintf(wmiTarget, "192.0.2.99")}, true},
		"a target a scan added":      {[]string{fmt.Sprintf(target, "192.0.2.9"), foundTarget}, false},
		"one with its network":       {[]string{fmt.Sprintf(target, "192.0.2.9"), foundTarget, onNetwork}, true},
		"another one's target":       {[]string{fmt.Sprintf(target, "192.0.2.99")}, true},
		"a damaged alert":            {[]string{fmt.Sprintf(alert, "x", `{"subjectId":`)}, true},
		"a damaged alert and one that names it": {[]string{
			fmt.Sprintf(alert, "x", `{"subjectId":`), fmt.Sprintf(alert, "x", `{"subjectId":"`+quietMAC+`"}`),
		}, false},
		"a stored address in capitals": {[]string{strings.Replace(own6, "fe80", "FE80", 1), fmt.Sprintf(alert, "fe80::9", "")}, false},
		"a note":                       {[]string{note}, false},
		"a judged finding":             {[]string{judge}, false},
		"judged again":                 {[]string{judge, move, judge}, false},
		"moved with a note":            {[]string{note, judge, move}, false},
		"judged here only":             {[]string{judge, move, other, fmt.Sprintf(same, "CVE-2025-1")}, false},
		"another one there":            {[]string{judge, move, other, fmt.Sprintf(same, "CVE-2025-2"), judgeSame}, false},
		"judged there as well":         {[]string{judge, move, other, fmt.Sprintf(same, "CVE-2025-1"), judgeSame}, true},
		"network not known":            {[]string{`UPDATE devices SET network_id = NULL`}, false},
		"class of another one":         {[]string{`INSERT INTO device_authorizations VALUES ('` + liveMAC + `', 'authorized', 'alice', '2025-02-01T00:00:00Z')`}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := dbtest.Open(t)
			storeMissed(t, db, quietMAC, quietMAC, 10*cleanupDays)
			for _, change := range tt.change {
				execSQL(t, db, change)
			}
			require.Equal(t, tt.goes, deleteMissed(t, db) == 1)
		})
	}
}

// The device is younger than its target then, so the target has to know it by its network
// and its MAC address.
func TestATargetFindsItsDeviceAgain(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays)
	before := polling.Network{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:AA"}
	target := &polling.Target{
		ClientID: database.DefaultClientID, Name: "n", IPAddress: "192.0.2.9", Found: true,
	}
	require.NoError(t, db.PollingTargets().Create(t.Context(), target))
	hear := func(network polling.Network) bool {
		took, err := db.PollingTargets().SetNetwork(
			t.Context(), database.DefaultClientID, target.IPAddress, quietMAC, network)
		require.NoError(t, err)
		return took
	}
	require.True(t, hear(before))
	require.Equal(t, int64(1), deleteMissed(t, db))

	require.NoError(t, db.Devices().Create(t.Context(), &database.Device{
		IPAddress: target.IPAddress, MACAddress: quietMAC, FirstSeen: time.Now().Add(time.Hour),
	}))
	newRouter := polling.Network{Prefix: before.Prefix, GatewayMAC: "02:00:00:00:00:BB"}
	require.True(t, hear(newRouter))
	kept, err := db.PollingTargets().ListAll(t.Context(), database.DefaultClientID)
	require.NoError(t, err)
	require.Len(t, kept, 1)
	require.Equal(t, newRouter, kept[0].Network)
}

func TestATargetThatAPersonEditedKeepsItsDevice(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays)
	target := &polling.Target{
		ClientID: database.DefaultClientID, Name: "n", IPAddress: "192.0.2.9", Found: true, DeviceMAC: quietMAC,
		Network: polling.Network{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:AA"},
	}
	require.NoError(t, db.PollingTargets().Create(t.Context(), target))
	target.Name = "core switch"
	require.NoError(t, db.PollingTargets().Update(t.Context(), database.DefaultClientID, target))
	require.Zero(t, deleteMissed(t, db))
}

// A device was heard first without its MAC address and then with it.
func TestTheRecordWithoutAMACAddressGoes(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, "an id", "", cleanupDays)
	storeMissed(t, db, liveMAC, liveMAC, 0)
	execSQL(t, db, `INSERT INTO device_authorizations VALUES ('', 'authorized', 'alice', '2025-02-01T00:00:00Z')`)
	require.Equal(t, int64(1), deleteMissed(t, db))
	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM devices WHERE id = '`+liveMAC+`'`))
	require.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM device_vulnerabilities"))
}

// The same by sweeps: the ping answers before the system's table has the MAC address.
func TestSweepsLeaveOnlyTheRecordWithTheMACAddress(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	network := discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:AA"}
	start := time.Now().AddDate(0, 0, -cleanupDays-1)
	for day := range cleanupDays + 1 {
		mac, at := liveMAC, start.AddDate(0, 0, day)
		if day == 0 {
			mac = ""
		}
		require.NoError(t, db.Devices().RecordSweep(t.Context(), database.DeviceSweep{
			At: at, Covered: []discovery.DeviceNetwork{network},
			Devices: []database.SweptDevice{{
				Heard: true,
				Device: database.Device{
					ID: mac, MACAddress: mac, IPAddress: "192.0.2.9", LastSeen: at,
					Place: discovery.Place{Network: network},
				},
			}},
		}))
		if day == cleanupDays-1 {
			require.Zero(t, deleteMissed(t, db))
			require.Equal(t, 2, countRows(t, db, "SELECT COUNT(*) FROM devices"))
		}
	}
	require.Equal(t, int64(1), deleteMissed(t, db))
	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM devices WHERE mac_address = '`+liveMAC+`'`))
}

// A device had an IPv4 address once. While it answers over IPv6 it stays, and goes when
// it is silent there too.
func TestADeviceThatUsesOnlyIPv6StaysWhileItIsThere(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	network := discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:AA"}
	now := time.Now().AddDate(0, 0, -4*cleanupDays)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays-1)
	execSQL(t, db, `UPDATE devices SET last_seen = '2020-01-01T00:00:00Z'`) // before the sweeps
	var gone []string
	sweep := func(devices ...database.SweptDevice) {
		now = now.AddDate(0, 0, 1)
		require.NoError(t, db.Devices().RecordSweep(t.Context(), database.DeviceSweep{
			At: now, Covered: []discovery.DeviceNetwork{network}, Devices: devices, LinkLocalGone: gone,
		}))
	}
	for range cleanupDays + 1 {
		sweep(database.SweptDevice{
			Heard: true, Hearing: discovery.Hearing{IPv6Only: true},
			Device: database.Device{ID: quietMAC, MACAddress: quietMAC, LastSeen: now},
		})
	}
	for range cleanupDays + 1 {
		sweep()
	}
	require.Zero(t, deleteMissed(t, db), "it may be at another address")
	gone = []string{quietMAC}
	for range cleanupDays {
		require.Zero(t, deleteMissed(t, db))
		sweep()
	}
	require.Equal(t, int64(1), deleteMissed(t, db))
}

// storeMany stores devices, each with findings, that are to be deleted.
func storeMany(t *testing.T, db *database.DB, devices, findings int) {
	t.Helper()
	storeMissed(t, db, quietMAC, quietMAC, 0)
	const count = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?1) `
	execSQL(t, db, count+`INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id, missed_days)
		SELECT 'd' || i, '192.0.2.8', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1, 450 FROM n`, devices)
	execSQL(t, db, count+`INSERT INTO device_vulnerabilities (device_id, cve_id, severity, status, detected_at)
		SELECT d.id, 'CVE-' || i, 'high', 'new', '2025-01-01T00:00:00Z' FROM n, devices d WHERE d.missed_days > 0`, findings)
}

func TestSavesGoOnWhileManyDevicesAreDeleted(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMany(t, db, 2500, 5)
	var left []int
	deleted, err := db.Devices().DeleteMissedStepwise(t.Context(), cleanupDays, time.Now(), func() {
		execSQL(t, db, `UPDATE devices SET hostname = hostname || 'x' WHERE id = ?`, quietMAC)
		left = append(left, countRows(t, db, "SELECT COUNT(*) FROM devices"))
	})
	require.NoError(t, err)
	require.Equal(t, int64(2500), deleted)
	require.Equal(t, []int{1501, 501, 1}, left)
	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM audit_log WHERE action = 'devices.expired'`))
}

func TestAStopKeepsTheAuditEntryRight(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMany(t, db, 2500, 1)
	execSQL(t, db, `INSERT INTO devices (id, ip_address, first_seen, last_seen) VALUES
		('no network', '192.0.2.7', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z'),
		('no network, heard lately', '192.0.2.6', '2025-01-01T00:00:00Z', ?)`, time.Now().UTC().Format(time.RFC3339))
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	deleted, err := db.Devices().DeleteMissedStepwise(ctx, cleanupDays, time.Now(), stop)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, int64(1000), deleted)
	require.Equal(t, 1503, countRows(t, db, "SELECT COUNT(*) FROM devices"))
	var details string
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT new_value_json FROM audit_log WHERE action = 'devices.expired'`).Scan(&details))
	require.JSONEq(
		t,
		`{"deleted":1000,"scanDaysNotHeard":450,"keptNetworkNotKnown":1,"keptLinkLocalNotKnown":0}`,
		details,
	)
}

// The count alone deletes nothing.
func TestTheClockHasToAgree(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	for lastSeen, goes := range map[string]bool{
		now.AddDate(0, 0, -cleanupDays-1).Format(time.RFC3339): true,
		now.AddDate(0, 0, -cleanupDays+1).Format(time.RFC3339): false,
		now.AddDate(1, 0, 0).Format(time.RFC3339):              false,
		"yesterday": false,
		"":          false,
	} {
		db := dbtest.Open(t)
		storeMissed(t, db, quietMAC, quietMAC, 10*cleanupDays)
		execSQL(t, db, `UPDATE devices SET last_seen = ?`, lastSeen)
		execSQL(t, db, `UPDATE devices SET missed_days = ?`, 10*cleanupDays) // a trigger set it back
		deleted, err := db.Devices().DeleteMissed(t.Context(), cleanupDays, now)
		require.NoError(t, err)
		require.Equal(t, goes, deleted == 1, "last heard at %q", lastSeen)
	}
}

func TestANetworkStaysWhileNoDeviceIsDeleted(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays)
	execSQL(
		t,
		db,
		`INSERT INTO device_networks (id, prefix, gateway_mac) VALUES (2, '192.0.2.0/24', '02:00:00:00:00:BB')`,
	)
	execSQL(t, db, `UPDATE devices SET missed_days = 0`)
	require.Zero(t, deleteMissed(t, db))
	require.Equal(t, 2, countRows(t, db, "SELECT COUNT(*) FROM device_networks"))
	execSQL(t, db, `UPDATE devices SET missed_days = ?`, cleanupDays)
	require.Equal(t, int64(1), deleteMissed(t, db))
	require.Zero(t, countRows(t, db, "SELECT COUNT(*) FROM device_networks"))
}

func TestAWrongClockAndALongPauseDeleteNothing(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	clean := func() {
		t.Helper()
		deleted, err := s.db.Devices().DeleteMissed(t.Context(), cleanupDays, s.now)
		require.NoError(t, err)
		require.Zero(t, deleted)
	}
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	right := s.now
	s.now = right.AddDate(2, 0, 0) // the clock is ahead, or Seed was off
	clean()
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	clean()
	s.now = right.Add(24 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	clean()
	require.Equal(t, 2, s.missed(quietMAC))
}

func TestOldScanDaysGo(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	now := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	storeMissed(t, db, quietMAC, quietMAC, 0)
	first := now.AddDate(0, 0, -cleanupDays).Format(time.DateOnly)
	execSQL(t, db, `INSERT INTO device_scan_days VALUES (1, ?1), (1, date(?1, '-1 day'))`, first)
	_, err := db.Devices().DeleteMissed(t.Context(), cleanupDays, now)
	require.NoError(t, err)
	var left string
	require.NoError(t, db.QueryRow(t.Context(), `SELECT group_concat(day) FROM device_scan_days`).Scan(&left))
	require.Equal(t, first, left)
}

// The audit entry says how many stay only because Seed never learned the address that a
// device keeps while it is there.
func TestTheAuditEntryCountsThoseWithoutALinkLocalAddress(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	storeMissed(t, db, quietMAC, quietMAC, cleanupDays)
	for id, addresses := range map[string][]string{
		"none known": {}, "global only": {"2001:db8::1", "2001:db8::2"}, "both": {"2001:db8::3", "fe80::3"},
		"over IPv4": {"2001:db8::4"}, "lately": {"2001:db8::5"},
	} {
		execSQL(t, db, `INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id)
			VALUES (?, '192.0.2.8', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1)`, id)
		for _, address := range addresses {
			execSQL(t, db, `INSERT INTO device_ipv6_addresses
				VALUES (?, ?, '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')`, id, address)
		}
	}
	execSQL(t, db, `UPDATE devices SET heard_over_ipv4 = 1 WHERE id = 'over IPv4'`)
	execSQL(t, db, `UPDATE devices SET last_seen = ? WHERE id = 'lately'`, time.Now().UTC().Format(time.RFC3339))
	require.Equal(t, int64(1), deleteMissed(t, db))
	var kept int
	require.NoError(t, db.QueryRow(
		t.Context(),
		`SELECT new_value_json ->> 'keptLinkLocalNotKnown' FROM audit_log WHERE action = 'devices.expired'`,
	).Scan(&kept))
	require.Equal(t, 2, kept)
}

func TestCountsTheDevicesThatNobodyChecks(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	none, err := db.Devices().CountNotChecked(t.Context(), time.Now())
	require.NoError(t, err)
	require.Zero(t, none)

	execSQL(t, db, `INSERT INTO device_networks (id, prefix, gateway_mac) VALUES
		(1, '192.0.2.0/24', '02:00:00:00:00:AA'), (2, '192.0.2.0/24', '02:00:00:00:00:BB')`)
	execSQL(t, db, `INSERT INTO device_scan_days VALUES (1, '2026-06-02'), (2, '2026-05-31')`)
	for id, d := range map[string]struct {
		network          any
		heard, missedDay any
		ipv6             string
	}{
		"heard since":                {1, "2026-06-01T00:00:00Z", nil, ""},
		"missed since":               {1, "2025-01-01T00:00:00Z", "2026-06-01", ""},
		"not asked":                  {1, "2025-01-01T00:00:00Z", "2026-05-31", "fe80::1"},
		"not asked, never missed":    {1, "2025-01-01T00:00:00Z", nil, "fe80::1"},
		"link-local not known":       {1, "2025-01-01T00:00:00Z", nil, "2001:db8::1"},
		"network not scanned":        {2, "2025-01-01T00:00:00Z", "2026-05-31", ""},
		"network gone, heard lately": {2, "2026-06-01T08:00:00Z", nil, ""},
		"network not known":          {nil, "2025-01-01T00:00:00Z", nil, ""},
		"not known, heard lately":    {nil, "2026-06-01T08:00:00Z", nil, ""},
	} {
		execSQL(t, db, `INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id, missed_on)
			VALUES (?1, '192.0.2.9', ?2, ?2, ?3, ?4)`, id, d.heard, d.network, d.missedDay)
		if d.ipv6 != "" {
			execSQL(t, db, `INSERT INTO device_ipv6_addresses VALUES (?1, ?2, ?3, ?3)`, id, d.ipv6, d.heard)
		}
	}
	execSQL(t, db, `INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id, heard_over_ipv4)
		VALUES ('ARP heard it last', '192.0.2.8', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1, 1)`)
	got, err := db.Devices().CountNotChecked(t.Context(), time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, database.DevicesNotChecked{
		NetworkNotKnown: 1, NetworkNotScanned: 1, LinkLocalNotKnown: 1, NotAsked: 3,
	}, got)
}
