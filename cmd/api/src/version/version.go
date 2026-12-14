// Copyright 2023 Specter Ops, Inc.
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

package version

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	Prefix = "v"

	// Capture group indices for the semver parsing regex
	majorCaptureGroup      = 1
	minorCaptureGroup      = 2
	patchCaptureGroup      = 3
	prereleaseCaptureGroup = 4
)

var (
	// See: https://semver.org/#is-there-a-suggested-regular-expression-regex-to-check-a-semver-string
	semverParsingRegex = regexp.MustCompile(`^(?P<major>0|[1-9]\d*)\.(?P<minor>0|[1-9]\d*)\.(?P<patch>0|[1-9]\d*)(?:-(?P<prerelease>(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+(?P<buildmetadata>[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)

	ErrUnexpectedVersionFormat = errors.New("expected version to be formatted: <major>.<minor>.<patch>[-<prerelease>]")
	ErrMissingPrefix           = fmt.Errorf("prefix `%s` is missing", Prefix)

	// DevelopmentVersion is the default version stamped into local and integration builds that do not set ldflags.
	DevelopmentVersion = Version{
		Major: 999,
		Minor: 999,
		Patch: 999,
	}
)

type Version struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

func (s *Version) IsPrerelease() bool {
	return s.Prerelease != ""
}

// IsDevelopment returns true if this version matches the default development version.
func (s Version) IsDevelopment() bool {
	return s.Equals(DevelopmentVersion)
}

func (s *Version) unmarshal(buffer []byte, unmarshalFunc func(buffer []byte, target any) error) error {
	var rawValue string

	if err := unmarshalFunc(buffer, &rawValue); err != nil {
		return err
	}

	if parsedVersion, err := Parse(rawValue); err != nil {
		return err
	} else {
		s.Major = parsedVersion.Major
		s.Minor = parsedVersion.Minor
		s.Patch = parsedVersion.Patch
		s.Prerelease = parsedVersion.Prerelease
	}

	return nil
}

func (s *Version) UnmarshalJSON(buffer []byte) error {
	return s.unmarshal(buffer, json.Unmarshal)
}

func (s Version) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

func (s Version) LessThan(other Version) bool {
	return s.Major < other.Major ||
		(s.Major == other.Major && (s.Minor < other.Minor ||
			(s.Minor == other.Minor && s.Patch < other.Patch)))
}

func (s Version) GreaterThan(other Version) bool {
	return s.Major > other.Major ||
		(s.Major == other.Major && (s.Minor > other.Minor ||
			(s.Minor == other.Minor && s.Patch > other.Patch)))
}

func (s Version) Equals(other Version) bool {
	return s.Major == other.Major && s.Minor == other.Minor && s.Patch == other.Patch
}

func (s Version) String() string {
	if s.Prerelease != "" {
		return fmt.Sprintf("%s%d.%d.%d-%s", Prefix, s.Major, s.Minor, s.Patch, s.Prerelease)
	}

	return fmt.Sprintf("%s%d.%d.%d", Prefix, s.Major, s.Minor, s.Patch)
}

func Parse(rawVersion string) (Version, error) {
	if !strings.HasPrefix(rawVersion, Prefix) {
		return Version{}, fmt.Errorf("%w: version string %s", ErrMissingPrefix, rawVersion)
	}

	if matches := semverParsingRegex.FindAllStringSubmatch(rawVersion[1:], 1); len(matches) != 1 {
		return Version{}, ErrUnexpectedVersionFormat
	} else {
		// Map to the first set of capture groups
		versionParts := matches[0]

		return newVersion(versionParts[majorCaptureGroup], versionParts[minorCaptureGroup], versionParts[patchCaptureGroup], versionParts[prereleaseCaptureGroup])
	}
}

// SemVer is a full semantic version with a lowercase v prefix.
type SemVer string

// ParseSemVer accepts a full semantic version with a required lowercase v prefix.
func ParseSemVer(rawVersion string) (SemVer, error) {
	if bareVersion, hasPrefix := strings.CutPrefix(rawVersion, Prefix); !hasPrefix {
		return "", fmt.Errorf("%w: version string %s", ErrMissingPrefix, rawVersion)
	} else if !semverParsingRegex.MatchString(bareVersion) {
		return "", ErrUnexpectedVersionFormat
	}
	return SemVer(rawVersion), nil
}

// HasBuildMetadata reports whether the version carries a `+` build metadata suffix.
func (s SemVer) HasBuildMetadata() bool {
	return semver.Build(string(s)) != ""
}

// Compare orders versions by SemVer precedence, ignoring build metadata.
func (s SemVer) Compare(other SemVer) int {
	return semver.Compare(string(s), string(other))
}
