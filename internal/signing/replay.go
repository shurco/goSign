package signing

import (
	"maps"
	"slices"
)

// effect is when an event can happen and what it changes.
type effect struct {
	from       []string // states of the document
	to         string   // its state afterwards, empty if it stays
	signerFrom []string // states of the signer, nil if the event is about the document only
	signerTo   string
}

var (
	onlySent  = []string{DocumentSent}
	afterSend = []string{DocumentSent, DocumentCompleted, DocumentDeclined, DocumentExpired, DocumentVoided}
	inTurn    = []string{SignerInvited, SignerOpened}
	anySigner = []string{SignerWaiting, SignerInvited, SignerOpened, SignerSigned, SignerDeclined}
)

// effects has all events of a journal.
var effects = map[string]effect{
	EventDocumentCreated:   {from: []string{""}, to: DocumentDraft},
	EventDocumentSent:      {from: []string{DocumentDraft}, to: DocumentSent},
	EventDocumentCompleted: {from: onlySent, to: DocumentCompleted},
	EventDocumentDeclined:  {from: onlySent, to: DocumentDeclined},
	EventDocumentExpired:   {from: onlySent, to: DocumentExpired},
	EventDocumentVoided:    {from: []string{DocumentDraft, DocumentSent}, to: DocumentVoided},
	// The document stays completed: only its file is new.
	EventDocumentSealed:     {from: []string{DocumentCompleted}},
	EventDocumentSealFailed: {from: []string{DocumentCompleted}},
	// The signers keep their places and signatures.
	EventDocumentDeadlineChanged: {from: onlySent},

	// The sender can give the place of a signer whose turn it is to another person, who starts again.
	EventSignerInvited:  {from: onlySent, signerFrom: []string{SignerWaiting, SignerInvited, SignerOpened}, signerTo: SignerInvited},
	EventSignerOpened:   {from: onlySent, signerFrom: []string{SignerInvited}, signerTo: SignerOpened},
	EventSignerSigned:   {from: onlySent, signerFrom: inTurn, signerTo: SignerSigned},
	EventSignerDeclined: {from: onlySent, signerFrom: inTurn, signerTo: SignerDeclined},
	EventSignerReminded: {from: onlySent, signerFrom: inTurn},
	EventSignerChanged:  {from: onlySent, signerFrom: []string{SignerWaiting, SignerInvited, SignerOpened}},
	// The email can arrive when the document is already closed. A draft has neither of the two:
	// its signers can still be replaced, and an event of a signer who is gone breaks the chain.
	EventSignerNotified:   {from: afterSend, signerFrom: anySigner},
	EventSignerLinkIssued: {from: afterSend, signerFrom: anySigner},
}

// state is what the events up to now have made of a document and its signers.
type state struct {
	document string            // empty before the document is created
	sealed   bool              // a document has one finished file
	signers  map[string]string // by id
}

// apply adds an event. It gives false if the event cannot happen in this state.
func (s *state) apply(event, signerID string) bool {
	e, known := effects[event]
	if !known || !slices.Contains(e.from, s.document) {
		return false
	}
	if e.signerFrom != nil && !slices.Contains(e.signerFrom, s.signers[signerID]) {
		return false
	}
	if !s.canEnd(event) || s.sealed && event == EventDocumentSealed {
		return false
	}
	s.sealed = s.sealed || event == EventDocumentSealed
	if e.to != "" {
		s.document = e.to
	}
	if e.signerTo != "" {
		s.signers[signerID] = e.signerTo
	}
	return true
}

// canEnd tells whether the signers have done what completes or declines the document. It is true
// for every other event.
func (s *state) canEnd(event string) bool {
	signers := slices.Collect(maps.Values(s.signers))
	switch event {
	case EventDocumentCompleted:
		return !slices.ContainsFunc(signers, func(status string) bool { return status != SignerSigned })
	case EventDocumentDeclined:
		return slices.Contains(signers, SignerDeclined)
	default:
		return true
	}
}
