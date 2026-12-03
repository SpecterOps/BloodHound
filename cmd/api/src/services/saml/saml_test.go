// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package saml

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/xml"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"
	"github.com/crewjam/saml"
	"github.com/crewjam/saml/xmlenc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCountAssertions verifies that countAssertions counts every <Assertion> and <EncryptedAssertion>
// in the SAML assertion namespace, counting from the raw XML because crewjam's saml.Response only keeps one assertion.
func TestCountAssertions(t *testing.T) {
	const assertionNS = `xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion"`

	testCases := []struct {
		name      string
		xml       string
		wantCount int
	}{
		{
			name: "single plaintext assertion",
			xml: `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` + assertionNS + `>
				<saml:Assertion ID="a1"/>
			</samlp:Response>`,
			wantCount: 1,
		},
		{
			name: "two plaintext assertions",
			xml: `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` + assertionNS + `>
				<saml:Assertion ID="a1"/>
				<saml:Assertion ID="a2"/>
			</samlp:Response>`,
			wantCount: 2,
		},
		{
			name: "one plaintext and one encrypted assertion",
			xml: `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` + assertionNS + `>
				<saml:Assertion ID="a1"/>
				<saml:EncryptedAssertion/>
			</samlp:Response>`,
			wantCount: 2,
		},
		{
			name: "two encrypted assertions",
			xml: `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` + assertionNS + `>
				<saml:EncryptedAssertion/>
				<saml:EncryptedAssertion/>
			</samlp:Response>`,
			wantCount: 2,
		},
		{
			name: "no assertions",
			xml: `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` + assertionNS + `>
			</samlp:Response>`,
			wantCount: 0,
		},
		{
			name: "assertion in wrong namespace is not counted",
			xml: `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` + assertionNS + ` xmlns:evil="urn:example:evil">
				<saml:Assertion ID="a1"/>
				<evil:Assertion ID="spoofed"/>
			</samlp:Response>`,
			wantCount: 1,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			count, err := countAssertions([]byte(testCase.xml))

			require.NoError(t, err)
			assert.Equal(t, testCase.wantCount, count, "total assertion count")
		})
	}
}

// TestCalculateSAMLTimeExpiry verifies that CalculateSAMLTimeExpiry returns whichever IssueInstant + MaxIssueDelay is later.
func TestCalculateSAMLTimeExpiry(t *testing.T) {
	base := time.Date(2026, 8, 18, 23, 3, 0, 0, time.UTC)

	testCases := []struct {
		name                  string
		responseIssueInstant  time.Time
		assertionIssueInstant time.Time
		want                  time.Time
	}{
		{
			name:                  "response later than assertion uses response deadline",
			responseIssueInstant:  base.Add(40 * time.Second),
			assertionIssueInstant: base,
			want:                  base.Add(40 * time.Second).Add(saml.MaxIssueDelay),
		},
		{
			name:                  "assertion later than response uses assertion deadline",
			responseIssueInstant:  base,
			assertionIssueInstant: base.Add(40 * time.Second),
			want:                  base.Add(40 * time.Second).Add(saml.MaxIssueDelay),
		},
		{
			name:                  "equal instants use that instant plus delay",
			responseIssueInstant:  base,
			assertionIssueInstant: base,
			want:                  base.Add(saml.MaxIssueDelay),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := CalculateSAMLTimeExpiry(testCase.responseIssueInstant, testCase.assertionIssueInstant)

			assert.True(t, testCase.want.Equal(got), "expected %s, got %s", testCase.want, got)
		})
	}
}

// TestParseResponse_RejectsArtifactBinding verifies that ParseResponse rejects HTTP-Artifact
// requests (SAMLart in either the POST form or as a query parameter), since we don't support HTTP-Artifact binding.
func TestParseResponse_RejectsArtifactBinding(t *testing.T) {
	testCases := []struct {
		name    string
		request func() *http.Request
	}{
		{
			name: "SAMLart in POST form",
			request: func() *http.Request {
				form := url.Values{"SAMLart": {"artifact-id"}}
				req := httptest.NewRequest(http.MethodPost, "/api/v2/sso/slug/callback", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				return req
			},
		},
		{
			name: "SAMLart as a query parameter",
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v2/sso/slug/callback?SAMLart=artifact-id", nil)
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				client Client
				req    = testCase.request()
			)
			require.NoError(t, req.ParseForm())

			validatedResponse, err := client.ParseResponse(saml.ServiceProvider{}, req, nil)

			require.ErrorContains(t, err, "HTTP-Artifact binding is not supported")
			assert.Nil(t, validatedResponse)
		})
	}
}

func TestExtractUnnamespacedAssertionID(t *testing.T) {
	testCases := []struct {
		name       string
		attributes []xml.Attr
		wantID     string
		wantError  string
	}{
		{
			name: "unnamespaced ID before xmlns declaration is returned",
			attributes: []xml.Attr{
				{Name: xml.Name{Local: "ID"}, Value: "assertion1"},
				{Name: xml.Name{Space: "xmlns", Local: "ID"}, Value: "urn:example"},
			},
			wantID: "assertion1",
		},
		{
			name: "xmlns declaration before unnamespaced ID returns the unnamespaced ID",
			attributes: []xml.Attr{
				{Name: xml.Name{Space: "xmlns", Local: "ID"}, Value: "urn:example"},
				{Name: xml.Name{Local: "ID"}, Value: "assertion1"},
			},
			wantID: "assertion1",
		},
		{
			name: "xmlns declaration alone is missing an unnamespaced ID",
			attributes: []xml.Attr{
				{Name: xml.Name{Space: "xmlns", Local: "ID"}, Value: "urn:example"},
			},
			wantError: "assertion is missing an unnamespaced ID attribute",
		},
		{
			name: "namespaced ID alone is missing an unnamespaced ID",
			attributes: []xml.Attr{
				{Name: xml.Name{Space: "urn:example", Local: "ID"}, Value: "assertion1"},
			},
			wantError: "assertion is missing an unnamespaced ID attribute",
		},
		{
			name: "empty unnamespaced ID is rejected",
			attributes: []xml.Attr{
				{Name: xml.Name{Local: "ID"}, Value: ""},
			},
			wantError: "assertion ID is empty",
		},
		{
			name: "duplicate unnamespaced IDs are rejected",
			attributes: []xml.Attr{
				{Name: xml.Name{Local: "ID"}, Value: "assertion1"},
				{Name: xml.Name{Local: "ID"}, Value: "assertion2"},
			},
			wantError: "assertion contains multiple unnamespaced ID attributes",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assertionID, err := extractUnnamespacedAssertionID(testCase.attributes)

			if testCase.wantError != "" {
				assert.EqualError(t, err, testCase.wantError)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, testCase.wantID, assertionID)
		})
	}
}

func TestFindOneChildByNamespace(t *testing.T) {
	const targetNamespace = "urn:example:target"

	t.Run("returns matching direct child despite same name in another namespace", func(t *testing.T) {
		parent := etree.NewElement("Response")
		parent.CreateAttr("xmlns:target", targetNamespace)
		parent.CreateAttr("xmlns:other", "urn:example:other")
		parent.CreateElement("other:Assertion")
		expectedChild := parent.CreateElement("target:Assertion")

		child, err := findOneChildByNamespace(parent, targetNamespace, "Assertion")

		require.NoError(t, err)
		assert.Same(t, expectedChild, child)
	})

	t.Run("nested matching child is missing as a direct child", func(t *testing.T) {
		parent := etree.NewElement("Response")
		parent.CreateAttr("xmlns:target", targetNamespace)
		wrapper := parent.CreateElement("Wrapper")
		wrapper.CreateElement("target:Assertion")

		_, err := findOneChildByNamespace(parent, targetNamespace, "Assertion")

		assert.EqualError(t, err, `missing Assertion child in namespace "urn:example:target"`)
	})

	t.Run("no matching direct child returns missing error", func(t *testing.T) {
		parent := etree.NewElement("Response")
		parent.CreateAttr("xmlns:target", targetNamespace)
		parent.CreateElement("target:Other")

		_, err := findOneChildByNamespace(parent, targetNamespace, "Assertion")

		assert.EqualError(t, err, `missing Assertion child in namespace "urn:example:target"`)
	})

	t.Run("two matching direct children return multiple error", func(t *testing.T) {
		parent := etree.NewElement("Response")
		parent.CreateAttr("xmlns:target", targetNamespace)
		parent.CreateElement("target:Assertion")
		parent.CreateElement("target:Assertion")

		_, err := findOneChildByNamespace(parent, targetNamespace, "Assertion")

		assert.EqualError(t, err, `multiple Assertion children in namespace "urn:example:target"`)
	})
}

func TestDecryptEncryptedAssertion(t *testing.T) {
	const plaintextAssertionXML = `<saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_assertion1"/>`

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	certificateTemplate := x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, &certificateTemplate, &certificateTemplate, &privateKey.PublicKey, privateKey)
	require.NoError(t, err)
	certificate, err := x509.ParseCertificate(certificateDER)
	require.NoError(t, err)

	encryptedDataElement, err := xmlenc.OAEP().Encrypt(certificate, []byte(plaintextAssertionXML), nil)
	require.NoError(t, err)
	encryptedDataElement.CreateAttr("Type", "http://www.w3.org/2001/04/xmlenc#Element")
	responseElement := etree.NewElement("samlp:Response")
	responseElement.CreateAttr("xmlns:samlp", "urn:oasis:names:tc:SAML:2.0:protocol")
	encryptedAssertionElement := responseElement.CreateElement("saml:EncryptedAssertion")
	encryptedAssertionElement.CreateAttr("xmlns:saml", "urn:oasis:names:tc:SAML:2.0:assertion")
	encryptedAssertionElement.AddChild(encryptedDataElement)
	responseDocument := etree.NewDocument()
	responseDocument.SetRoot(responseElement)
	responseXML, err := responseDocument.WriteToBytes()
	require.NoError(t, err)

	directKeyResponseDocument := etree.NewDocument()
	require.NoError(t, directKeyResponseDocument.ReadFromBytes(responseXML))
	directKeyResponseElement := directKeyResponseDocument.Root()
	require.NotNil(t, directKeyResponseElement)
	directKeyEncryptedAssertionElement := directKeyResponseElement.FindElement("./EncryptedAssertion")
	require.NotNil(t, directKeyEncryptedAssertionElement)
	directKeyEncryptedDataElement := directKeyEncryptedAssertionElement.FindElement("./EncryptedData")
	require.NotNil(t, directKeyEncryptedDataElement)
	nestedKeyInfoElement := directKeyEncryptedDataElement.FindElement("./KeyInfo")
	require.NotNil(t, nestedKeyInfoElement)
	directEncryptedKeyElement := nestedKeyInfoElement.FindElement("./EncryptedKey")
	require.NotNil(t, directEncryptedKeyElement)
	directEncryptedKeyElement.CreateAttr("xmlns:ds", "http://www.w3.org/2000/09/xmldsig#")
	directEncryptedKeyElement.CreateAttr("xmlns:xenc", "http://www.w3.org/2001/04/xmlenc#")
	directKeyEncryptedAssertionElement.AddChild(directEncryptedKeyElement)
	directKeyEncryptedDataElement.RemoveChild(nestedKeyInfoElement)
	require.Same(t, directEncryptedKeyElement, directKeyEncryptedAssertionElement.FindElement("./EncryptedKey"))
	require.Nil(t, directKeyEncryptedDataElement.FindElement("./KeyInfo/EncryptedKey"))
	directKeyResponseXML, err := directKeyResponseDocument.WriteToBytes()
	require.NoError(t, err)

	wrongKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	serviceProvider := saml.ServiceProvider{Key: privateKey}
	wrongKeyServiceProvider := saml.ServiceProvider{Key: wrongKey}
	testCases := []struct {
		name            string
		serviceProvider *saml.ServiceProvider
		responseXML     []byte
		wantError       string
	}{
		{
			name:            "returns original assertion XML",
			serviceProvider: &serviceProvider,
			responseXML:     responseXML,
		},
		{
			name:            "direct EncryptedKey returns original assertion XML",
			serviceProvider: &serviceProvider,
			responseXML:     directKeyResponseXML,
		},
		{
			name:            "malformed response XML is rejected",
			serviceProvider: &serviceProvider,
			responseXML:     []byte("<samlp:Response"),
			wantError:       "failed to parse encrypted SAMLResponse",
		},
		{
			name:            "missing EncryptedData child is rejected",
			serviceProvider: &serviceProvider,
			responseXML: []byte(`<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol">` +
				`<saml:EncryptedAssertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion"/>` +
				`</samlp:Response>`),
			wantError: `missing EncryptedData child in namespace "http://www.w3.org/2001/04/xmlenc#"`,
		},
		{
			name:            "wrong key cannot decrypt assertion",
			serviceProvider: &wrongKeyServiceProvider,
			responseXML:     responseXML,
			wantError:       "failed to decrypt encrypted assertion",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			decryptedXML, err := decryptEncryptedAssertion(testCase.serviceProvider, testCase.responseXML)

			if testCase.wantError != "" {
				assert.ErrorContains(t, err, testCase.wantError)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, []byte(plaintextAssertionXML), decryptedXML)
		})
	}
}
