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

import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogOverlay,
    DialogPortal,
    DialogTitle,
    VisuallyHidden,
} from 'doodle-ui';
import { UpdateUserRequest } from 'js-client-library';
import React, { useRef } from 'react';
import UpdateUserForm from '../UpdateUserForm';

const UpdateUserDialog: React.FC<{
    error: any;
    hasSelectedSelf: boolean;
    isLoading: boolean;
    onToggle: () => void;
    onSave: (user: UpdateUserRequest) => Promise<any>;
    open?: boolean;
    showEnvironmentAccessControls?: boolean;
    userId: string;
}> = ({ error, hasSelectedSelf, isLoading, onToggle, onSave, open, showEnvironmentAccessControls, userId }) => {
    const titleRef = useRef<HTMLHeadingElement>(null);

    const handleOnSave = (user: UpdateUserRequest) => {
        onSave(user)
            .then(() => onToggle())
            .catch((err) => console.error(err));
    };

    return (
        <Dialog open={open} onOpenChange={onToggle} data-testid='manage-users_update-user-dialog'>
            <DialogPortal>
                <DialogOverlay>
                    <DialogContent
                        maxWidth='lg'
                        className='!bg-transparent shadow-none max-h-screen overflow-y-auto focus-visible:!outline-none'
                        onOpenAutoFocus={(event) => {
                            if (!titleRef.current) return;

                            // The title stays mounted when the loading panel is replaced by the form.
                            event.preventDefault();
                            titleRef.current.focus({ preventScroll: true });
                        }}
                        data-testid='update-user-dialog'>
                        <VisuallyHidden asChild>
                            <DialogTitle ref={titleRef} tabIndex={-1} className='focus:outline-none'>
                                Update User Dialog
                            </DialogTitle>
                        </VisuallyHidden>
                        <VisuallyHidden asChild>
                            <DialogDescription>Update User Dialog</DialogDescription>
                        </VisuallyHidden>
                        <UpdateUserForm
                            error={error}
                            isLoading={isLoading}
                            onSubmit={handleOnSave}
                            hasSelectedSelf={hasSelectedSelf}
                            showEnvironmentAccessControls={showEnvironmentAccessControls}
                            userId={userId}
                        />
                    </DialogContent>
                </DialogOverlay>
            </DialogPortal>
        </Dialog>
    );
};

export default UpdateUserDialog;
