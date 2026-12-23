package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// RequestError says why a request got no answer. The client's errors can quote
// the address asked, that of a redirect or a proxy, or a part of the answer, and
// each can hold a secret. So only the text of an error known not to is passed on,
// never that of one around it: the connection's own, which name at most the
// host, and the caller's known ones.
func RequestError(err error, known ...error) string {
	for {
		quoted, isURL := errors.AsType[*url.Error](err)
		if !isURL {
			break
		}
		err = quoted.Err
	}
	if failed, isOp := errors.AsType[*net.OpError](err); isOp {
		return failed.Error()
	}
	if timeout, isNet := errors.AsType[net.Error](err); isNet && timeout.Timeout() {
		return timeout.Error()
	}
	if refused, isCert := errors.AsType[*tls.CertificateVerificationError](err); isCert {
		return refused.Error()
	}
	for _, reason := range slices.Concat(known,
		[]error{io.EOF, io.ErrUnexpectedEOF, context.Canceled, http.ErrSchemeMismatch}) {
		if errors.Is(err, reason) {
			return reason.Error()
		}
	}
	if err != nil && strings.HasPrefix(err.Error(), "tls: ") {
		return err.Error()
	}
	return "the server's answer could not be read"
}
