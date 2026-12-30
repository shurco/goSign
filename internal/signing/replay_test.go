package signing

import "testing"

func TestState_Apply(t *testing.T) {
	const ann, bob = "ann", "bob"
	type step struct{ event, signer string }
	sent := []step{{EventDocumentCreated, ""}, {EventDocumentSent, ""}, {EventSignerInvited, ann}}

	for name, test := range map[string]struct {
		steps    []step
		document string // the state at the end, empty if the last step is refused
		ann, bob string
	}{
		"declined": {
			append(sent[:3:3], step{EventSignerDeclined, ann}, step{EventDocumentDeclined, ""}),
			DocumentDeclined, SignerDeclined, SignerWaiting,
		},
		"expired after opening": {
			append(sent[:3:3], step{EventSignerOpened, ann}, step{EventDocumentExpired, ""}),
			DocumentExpired, SignerOpened, SignerWaiting,
		},
		"voided draft": {[]step{{EventDocumentCreated, ""}, {EventDocumentVoided, ""}}, DocumentVoided, SignerWaiting, SignerWaiting},
		"voided, and an email arrives": {
			append(sent[:3:3], step{EventDocumentVoided, ""}, step{EventSignerNotified, ann}, step{EventSignerLinkIssued, bob}),
			DocumentVoided, SignerInvited, SignerWaiting,
		},
		"changed and reminded": {
			append(sent[:3:3], step{EventSignerOpened, ann}, step{EventSignerChanged, ann}, step{EventSignerChanged, bob}, step{EventSignerReminded, ann}),
			DocumentSent, SignerOpened, SignerWaiting,
		},
		"two documents in one":    {steps: []step{{EventDocumentCreated, ""}, {EventDocumentCreated, ""}}},
		"starts without creation": {steps: []step{{EventDocumentSent, ""}}},
		"sent twice":              {steps: append(sent[:3:3], step{EventDocumentSent, ""})},
		"out of order":            {steps: append(sent[:3:3], step{EventSignerSigned, bob})},
		"reminder before turn":    {steps: append(sent[:3:3], step{EventSignerReminded, bob})},
		"stranger":                {steps: append(sent[:3:3], step{EventSignerOpened, "eve"})},
		"no signer":               {steps: append(sent[:3:3], step{EventSignerOpened, ""})},
		"signs after the end":     {steps: append(sent[:3:3], step{EventDocumentExpired, ""}, step{EventSignerSigned, ann})},
		"completed after refusal": {steps: append(sent[:3:3], step{EventDocumentDeclined, ""}, step{EventDocumentCompleted, ""})},
	} {
		t.Run(name, func(t *testing.T) {
			s := state{signers: map[string]string{ann: SignerWaiting, bob: SignerWaiting}}
			last := len(test.steps) - 1
			for i, step := range test.steps {
				if ok := s.apply(step.event, step.signer); ok != (i < last || test.document != "") {
					t.Fatalf("step %d, %s: allowed = %t", i, step.event, ok)
				}
			}
			if test.document != "" && (s.document != test.document || s.signers[ann] != test.ann || s.signers[bob] != test.bob) {
				t.Errorf("state = %+v, want %s, %s, %s", s, test.document, test.ann, test.bob)
			}
		})
	}
}
