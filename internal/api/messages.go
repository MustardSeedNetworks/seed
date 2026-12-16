package api

//
// This file contains the message types sent to SSE clients for real-time
// updates.
//

// Message represents a broadcast message sent to SSE clients.
//
// All real-time updates use this structure with a type discriminator
// and variable payload. Clients should switch on Type to decode Payload.
type Message struct {
	Type    string `json:"type"`    // Message type identifier
	Payload any    `json:"payload"` // Type-specific data (varies by Type)
}

// CardUpdate represents a dashboard card data update for periodic refreshes.
//
// Card updates are sent via "card_update" messages to refresh specific dashboard
// cards without requiring full page reloads. The Data field contains the complete
// updated state for the identified card.
//
// Multi-interface support (#754): The Interface field identifies which network
// interface the card data pertains to. Clients can filter updates based on their
// selected interface.
type CardUpdate struct {
	CardID    string `json:"cardId"`              // Unique card identifier (e.g., "link", "dns", "gateway")
	Data      any    `json:"data"`                // Complete card data (structure varies by CardID)
	Interface string `json:"interface,omitempty"` // Network interface name (e.g., "eth0", "wlan0")
}
