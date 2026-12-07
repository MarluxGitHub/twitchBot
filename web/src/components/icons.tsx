import type { SVGProps } from 'react'

/** Schlichte Inline-SVG-Icons (kein Icon-Font, keine externen Requests – OBS lädt offline). */
type P = SVGProps<SVGSVGElement>
const base = (p: P): P => ({
  width: '1em',
  height: '1em',
  viewBox: '0 0 24 24',
  fill: 'currentColor',
  'aria-hidden': true,
  ...p,
})

export const SkullIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 2C6.9 2 3 5.7 3 10.4c0 2.7 1.3 5 3.3 6.5V20a1 1 0 0 0 1 1H9v-2h2v2h2v-2h2v2h1.7a1 1 0 0 0 1-1v-3.1c2-1.5 3.3-3.800 3.300-6.500C21 5.700 17.100 2 12 2Zm-3.500 12a2.200 2.200 0 1 1 0-4.400 2.200 2.200 0 0 1 0 4.400Zm7 0a2.200 2.200 0 1 1 0-4.400 2.200 2.200 0 0 1 0 4.400ZM12 15.500l-1.200-2h2.400l-1.200 2Z" />
  </svg>
)

export const HeartIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 21.350l-1.450-1.320C5.400 15.360 2 12.280 2 8.500 2 5.420 4.420 3 7.500 3c1.740 0 3.410.810 4.500 2.090C13.090 3.810 14.760 3 16.500 3 19.580 3 22 5.420 22 8.500c0 3.780-3.400 6.860-8.550 11.540L12 21.350z" />
  </svg>
)

export const EyeIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 5c5 0 9.300 3.200 11 7-1.700 3.800-6 7-11 7S2.700 15.800 1 12c1.700-3.800 6-7 11-7Zm0 3a4 4 0 1 0 0 8 4 4 0 0 0 0-8Zm0 2a2 2 0 1 1 0 4 2 2 0 0 1 0-4Z" />
  </svg>
)

export const ClockIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20Zm1 5v5.200l3.700 2.200-.9 1.500L11 13V7h2Z" />
  </svg>
)

export const CrownIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M3 8l4.500 4L12 5l4.500 7L21 8l-2 11H5L3 8Z" />
  </svg>
)

export const StarIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 2l3.090 6.260L22 9.270l-5 4.870 1.180 6.880L12 17.770l-6.180 3.250L7 14.140 2 9.270l6.910-1.010L12 2z" />
  </svg>
)

export const GiftIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M20 7h-2.180A3 3 0 0 0 12 4.500 3 3 0 0 0 6.180 7H4a1 1 0 0 0-1 1v3h18V8a1 1 0 0 0-1-1ZM9 7a1 1 0 1 1 0-2 1 1 0 0 1 0 2Zm6 0a1 1 0 1 1 0-2 1 1 0 0 1 0 2ZM4 13v6a2 2 0 0 0 2 2h5v-8H4Zm9 0v8h5a2 2 0 0 0 2-2v-6h-7Z" />
  </svg>
)

export const BitsIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 2 3 9.500 12 22l9-12.500L12 2Zm0 4.200 4.800 4H7.200L12 6.200Z" />
  </svg>
)

export const RaidIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M3 12l7-7v4h11v6H10v4L3 12Z" />
  </svg>
)

export const SparkleIcon = (p: P) => (
  <svg {...base(p)}>
    <path d="M12 2l2.400 7.600L22 12l-7.600 2.400L12 22l-2.400-7.600L2 12l7.600-2.400L12 2Z" />
  </svg>
)
