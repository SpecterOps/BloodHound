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

import { combineReducers, configureStore, PreloadedState } from '@reduxjs/toolkit';
import { enableMapSet } from 'immer';
import Cookies from 'js-cookie';
import throttle from 'lodash/throttle';
import { TypedUseSelectorHook, useDispatch, useSelector } from 'react-redux';
import createSagaMiddleware from 'redux-saga';
import * as reducers from 'src/ducks';
import { GlobalViewState } from './ducks/global/types';

enableMapSet();

const sagaMiddleware = createSagaMiddleware();

const appReducer = combineReducers({
    ...reducers,
});

export type RootState = ReturnType<typeof appReducer>;

export const rootReducer = (state: any, action: any): RootState => {
    return appReducer(state, action);
};

const loadState = (): PreloadedState<RootState> => {
    try {
        const serializedState = localStorage.getItem('persistedState');

        if (serializedState === null) {
            return {};
        }
        return JSON.parse(serializedState);
    } catch (error) {
        return {};
    }
};

type PersistedState = {
    auth: { sessionToken: string | null };
    global: {
        view: {
            darkMode: GlobalViewState['darkMode'];
            autoRunQueries: GlobalViewState['autoRunQueries'];
            notifications: GlobalViewState['notifications'];
            exploreLayout: GlobalViewState['exploreLayout'];
            isExploreTableSelected: GlobalViewState['isExploreTableSelected'];
            isExploreLayoutSelected: GlobalViewState['isExploreLayoutSelected'];
            selectedExploreTableColumns: GlobalViewState['selectedExploreTableColumns'];
            pinnedExploreTableColumns?: string[];
            timeoutSetting: GlobalViewState['timeoutSetting'];
            isExploreGraphHighlight: GlobalViewState['isExploreGraphHighlight'];
            isExploreGraphLabelClip: GlobalViewState['isExploreGraphLabelClip'];
        };
    };
};

const saveState = (state: PersistedState) => {
    try {
        const serializedState = JSON.stringify(state);
        localStorage.setItem('persistedState', serializedState);
    } catch (error) {
        // Ignore
    }
};

const initialState = loadState();

// If this is a SAML login, we need to override any persisted session token
const SAMLToken = Cookies.get('token');
if (SAMLToken !== undefined) {
    initialState.auth = Object.assign({}, initialState.auth, { sessionToken: SAMLToken });
    Cookies.remove('token');
}

const initStore = (preloadedState: PreloadedState<RootState>) => {
    return configureStore({
        reducer: rootReducer,
        preloadedState: preloadedState,
        middleware: (getDefaultMiddleware) => {
            return [...getDefaultMiddleware({ serializableCheck: false }), sagaMiddleware];
        },
    });
};

export const store = initStore(initialState);

// Persist the session token in local storage
store.subscribe(
    throttle(() => {
        const state = store.getState();
        saveState({
            auth: { sessionToken: state.auth.sessionToken },
            global: {
                view: {
                    darkMode: state.global.view.darkMode,
                    autoRunQueries: state.global.view.autoRunQueries,
                    notifications: [],
                    exploreLayout: state.global.view.exploreLayout,
                    isExploreTableSelected: state.global.view.isExploreTableSelected,
                    isExploreLayoutSelected: state.global.view.isExploreLayoutSelected,
                    selectedExploreTableColumns: state.global.view.selectedExploreTableColumns,
                    pinnedExploreTableColumns: state.global.view.pinnedExploreTableColumns,
                    timeoutSetting: state.global.view.timeoutSetting,
                    isExploreGraphHighlight: state.global.view.isExploreGraphHighlight,
                    isExploreGraphLabelClip: state.global.view.isExploreGraphLabelClip,
                },
            },
        });
    }, 1000)
);

export type AppState = ReturnType<typeof store.getState>;
export const useAppSelector: TypedUseSelectorHook<AppState> = useSelector;

export type AppDispatch = typeof store.dispatch;
export const useAppDispatch = () => useDispatch<AppDispatch>();
