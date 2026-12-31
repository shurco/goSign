package pkcs12

import (
	"crypto/rand"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math"
	"testing"
)

const testPassword = "sesame"

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	der, err := asn1.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func explicit(der []byte) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, IsCompound: true, Bytes: der}
}

func pbeAlgorithm(t *testing.T, iterations int) pkix.AlgorithmIdentifier {
	return pkix.AlgorithmIdentifier{
		Algorithm:  oidPBEWithSHAAnd3KeyTripleDESCBC,
		Parameters: asn1.RawValue{FullBytes: mustMarshal(t, pbeParams{Salt: make([]byte, 8), Iterations: iterations})},
	}
}

func pbes2Algorithm(t *testing.T, iterations int) pkix.AlgorithmIdentifier {
	params, err := makePBES2Parameters(rand.Reader, make([]byte, 8), iterations)
	if err != nil {
		t.Fatal(err)
	}
	return pkix.AlgorithmIdentifier{Algorithm: oidPBES2, Parameters: asn1.RawValue{FullBytes: params}}
}

// shroudedKeyBag is a key bag whose content can't be decrypted.
func shroudedKeyBag(t *testing.T, algorithm pkix.AlgorithmIdentifier) safeBag {
	return safeBag{
		Id:    oidPKCS8ShroundedKeyBag,
		Value: explicit(mustMarshal(t, encryptedPrivateKeyInfo{AlgorithmIdentifier: algorithm, EncryptedData: make([]byte, 16)})),
	}
}

// encryptedSafe is a safe whose content can't be decrypted.
func encryptedSafe(t *testing.T, algorithm pkix.AlgorithmIdentifier) contentInfo {
	return contentInfo{
		ContentType: oidEncryptedDataContentType,
		Content: explicit(mustMarshal(t, encryptedData{EncryptedContentInfo: encryptedContentInfo{
			ContentType:                oidDataContentType,
			ContentEncryptionAlgorithm: algorithm,
			EncryptedContent:           make([]byte, 16),
		}})),
	}
}

// safeWith is a safe with the given bags. It is encrypted unless algorithm is nil.
func safeWith(t *testing.T, algorithm asn1.ObjectIdentifier, bags ...safeBag) contentInfo {
	password, err := bmpStringZeroTerminated(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	safe, err := makeSafeContents(rand.Reader, bags, algorithm, password, 1, 8)
	if err != nil {
		t.Fatal(err)
	}
	return safe
}

// testFile is a file with the given MAC, or with a valid one of a single iteration if mac is nil.
func testFile(t *testing.T, mac *macData, safes ...contentInfo) []byte {
	content := mustMarshal(t, safes)
	if mac == nil {
		password, err := bmpStringZeroTerminated(testPassword)
		if err != nil {
			t.Fatal(err)
		}
		mac = &macData{Mac: digestInfo{Algorithm: pkix.AlgorithmIdentifier{Algorithm: oidSHA256}}, MacSalt: make([]byte, 8), Iterations: 1}
		if err := computeMac(mac, content, password); err != nil {
			t.Fatal(err)
		}
	}
	return mustMarshal(t, pfxPdu{
		Version:  3,
		AuthSafe: contentInfo{ContentType: oidDataContentType, Content: explicit(mustMarshal(t, content))},
		MacData:  *mac,
	})
}

func TestDecodeTooManyIterations(t *testing.T) {
	empty := safeWith(t, nil)
	tests := []struct {
		name string
		file func(iterations int) []byte
		// first is the first iteration count that is too large
		first int
	}{
		{"MAC", func(iterations int) []byte {
			mac := &macData{Mac: digestInfo{Algorithm: pkix.AlgorithmIdentifier{Algorithm: oidSHA1}, Digest: make([]byte, 20)}, MacSalt: make([]byte, 8), Iterations: iterations}
			return testFile(t, mac, empty, empty)
		}, maxKDFRounds + 1},
		{"PBMAC1", func(iterations int) []byte {
			params, err := makePBMAC1Parameters(make([]byte, 8), iterations)
			if err != nil {
				t.Fatal(err)
			}
			algorithm := pkix.AlgorithmIdentifier{Algorithm: oidPBMAC1, Parameters: asn1.RawValue{FullBytes: params}}
			return testFile(t, &macData{Mac: digestInfo{Algorithm: algorithm, Digest: make([]byte, 32)}}, empty, empty)
		}, maxKDFRounds + 1},
		// From here on, the MAC has already taken one round
		{"encrypted safe, PBE", func(iterations int) []byte {
			return testFile(t, nil, encryptedSafe(t, pbeAlgorithm(t, iterations)), empty)
		}, (maxKDFRounds-1)/3 + 1},
		{"encrypted safe, PBES2", func(iterations int) []byte {
			return testFile(t, nil, encryptedSafe(t, pbes2Algorithm(t, iterations)), empty)
		}, maxKDFRounds},
		{"key bag, PBE", func(iterations int) []byte {
			return testFile(t, nil, safeWith(t, nil, shroudedKeyBag(t, pbeAlgorithm(t, iterations))), empty)
		}, (maxKDFRounds-1)/3 + 1},
		{"key bag, PBES2", func(iterations int) []byte {
			return testFile(t, nil, safeWith(t, nil, shroudedKeyBag(t, pbes2Algorithm(t, iterations))), empty)
		}, maxKDFRounds},
		// Nobody can see the iteration count of this key bag without decrypting the safe, which takes one more round
		{"key bag in an encrypted safe", func(iterations int) []byte {
			return testFile(t, nil, safeWith(t, oidPBES2, shroudedKeyBag(t, pbes2Algorithm(t, iterations))), empty)
		}, maxKDFRounds - 1},
	}
	for _, test := range tests {
		for _, iterations := range []int{test.first, math.MaxInt} {
			file := test.file(iterations)
			if _, _, _, err := DecodeChain(file, testPassword); !errors.Is(err, ErrTooManyIterations) {
				t.Errorf("%s: DecodeChain with %d iterations: got error %v, want %v", test.name, iterations, err, ErrTooManyIterations)
			}
			if _, err := ToPEM(file, testPassword); !errors.Is(err, ErrTooManyIterations) {
				t.Errorf("%s: ToPEM with %d iterations: got error %v, want %v", test.name, iterations, err, ErrTooManyIterations)
			}
		}
	}

	file := testFile(t, nil, encryptedSafe(t, pbes2Algorithm(t, math.MaxInt)))
	if _, err := DecodeTrustStore(file, testPassword); !errors.Is(err, ErrTooManyIterations) {
		t.Errorf("DecodeTrustStore: got error %v, want %v", err, ErrTooManyIterations)
	}
}

func TestKDFBudget(t *testing.T) {
	budget := kdfBudget(10)
	for _, step := range []struct {
		iterations, blocks int
		want               error
		left               kdfBudget
	}{
		{4, 2, nil, 2},
		{2, 2, ErrTooManyIterations, 2},
		{math.MaxInt, 4, ErrTooManyIterations, 2},
		{math.MinInt, 1, nil, 1}, // takes one round, and must not give any back
		{0, 1, nil, 0},
		{0, 1, ErrTooManyIterations, 0},
	} {
		if err := budget.spend(step.iterations, step.blocks); err != step.want || budget != step.left {
			t.Errorf("spend(%d, %d) = %v with %d left, want %v with %d left", step.iterations, step.blocks, err, budget, step.want, step.left)
		}
	}

	// Encoding has no limit
	var unlimited *kdfBudget
	if err := unlimited.spend(math.MaxInt, 3); err != nil {
		t.Errorf("without a limit: %v", err)
	}
}
