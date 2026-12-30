package models

// TrustCert is a certificate that signatures may rely on.
type TrustCert struct {
	Name string `json:"name"`
	DER  []byte `json:"-"`
}
