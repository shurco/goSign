// Package twofactor makes and checks the second step of a sign-in: codes from an app (TOTP, RFC
// 6238) and recovery codes. Whether a code has been used already is up to the database.
package twofactor

import (
	"crypto/subtle"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/skip2/go-qrcode"
)

const period = 30 // seconds that one code lasts

var options = totp.ValidateOpts{Period: period, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

// NewSecret makes a secret for the account and the picture of its QR code, a PNG.
func NewSecret(account string) (secret string, qrPNG []byte, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer: "Firmisto", AccountName: account,
		Period: options.Period, Digits: options.Digits, Algorithm: options.Algorithm,
	})
	if err != nil {
		return "", nil, err
	}
	qrPNG, err = qrcode.Encode(key.URL(), qrcode.Medium, 256)
	if err != nil {
		return "", nil, err
	}
	return key.Secret(), qrPNG, nil
}

// Step returns the time step whose code it is: the step of now or, for a clock that is off, one of
// its neighbours. Who takes a code keeps its step, and refuses it and the ones before from then on.
func Step(secret, code string, now time.Time) (step int64, ok bool) {
	current := now.Unix() / period
	for _, step := range []int64{current, current - 1, current + 1} {
		want, err := totp.GenerateCodeCustom(secret, time.Unix(step*period, 0), options)
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}
