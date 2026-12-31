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
import { darkTokens, lightTokens } from '../tailwind/plugin';
import { legacyTokens } from './legacyTokens';

const currentTokens = new Set([...Object.keys(lightTokens), ...Object.keys(darkTokens)]);

const variableTargets = (target: (typeof legacyTokens)[number]['target']) =>
    (typeof target === 'string' ? [target] : target ? [target.light, target.dark] : []).filter((value) =>
        value.startsWith('--')
    );

describe('legacyTokens', () => {
    it('lists only variables that are no longer defined', () => {
        // A removed variable that comes back makes the Legacy tokens page wrong. Delete its row, or remove it again.
        const reintroduced = legacyTokens
            .filter((token) => token.legacy.startsWith('--') && token.group !== 'Kept name, new color')
            .filter((token) => currentTokens.has(token.legacy))
            .map((token) => token.legacy);
        expect(reintroduced).toEqual([]);
    });

    it('points every replacement at a variable that still exists', () => {
        // Otherwise the "after" swatch is empty and the page tells people to use a token that is gone.
        const missing = legacyTokens.flatMap((token) =>
            variableTargets(token.target)
                .filter((variable) => !currentTokens.has(variable))
                .map((variable) => `${token.legacy} → ${variable}`)
        );
        expect(missing).toEqual([]);
    });
});
