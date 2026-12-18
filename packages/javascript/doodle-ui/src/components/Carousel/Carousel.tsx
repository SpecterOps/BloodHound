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

import { faChevronLeft, faChevronRight } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { EmblaCarouselType } from 'embla-carousel';
import Autoplay from 'embla-carousel-autoplay';
import useEmblaCarousel, { type UseEmblaCarouselType } from 'embla-carousel-react';
import * as React from 'react';

import { Button } from '../Button';
import { IconButton } from '../IconButton';
import { cn } from '../utils';
import {
    carouselIndicatorClasses,
    carouselItemClasses,
    carouselSelectedIndicatorClasses,
    carouselStyles,
} from './Carousel.styles';

type CarouselApi = UseEmblaCarouselType[1];
type UseCarouselParameters = Parameters<typeof useEmblaCarousel>;
type CarouselOptions = UseCarouselParameters[0];

type CarouselProps = {
    opts?: CarouselOptions;
    autoplay?: boolean;
    orientation?: 'horizontal' | 'vertical';
    setApi?: (api: CarouselApi) => void;
};

type CarouselContextProps = {
    carouselRef: ReturnType<typeof useEmblaCarousel>[0];
    api: ReturnType<typeof useEmblaCarousel>[1];
    scrollPrev: () => void;
    scrollNext: () => void;
    onDotButtonClick: (index: number) => void;
    selectedIndex: number;
    scrollSnaps: number[];
    canScrollPrev: boolean;
    canScrollNext: boolean;
} & CarouselProps;

const CarouselContext = React.createContext<CarouselContextProps | null>(null);

function useCarousel() {
    const context = React.useContext(CarouselContext);

    if (!context) {
        throw new Error('useCarousel must be used within a <Carousel />');
    }

    return context;
}

const Carousel = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement> & CarouselProps>(
    ({ orientation = 'horizontal', autoplay = false, opts, setApi, className, children, ...props }, ref) => {
        const [carouselRef, api] = useEmblaCarousel(
            {
                ...opts,
                axis: orientation === 'horizontal' ? 'x' : 'y',
            },
            [...(autoplay ? [Autoplay()] : [])]
        );
        const [canScrollPrev, setCanScrollPrev] = React.useState(false);
        const [canScrollNext, setCanScrollNext] = React.useState(false);
        const [selectedIndex, setSelectedIndex] = React.useState(0);
        const [scrollSnaps, setScrollSnaps] = React.useState<number[]>([]);

        const onDotButtonClick = React.useCallback(
            (index: number) => {
                if (!api) return;
                api.scrollTo(index);
            },
            [api]
        );

        const onInit = React.useCallback((api: EmblaCarouselType) => {
            setScrollSnaps(api.scrollSnapList());
        }, []);

        const onSelect = React.useCallback((api: CarouselApi) => {
            if (!api) {
                return;
            }
            setCanScrollPrev(api.canScrollPrev());
            setCanScrollNext(api.canScrollNext());
            setSelectedIndex(api.selectedScrollSnap());
        }, []);

        const scrollPrev = React.useCallback(() => {
            api?.scrollPrev();
        }, [api]);

        const scrollNext = React.useCallback(() => {
            api?.scrollNext();
        }, [api]);

        const handleKeyDown = React.useCallback(
            (event: React.KeyboardEvent<HTMLDivElement>) => {
                if (event.key === 'ArrowLeft') {
                    event.preventDefault();
                    scrollPrev();
                } else if (event.key === 'ArrowRight') {
                    event.preventDefault();
                    scrollNext();
                }
            },
            [scrollPrev, scrollNext]
        );

        React.useEffect(() => {
            if (!api || !setApi) {
                return;
            }

            setApi(api);
        }, [api, setApi]);

        React.useEffect(() => {
            if (!api) {
                return;
            }
            onInit(api);
            onSelect(api);
            api.on('reInit', onInit);
            api.on('reInit', onSelect);
            api.on('select', onSelect);

            return () => {
                api?.off('select', onSelect);
            };
        }, [api, onInit, onSelect]);

        return (
            <CarouselContext.Provider
                value={{
                    carouselRef,
                    api: api,
                    opts,
                    orientation: orientation || (opts?.axis === 'y' ? 'vertical' : 'horizontal'),
                    scrollPrev,
                    scrollNext,
                    selectedIndex,
                    scrollSnaps,
                    canScrollPrev,
                    canScrollNext,
                    onDotButtonClick,
                }}>
                <div
                    ref={ref}
                    onKeyDownCapture={handleKeyDown}
                    className={cn(carouselStyles.root, className)}
                    role='region'
                    aria-roledescription='carousel'
                    {...props}>
                    {children}
                </div>
            </CarouselContext.Provider>
        );
    }
);
Carousel.displayName = 'Carousel';

const CarouselContent = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
    ({ className, ...props }, ref) => {
        const { carouselRef, orientation } = useCarousel();

        return (
            <div ref={carouselRef} className={carouselStyles.viewport}>
                <div
                    ref={ref}
                    className={cn(
                        carouselStyles.content,
                        carouselStyles.contentOrientation[orientation ?? 'vertical'],
                        className
                    )}
                    {...props}
                />
            </div>
        );
    }
);
CarouselContent.displayName = 'CarouselContent';

const CarouselItem = React.forwardRef<HTMLDivElement, React.HTMLAttributes<HTMLDivElement>>(
    ({ className, ...props }, ref) => {
        const { orientation } = useCarousel();

        return (
            <div
                ref={ref}
                role='group'
                aria-roledescription='slide'
                className={cn(
                    carouselItemClasses,
                    carouselStyles.itemOrientation[orientation ?? 'vertical'],
                    className
                )}
                {...props}
            />
        );
    }
);
CarouselItem.displayName = 'CarouselItem';

type CarouselPrevProps = Omit<React.ComponentPropsWithoutRef<typeof IconButton>, 'children'>;

const CarouselPrev = React.forwardRef<HTMLButtonElement, CarouselPrevProps>(({ ...props }, ref) => {
    const { scrollPrev, canScrollPrev } = useCarousel();

    return (
        <IconButton name='Previous slide' ref={ref} size={12} disabled={!canScrollPrev} onClick={scrollPrev} {...props}>
            <FontAwesomeIcon icon={faChevronLeft} />
        </IconButton>
    );
});
CarouselPrev.displayName = 'CarouselPrev';

const CarouselDots = React.forwardRef<HTMLButtonElement, React.ComponentProps<typeof Button>>(() => {
    const { selectedIndex, onDotButtonClick, scrollSnaps } = useCarousel();

    return (
        <div className={carouselStyles.dots}>
            {scrollSnaps.map((_, index) => {
                const isCurrent = selectedIndex === index;

                return (
                    <button
                        key={index}
                        aria-label={
                            isCurrent
                                ? `Current item, ${index + 1} of ${scrollSnaps.length}`
                                : `Go to item ${index + 1} of ${scrollSnaps.length}`
                        }
                        aria-current={isCurrent ? 'true' : undefined}
                        className={cn(
                            carouselIndicatorClasses,
                            index === selectedIndex && carouselSelectedIndicatorClasses
                        )}
                        onClick={() => onDotButtonClick(index)}></button>
                );
            })}
        </div>
    );
});
CarouselDots.displayName = 'CarouselDots';

type CarouselNextProps = Omit<React.ComponentPropsWithoutRef<typeof IconButton>, 'children'>;

const CarouselNext = React.forwardRef<HTMLButtonElement, CarouselNextProps>(({ ...props }, ref) => {
    const { scrollNext, canScrollNext } = useCarousel();

    return (
        <IconButton name='Next slide' ref={ref} size={12} disabled={!canScrollNext} onClick={scrollNext} {...props}>
            <FontAwesomeIcon icon={faChevronRight} />
        </IconButton>
    );
});
CarouselNext.displayName = 'CarouselNext';

export { Carousel, CarouselContent, CarouselDots, CarouselItem, CarouselNext, CarouselPrev, type CarouselApi };
