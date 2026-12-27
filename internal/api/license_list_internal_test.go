package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLicenseListIsServedAsText(t *testing.T) {
	t.Parallel()
	const list = "Software built into Seed\n"
	page := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html>")},
		licenseListFile: {Data: []byte(list)},
	}

	got, err := licenseList(page)
	if err != nil || string(got) != list {
		t.Errorf("licenseList = %q, %v", got, err)
	}
	response := httptest.NewRecorder()
	spaHandler(http.FS(page)).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/licenses.txt", http.NoBody))
	if kind := response.Header().
		Get("Content-Type"); response.Code != http.StatusOK ||
		kind != "text/plain; charset=utf-8" {
		t.Errorf("answered %d as %q", response.Code, kind)
	}
	if response.Body.String() != list {
		t.Errorf("body = %q", response.Body)
	}
}

// Showing the page again, as for an address of its own, would hide that the list is missing.
func TestABuildWithoutTheLicenseListSaysSo(t *testing.T) {
	t.Parallel()
	page := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}

	if _, err := licenseList(page); !errors.Is(err, ErrNoLicenseList) {
		t.Errorf("licenseList = %v, want %v", err, ErrNoLicenseList)
	}
	response := httptest.NewRecorder()
	spaHandler(http.FS(page)).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/licenses.txt", http.NoBody))
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "doctype") {
		t.Errorf("answered %d with %q", response.Code, response.Body)
	}
}
