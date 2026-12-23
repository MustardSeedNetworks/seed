package checkers

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// errAddress is what a check says of an address it cannot use. It leaves the
// address out: errors are kept and shown longer than settings.
var errAddress = errors.New("the address is not valid")

// checkAddress passes on the request made for a check, unless its address cannot
// be used.
func checkAddress(req *http.Request, err error) (*http.Request, error) {
	if err != nil {
		return nil, errAddress
	}
	if scheme := req.URL.Scheme; (scheme != "http" && scheme != "https") || req.URL.Hostname() == "" {
		return nil, errAddress
	}
	return req, nil
}

// requestError describes a request that failed. The client's errors can quote
// the address of a redirect or a part of the answer, and either can hold a
// secret of the page, so only those known not to are passed on.
func requestError(err error) string {
	if wrapped, isURL := errors.AsType[*url.Error](err); isURL {
		err = wrapped.Err
	}
	if connectionError(err) {
		return err.Error()
	}
	return "the server's answer could not be read"
}

func connectionError(err error) bool {
	if timeout, isNet := errors.AsType[net.Error](err); isNet && timeout.Timeout() {
		return true
	}
	if _, isOp := errors.AsType[*net.OpError](err); isOp {
		return true
	}
	if _, isCert := errors.AsType[*tls.CertificateVerificationError](err); isCert {
		return true
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, http.ErrSchemeMismatch) || errors.Is(err, errRedirects) ||
		strings.HasPrefix(err.Error(), "tls: ")
}
