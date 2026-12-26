package config

// EncryptedPrefix exports encryptedPrefix for testing.
const EncryptedPrefix = encryptedPrefix

// Schema returns the schema field for testing.
func (v *SchemaValidator) Schema() any {
	return v.schema
}
