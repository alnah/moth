package supervisor

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

const approvalTokenTTL = 30 * time.Second

func approvalTokenFor(secret string, method string, params []byte, expiry time.Time) string {
	mac := hmac.New(sha256.New, []byte(secret))
	writeApprovalMessage(mac, method, params, expiry)
	return strconv.FormatInt(expiry.Unix(), 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

func validApprovalToken(secret string, call Call, now time.Time) bool {
	if strings.TrimSpace(secret) == "" || strings.TrimSpace(call.ApprovalToken) == "" {
		return false
	}
	expiryText, signature, ok := strings.Cut(call.ApprovalToken, ".")
	if !ok {
		return false
	}
	expiry, err := strconv.ParseInt(expiryText, 10, 64)
	if err != nil {
		return false
	}
	nowUnix := now.Unix()
	if expiry < nowUnix || expiry > nowUnix+int64(approvalTokenTTL/time.Second) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	writeApprovalMessage(mac, call.Method, call.Params, time.Unix(expiry, 0))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func writeApprovalMessage(mac interface{ Write([]byte) (int, error) }, method string, params []byte, expiry time.Time) {
	_, _ = mac.Write([]byte(method))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(strconv.FormatInt(expiry.Unix(), 10)))
	_, _ = mac.Write([]byte{0})
	sum := sha256.Sum256(params)
	_, _ = mac.Write(sum[:])
}
