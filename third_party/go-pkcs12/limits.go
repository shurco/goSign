package pkcs12

import "errors"

// ErrTooManyIterations is returned when decoding a file would take more
// than 10,000,000 rounds of key derivation.  The file chooses the number of
// rounds, so without a limit a tiny file could keep a processor busy forever.
var ErrTooManyIterations = errors.New("pkcs12: too many key derivation iterations")

// maxKDFRounds is the limit for all key derivations of one decode together.
const maxKDFRounds = 10000000

// kdfBudget is the number of key derivation rounds that are still allowed.
// A nil *kdfBudget has no limit; it is for encoding, where the caller and not
// a file chooses the number of iterations.
type kdfBudget int

func newDecodeBudget() *kdfBudget {
	budget := kdfBudget(maxKDFRounds)
	return &budget
}

// spend must be called before a key derivation which outputs the given number
// of hash blocks, because each block takes all the iterations again.
func (budget *kdfBudget) spend(iterations, blocks int) error {
	if budget == nil {
		return nil
	}
	if iterations < 1 {
		iterations = 1 // what the KDFs do
	}
	if iterations > int(*budget)/blocks {
		return ErrTooManyIterations
	}
	*budget -= kdfBudget(iterations * blocks)
	return nil
}
