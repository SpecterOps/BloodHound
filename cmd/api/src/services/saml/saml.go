// Copyright 2025 Specter Ops, Inc.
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
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/beevik/etree"
	"github.com/crewjam/saml"
	"github.com/crewjam/saml/xmlenc"
)

//go:generate go run go.uber.org/mock/mockgen -copyright_file=../../../../../LICENSE.header -destination=./mocks/saml.go -package=mocks . Service

// Service serves as a lightweight wrapper around the SAML package.
type Service interface {
	MakeAuthenticationRequest(serviceProvider saml.ServiceProvider, idpURL string, binding string, resultBinding string) (*saml.AuthnRequest, error)
	ParseResponse(serviceProvider saml.ServiceProvider, req *http.Request, possibleRequestIDs []string) (*ValidatedResponse, error)
}

type Client struct{}

// ValidatedResponse represents a successfully parsed and validated SAML login.
type ValidatedResponse struct {
	Assertion *saml.Assertion
	// AssertionID is the SAML assertion's unnamespaced XML ID attribute
	AssertionID          string
	ResponseID           string
	ResponseIssueInstant time.Time
}

// rawSAMLResponse captures plaintext assertion attributes from the original XML so we can identify the unnamespaced assertion ID.
type rawSAMLResponse struct {
	XMLName   xml.Name `xml:"urn:oasis:names:tc:SAML:2.0:protocol Response"`
	Assertion *struct {
		Attributes []xml.Attr `xml:",any,attr"`
	} `xml:"urn:oasis:names:tc:SAML:2.0:assertion Assertion"`
}

// rawDecryptedSAMLAssertion represents the decrypted Assertion element's name and attributes for unnamespaced ID extraction
type rawDecryptedSAMLAssertion struct {
	XMLName    xml.Name   `xml:"urn:oasis:names:tc:SAML:2.0:assertion Assertion"`
	Attributes []xml.Attr `xml:",any,attr"`
}

type assertionCounter struct {
	XMLName             xml.Name
	Assertions          []struct{} `xml:"urn:oasis:names:tc:SAML:2.0:assertion Assertion"`
	EncryptedAssertions []struct{} `xml:"urn:oasis:names:tc:SAML:2.0:assertion EncryptedAssertion"`
}

// MakeAuthenticationRequest abstracts creating an SAML authentication request using
// the HTTP-Redirect binding. It returns a URL that we will redirect the user to in order to start the auth process.
func (s *Client) MakeAuthenticationRequest(serviceProvider saml.ServiceProvider, idpURL string, binding string, resultBinding string) (*saml.AuthnRequest, error) {
	return serviceProvider.MakeAuthenticationRequest(idpURL, binding, resultBinding)
}

// ParseResponse wraps the parsing and validation of the IdP's SAMLResponse in req and returns the verified assertion, its unnamespaced XML ID,
// and the SAMLResponse's own details in a ValidatedResponse.
func (s *Client) ParseResponse(serviceProvider saml.ServiceProvider, req *http.Request, possibleRequestIDs []string) (*ValidatedResponse, error) {
	var (
		fullResponse        ValidatedResponse
		rawResponse         rawSAMLResponse
		samlResponse        saml.Response
		decryptedAssertion  rawDecryptedSAMLAssertion
		assertionAttributes []xml.Attr
		issuer              string
		assertionID         string
	)

	// rejecting explicitly since BloodHound doesn't support HTTP-Artifact binding
	if req.Form.Get("SAMLart") != "" {
		return nil, errors.New("saml: HTTP-Artifact binding is not supported")
	}

	assertion, err := serviceProvider.ParseResponse(req, possibleRequestIDs)
	if err != nil {
		return nil, err
	}

	rawXMLSAMLResponse, err := base64.StdEncoding.DecodeString(req.PostForm.Get("SAMLResponse"))
	if err != nil {
		return nil, fmt.Errorf("saml: failed to decode SAMLResponse: %w", err)
	}
	// decode the assertion's original attributes to find its unnamespaced ID
	if err := xml.Unmarshal(rawXMLSAMLResponse, &rawResponse); err != nil {
		return nil, fmt.Errorf("saml: failed to unmarshal SAMLResponse: %w", err)
	}
	// use crewjam's saml.Response type for response-level fields to preserve its IssueInstant parsing behavior
	if err := xml.Unmarshal(rawXMLSAMLResponse, &samlResponse); err != nil {
		return nil, fmt.Errorf("saml: failed to unmarshal SAMLResponse: %w", err)
	}

	if samlResponse.Issuer != nil {
		issuer = samlResponse.Issuer.Value
	}

	// it is rare but possible for a SAMLResponse to have more than one signed assertion (with an unsigned SAMLResponse);
	// crewjam validates them all, but returns only the first. Since discarded assertions are replayable,
	// reject a SAMLResponse with multiple assertions
	if assertionCount, err := countAssertions(rawXMLSAMLResponse); err != nil {
		return nil, fmt.Errorf("saml: failed to count assertions: %w", err)
	} else if assertionCount > 1 {
		return nil, fmt.Errorf("saml: SAMLResponse contains multiple assertions (issuer: %q)", issuer)
	}

	if samlResponse.ID == "" {
		return nil, fmt.Errorf("saml: SAMLResponse ID is empty (issuer: %q)", issuer)
	}
	// check the assertion returned by crewjam, not the raw XML assertion
	if assertion == nil {
		return nil, fmt.Errorf("saml: assertion is nil (issuer: %q)", issuer)
	}

	if rawResponse.Assertion != nil {
		assertionAttributes = rawResponse.Assertion.Attributes
	} else {
		plaintextDecryptedAssertion, err := decryptEncryptedAssertion(&serviceProvider, rawXMLSAMLResponse)
		if err != nil {
			return nil, fmt.Errorf("saml: %w (issuer: %q)", err, issuer)
		}
		if err := xml.Unmarshal(plaintextDecryptedAssertion, &decryptedAssertion); err != nil {
			return nil, fmt.Errorf("saml: failed to unmarshal decrypted assertion (issuer: %q): %w", issuer, err)
		}

		assertionAttributes = decryptedAssertion.Attributes
	}

	// read the assertion ID directly from the raw XML for plaintext assertions
	// or from the decrypted assertion XML for encrypted assertions, rather than from crewjam's Assertion.ID
	assertionID, err = extractUnnamespacedAssertionID(assertionAttributes)
	if err != nil {
		return nil, fmt.Errorf("saml: %w (issuer: %q)", err, issuer)
	}

	fullResponse = ValidatedResponse{
		Assertion:            assertion,
		AssertionID:          assertionID,
		ResponseID:           samlResponse.ID,
		ResponseIssueInstant: samlResponse.IssueInstant,
	}

	return &fullResponse, nil
}

// countAssertions returns how many SAML assertions (plaintext plus encrypted, in the SAML assertion namespace)
// appear in the raw response XML.
func countAssertions(rawResponseXML []byte) (int, error) {
	var counter assertionCounter
	if err := xml.Unmarshal(rawResponseXML, &counter); err != nil {
		return 0, err
	}

	return len(counter.Assertions) + len(counter.EncryptedAssertions), nil
}

// CalculateSAMLTimeExpiry returns the time when a consumed SAML identifier (SAMLResponse or assertion) can be safely deleted,
// since by then any replay attempt would be rejected as expired. It uses whichever identifier's IssueInstant is most recent
// plus the allowed delay (crewjam's MaxIssueDelay).
func CalculateSAMLTimeExpiry(responseIssueInstant, assertionIssueInstant time.Time) time.Time {
	var (
		responseExpiration  = responseIssueInstant.Add(saml.MaxIssueDelay)
		assertionExpiration = assertionIssueInstant.Add(saml.MaxIssueDelay)
		latest              = responseExpiration
	)

	if assertionExpiration.After(latest) {
		latest = assertionExpiration
	}
	return latest
}

// extractUnnamespacedAssertionID returns the value of the unnamespaced XML attribute named ID on a SAML Assertion (e.g. ID="_assertion123").
// It ignores namespace declarations such as xmlns:ID="urn:example" and rejects missing, empty, or duplicate IDs.
func extractUnnamespacedAssertionID(attributes []xml.Attr) (string, error) {
	var assertionID string

	for _, attribute := range attributes {
		if attribute.Name.Local == "ID" && attribute.Name.Space == "" {
			if assertionID != "" {
				return "", errors.New("assertion contains multiple unnamespaced ID attributes")
			}
			if attribute.Value == "" {
				return "", errors.New("assertion ID is empty")
			}
			assertionID = attribute.Value
		}
	}

	if assertionID == "" {
		return "", errors.New("assertion is missing an unnamespaced ID attribute")
	}

	return assertionID, nil
}

// decryptEncryptedAssertion returns the plaintext XML of an encrypted assertion element from the original raw SAMLResponse.
// [Client.ParseResponse] invokes it after crewjam validation and the multiple-assertion guard.
// When upgrading github.com/crewjam/saml, compare its findChildren and decryptElement paths with this helper
// so AssertionID still comes from the assertion crewjam validated.
func decryptEncryptedAssertion(serviceProvider *saml.ServiceProvider, rawResponseXML []byte) ([]byte, error) {
	var (
		responseDocument     = etree.NewDocument()
		decryptionKey    any = serviceProvider.Key
	)

	if err := responseDocument.ReadFromBytes(rawResponseXML); err != nil {
		return nil, fmt.Errorf("failed to parse encrypted SAMLResponse: %w", err)
	}
	responseElement := responseDocument.Root()
	if responseElement == nil {
		return nil, errors.New("encrypted SAMLResponse has no root element")
	}

	encryptedAssertionElement, err := findOneChildByNamespace(responseElement,
		"urn:oasis:names:tc:SAML:2.0:assertion", "EncryptedAssertion")
	if err != nil {
		return nil, err
	}
	encryptedDataElement, err := findOneChildByNamespace(encryptedAssertionElement,
		"http://www.w3.org/2001/04/xmlenc#", "EncryptedData")
	if err != nil {
		return nil, err
	}

	// match crewjam's direct EncryptedKey lookup. xmlenc.Decrypt also handles an EncryptedKey nested inside EncryptedData's KeyInfo
	if encryptedKeyElement := encryptedAssertionElement.FindElement("./EncryptedKey"); encryptedKeyElement != nil {
		decryptionKey, err = xmlenc.Decrypt(serviceProvider.Key, encryptedKeyElement)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt encrypted assertion key: %w", err)
		}
	}

	plaintextAssertionXML, err := xmlenc.Decrypt(decryptionKey, encryptedDataElement)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt encrypted assertion: %w", err)
	}
	return plaintextAssertionXML, nil
}

// findOneChildByNamespace finds exactly one direct child with the given XML namespace and name.
func findOneChildByNamespace(parentElement *etree.Element, namespaceURI string, elementName string) (*etree.Element, error) {
	var matchingChild *etree.Element
	for _, childElement := range parentElement.ChildElements() {
		if childElement.Tag != elementName || childElement.NamespaceURI() != namespaceURI {
			continue
		}
		if matchingChild != nil {
			return nil, fmt.Errorf("multiple %s children in namespace %q", elementName, namespaceURI)
		}
		matchingChild = childElement
	}
	if matchingChild == nil {
		return nil, fmt.Errorf("missing %s child in namespace %q", elementName, namespaceURI)
	}
	return matchingChild, nil
}
