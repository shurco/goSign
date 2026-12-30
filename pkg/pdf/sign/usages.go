package sign

import (
	"crypto"
	"crypto/x509"
	"encoding/asn1"
	"slices"
)

// DocumentSigning is the extended key usage of RFC 9336.
var DocumentSigning = asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 3, 36}

// Usages are the extended key usages of a certificate that may sign a document. The import of a key
// and the verification of a signature use the same list.
var Usages = []asn1.ObjectIdentifier{
	DocumentSigning,
	{2, 5, 29, 37, 0},                  // any
	{1, 3, 6, 1, 5, 5, 7, 3, 4},        // email protection
	{1, 2, 840, 113583, 1, 1, 5},       // Adobe: authentic documents
	{1, 3, 6, 1, 4, 1, 311, 10, 3, 12}, // Microsoft: document signing
}

// MaySign tells whether the usages of the certificate allow it to sign a document. A certificate
// without usages may do everything.
func MaySign(cert *x509.Certificate) bool {
	if cert.KeyUsage != 0 && cert.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0 {
		return false
	}
	if len(cert.ExtKeyUsage)+len(cert.UnknownExtKeyUsage) == 0 {
		return true
	}
	return slices.ContainsFunc(Usages, func(usage asn1.ObjectIdentifier) bool {
		return slices.ContainsFunc(cert.UnknownExtKeyUsage, usage.Equal) ||
			slices.ContainsFunc(cert.ExtKeyUsage, func(known x509.ExtKeyUsage) bool { return known.OID().EqualASN1OID(usage) })
	})
}

// IsKeyOf tells whether the certificate is for this key.
func IsKeyOf(signer crypto.Signer, cert *x509.Certificate) bool {
	public, ok := signer.Public().(interface{ Equal(crypto.PublicKey) bool })
	return ok && public.Equal(cert.PublicKey)
}
