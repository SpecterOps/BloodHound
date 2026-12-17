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
import { light } from './colors';

type RiskBadgePart = 'border' | 'fill';

const riskBadgeEntries = Object.entries(light.riskBadge);

/** CSS variables such as `--risk-badge-high-fill`, one per severity and part. */
export const riskBadgeCssVars = Object.fromEntries(
    riskBadgeEntries.flatMap(([severity, parts]) =>
        (Object.entries(parts) as [RiskBadgePart, string][]).map(([part, value]) => [
            `--risk-badge-${severity}-${part}`,
            value,
        ])
    )
);

/** Tailwind color entries such as `risk-badge-high`, reading one part's CSS variable. */
export const riskBadgeUtilityColors = (part: RiskBadgePart) =>
    Object.fromEntries(
        riskBadgeEntries.map(([severity]) => [`risk-badge-${severity}`, `var(--risk-badge-${severity}-${part})`])
    );
