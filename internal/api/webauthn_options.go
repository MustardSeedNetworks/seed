package api

import (
	"encoding/base64"

	"github.com/go-webauthn/webauthn/protocol"
)

// The passkey ceremony options in the WebAuthn JSON serialization: every
// binary field is base64url without padding, and the browser decodes them to
// ArrayBuffers before calling navigator.credentials. go-webauthn builds the
// options under foundation/pkg/passkey's policy; these transport types publish
// exactly the members it fills, so the schema carries no `any` user handle or
// open extension map. TestWebAuthnOptionsMatchLibraryWire fails if the library
// or the policy starts sending a member these types drop.

// WebAuthnCreationOptionsResponse is the body of POST
// /auth/webauthn/register/begin, passed to navigator.credentials.create().
type WebAuthnCreationOptionsResponse struct {
	PublicKey WebAuthnCreationOptions `json:"publicKey"`
}

// WebAuthnCreationOptions is PublicKeyCredentialCreationOptions.
type WebAuthnCreationOptions struct {
	RP                     WebAuthnRelyingParty           `json:"rp"`
	User                   WebAuthnUserEntity             `json:"user"`
	Challenge              string                         `json:"challenge"`
	PubKeyCredParams       []WebAuthnCredentialParameter  `json:"pubKeyCredParams"`
	TimeoutMs              int                            `json:"timeout"`
	ExcludeCredentials     []WebAuthnCredentialDescriptor `json:"excludeCredentials,omitempty"`
	AuthenticatorSelection WebAuthnAuthenticatorSelection `json:"authenticatorSelection"`
	Attestation            string                         `json:"attestation"                  jsonschema:"enum=none"`
}

// WebAuthnRelyingParty names the relying party; id is the RP ID (a hostname).
type WebAuthnRelyingParty struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// WebAuthnUserEntity is the account the credential is created for; id is the
// stable user handle, not the username.
type WebAuthnUserEntity struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	ID          string `json:"id"`
}

// WebAuthnCredentialParameter is one acceptable key type, by COSE algorithm.
type WebAuthnCredentialParameter struct {
	Type string `json:"type" jsonschema:"enum=public-key"`
	Alg  int    `json:"alg"`
}

// WebAuthnCredentialDescriptor names a credential the account already holds.
// Registration lists them as excludeCredentials, so an authenticator that holds
// one refuses to create a second for the same account instead of replacing it.
type WebAuthnCredentialDescriptor struct {
	Type       string   `json:"type"                 jsonschema:"enum=public-key"`
	ID         string   `json:"id"`
	Transports []string `json:"transports,omitempty" jsonschema:"enum=usb,enum=nfc,enum=ble,enum=smart-card,enum=hybrid,enum=internal"`
}

// WebAuthnAuthenticatorSelection asks for a discoverable credential that
// verifies the user, so sign-in needs no username.
type WebAuthnAuthenticatorSelection struct {
	RequireResidentKey bool   `json:"requireResidentKey"`
	ResidentKey        string `json:"residentKey"        jsonschema:"enum=required"`
	UserVerification   string `json:"userVerification"   jsonschema:"enum=required"`
}

// WebAuthnRequestOptionsResponse is the body of POST
// /auth/webauthn/login/begin, passed to navigator.credentials.get().
type WebAuthnRequestOptionsResponse struct {
	PublicKey WebAuthnRequestOptions `json:"publicKey"`
}

// WebAuthnRequestOptions is PublicKeyCredentialRequestOptions. It names no
// credentials: the browser offers whichever passkey it holds for the RP.
type WebAuthnRequestOptions struct {
	Challenge        string `json:"challenge"`
	TimeoutMs        int    `json:"timeout"`
	RPID             string `json:"rpId"`
	UserVerification string `json:"userVerification" jsonschema:"enum=required"`
}

// newWebAuthnCreationOptions publishes go-webauthn's creation options. The
// user handle is passed in rather than read back from the library's untyped
// UserEntity.ID.
func newWebAuthnCreationOptions(c *protocol.CredentialCreation, userHandle []byte) WebAuthnCreationOptionsResponse {
	o := c.Response
	params := make([]WebAuthnCredentialParameter, 0, len(o.Parameters))
	for _, p := range o.Parameters {
		params = append(params, WebAuthnCredentialParameter{Type: string(p.Type), Alg: int(p.Algorithm)})
	}
	selection := o.AuthenticatorSelection
	return WebAuthnCreationOptionsResponse{PublicKey: WebAuthnCreationOptions{
		RP: WebAuthnRelyingParty{Name: o.RelyingParty.Name, ID: o.RelyingParty.ID},
		User: WebAuthnUserEntity{
			Name:        o.User.Name,
			DisplayName: o.User.DisplayName,
			ID:          base64.RawURLEncoding.EncodeToString(userHandle),
		},
		Challenge:          o.Challenge.String(),
		PubKeyCredParams:   params,
		TimeoutMs:          o.Timeout,
		ExcludeCredentials: newWebAuthnDescriptors(o.CredentialExcludeList),
		AuthenticatorSelection: WebAuthnAuthenticatorSelection{
			RequireResidentKey: selection.RequireResidentKey != nil && *selection.RequireResidentKey,
			ResidentKey:        string(selection.ResidentKey),
			UserVerification:   string(selection.UserVerification),
		},
		Attestation: string(o.Attestation),
	}}
}

func newWebAuthnDescriptors(list []protocol.CredentialDescriptor) []WebAuthnCredentialDescriptor {
	if len(list) == 0 {
		return nil
	}
	out := make([]WebAuthnCredentialDescriptor, 0, len(list))
	for _, d := range list {
		var transports []string
		for _, t := range d.Transport {
			transports = append(transports, string(t))
		}
		out = append(out, WebAuthnCredentialDescriptor{
			Type:       string(d.Type),
			ID:         d.CredentialID.String(),
			Transports: transports,
		})
	}
	return out
}

// newWebAuthnRequestOptions publishes go-webauthn's assertion options.
func newWebAuthnRequestOptions(a *protocol.CredentialAssertion) WebAuthnRequestOptionsResponse {
	o := a.Response
	return WebAuthnRequestOptionsResponse{PublicKey: WebAuthnRequestOptions{
		Challenge:        o.Challenge.String(),
		TimeoutMs:        o.Timeout,
		RPID:             o.RelyingPartyID,
		UserVerification: string(o.UserVerification),
	}}
}
