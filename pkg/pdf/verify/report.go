package verify

import (
	"slices"
	"time"
)

// Status is the answer for the whole file.
type Status string

const (
	StatusUnsigned    Status = "unsigned"    // no signature
	StatusModified    Status = "modified"    // the bytes that a signature covers, or what is shown, have changed
	StatusRevoked     Status = "revoked"     // the certificate was revoked before the time of the signature
	StatusUnverified  Status = "unverified"  // nothing here can check a signature: who signed is only what the file says
	StatusUntrusted   Status = "untrusted"   // not changed, but no trusted authority knows the signer
	StatusUnconfirmed Status = "unconfirmed" // trusted, but nobody told whether the certificate was revoked
	StatusValid       Status = "valid"
)

// Check is the result of one check.
type Check string

const (
	CheckPassed  Check = "passed"
	CheckFailed  Check = "failed"
	CheckUnknown Check = "unknown"
)

// The conclusions of EN 319 102-1, 5.1.3.
const (
	totalPassed   = "TOTAL-PASSED"
	totalFailed   = "TOTAL-FAILED"
	indeterminate = "INDETERMINATE"
)

// Report is what is known about a file.
type Report struct {
	Status     Status      `json:"status"`
	SHA256     string      `json:"sha256"`
	Pages      int         `json:"pages"`
	Signatures []Signature `json:"signatures"`
}

// Signature is what is known about one signature.
type Signature struct {
	Integrity  Check  `json:"integrity"`   // the signature belongs to the bytes that it covers
	Trust      Check  `json:"trust"`       // the certificate leads to a trusted authority
	Revocation Check  `json:"revocation"`  // the certificate was not revoked
	Coverage   Check  `json:"coverage"`    // it covers the file, and later changes were allowed
	Conclusion string `json:"conclusion"`  // of EN 319 102-1
	Level      string `json:"level"`       // B-B, B-T, timestamp for a time stamp of the document, or empty
	IssuedHere bool   `json:"issued_here"` // made by this server: nobody else has the key, or the file is one of ours
	// Who signed. Unless Integrity is passed, it is what the file says and nothing has checked it.
	Name string `json:"name"` // the /Name of the signature, else surname and given name of the certificate
	// NameInCertificate tells that the certificate has Name too. Else it is only what whoever signed wrote.
	NameInCertificate bool       `json:"name_in_certificate"`
	Signer            string     `json:"signer"`        // from the certificate
	Organization      string     `json:"organization"`  // from the certificate
	Country           string     `json:"country"`       // from the certificate
	SerialNumber      string     `json:"serial_number"` // of the certificate, in hex
	Issuer            string     `json:"issuer"`        // from the certificate
	Fingerprint       string     `json:"fingerprint"`   // SHA-256 of the certificate
	SignedAt          *time.Time `json:"signed_at"`     // what the signer claims
	TimestampAt       *time.Time `json:"timestamp_at"`  // what a trusted time service confirms
	// ExpiredAt is set if Trust failed only because a certificate of the chain has expired since SignedAt,
	// and no time stamp proves that the signature is older. It is the end of that certificate.
	ExpiredAt *time.Time `json:"expired_at"`

	// AddedToPage is the page on which the signature shows something, if it came after another one. The
	// signer before did not see that, and it can cover what he signed. 0 if there is nothing.
	AddedToPage int `json:"added_to_page"`
}

// statuses are from the worst to the best. The worst signature decides for the file.
var statuses = []Status{StatusModified, StatusRevoked, StatusUnverified, StatusUntrusted, StatusUnconfirmed, StatusValid}

// setStatus takes the worst signature. A time stamp of the document can make the answer worse, but it
// is not a signature: anybody gets one, so with nothing else nobody has signed the file.
func (r *Report) setStatus() {
	worst, signed := len(statuses), false
	for i := range r.Signatures {
		worst = min(worst, slices.Index(statuses, r.Signatures[i].status()))
		signed = signed || r.Signatures[i].Level != levelTimestamp
	}
	if worst == 0 || signed {
		r.Status = statuses[worst]
	}
}

// status also sets the conclusion.
func (s *Signature) status() Status {
	s.Conclusion = indeterminate
	unchecked := s.Integrity == CheckUnknown // then there can be nothing to compare the coverage with
	switch {
	case s.Integrity == CheckFailed || s.Coverage == CheckFailed || !unchecked && s.Coverage != CheckPassed:
		s.Conclusion = totalFailed
		return StatusModified
	case unchecked:
		return StatusUnverified
	case s.Revocation == CheckFailed:
		if s.TimestampAt != nil { // else nobody knows what was first
			s.Conclusion = totalFailed
		}
		return StatusRevoked
	case s.Trust != CheckPassed:
		return StatusUntrusted
	case s.Revocation != CheckPassed:
		return StatusUnconfirmed
	default:
		s.Conclusion = totalPassed
		return StatusValid
	}
}
