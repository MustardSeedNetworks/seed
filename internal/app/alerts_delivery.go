package app

// alerts_delivery.go assembles the alert write chain and the escalator over the
// alerts repository (#368, P-B2, ADR-0020), so the composition root wires them
// without reaching into persistence.

import (
	"log/slog"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/condition"
	alertcorrelation "github.com/MustardSeedNetworks/seed/internal/alerts/correlation"
	alertdelivery "github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
	"github.com/MustardSeedNetworks/seed/internal/alerts/escalation"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// NewAlertDelivery returns the delivery Manager and the writer the alert
// pipelines emit through: the alert repository, wrapped in correlation, wrapped
// in delivery. Wrapping the store rather than each pipeline means a pipeline
// added later delivers without being taught to, and wrapping the Manager rather
// than a notifier means the receiver behind it can be changed from Settings
// without rebuilding the chain.
//
// Correlation sits inside delivery: it annotates the alert with the id of the
// earlier alert that probably caused it, and it must do so before the row is
// written, so the cause is on disk and in the delivered payload rather than
// only in the inbox's later reading of it. It is unconditional — the annotation
// is worth having whether or not a receiver is configured.
//
// The Manager exists either way: it is the indirection a later settings write
// re-points, and with no receiver it stores the alert and sends nothing. It is
// pointed at what cfg already says, so a receiver configured in a previous
// session is live from the first alert. A nil cfg (the hand-assembled Server
// several api tests use) has no stored receiver to apply.
func NewAlertDelivery(
	persist *Persistence,
	cfg *config.Config,
	logger *slog.Logger,
) (*alertdelivery.Manager, alertdelivery.Writer) {
	db := persist.handle()
	manager := alertdelivery.NewManager(db.Alerts(), NewAlertNarrator(persist), logger)
	if cfg != nil {
		ApplyAlertReceivers(cfg, manager)
	}
	store := alertcorrelation.WrapWriter(db.Alerts(), alertcorrelation.Config{})
	return manager, alertdelivery.WrapWriter(store, manager)
}

// NewConditionTrackers returns the trackers that hold the open ip.duplicate
// and dhcp.rogue_server alerts: they write through writer, the alert write
// chain, and read and resolve through the alert repository.
func NewConditionTrackers(
	persist *Persistence, writer alertdelivery.Writer,
) (*condition.Tracker, *condition.Tracker) {
	store := persist.handle().Alerts()
	return condition.NewTracker(alerts.RuleIPDuplicate, writer, store),
		condition.NewTracker(alerts.RuleDHCPRogueServer, writer, store)
}

// NewAlertEscalator builds the escalator that re-sends an alert nobody
// acknowledged (P-B2), through manager and on the ladders it holds.
func NewAlertEscalator(
	persist *Persistence,
	manager *alertdelivery.Manager,
	logger *slog.Logger,
) (*escalation.Escalator, error) {
	return escalation.New(escalation.Config{
		Store:   persist.handle().Alerts(),
		Sender:  manager,
		Ladders: manager.Escalations,
		Logger:  logger,
	})
}

// NewAnomalyAlertBridge builds the bridge that raises an alert for each
// instance of an anomaly type that raises alerts, through writer (the chain
// NewAlertDelivery returned), and resolves it on the alerts repository.
func NewAnomalyAlertBridge(
	persist *Persistence,
	writer alertdelivery.Writer,
	logger *slog.Logger,
) (*alertbridge.Bridge, error) {
	return alertbridge.New(writer, persist.handle().Alerts(), logger)
}
