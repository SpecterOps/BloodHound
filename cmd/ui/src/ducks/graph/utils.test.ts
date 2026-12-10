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

import { getDistanceBetween, getNodeOffset } from 'src/ducks/graph/utils';

describe('getDistanceBetween', () => {
    it('returns the distance between two coordinates', () => {
        expect(getDistanceBetween({ x: 3, y: 0 }, { x: 0, y: 4 })).toEqual(5);
    });
});

describe('getNodeOffset', () => {
    it('returns the difference between the node and the position', () => {
        expect(getNodeOffset({ x: 2, y: 1 }, { x: 3, y: 2 })).toEqual({ x: 1, y: 1 });
    });
});
