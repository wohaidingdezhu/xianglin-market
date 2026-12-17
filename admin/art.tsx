const drawings = {
  products: 'M4 8 12 4l8 4v9l-8 4-8-4z M4 8l8 4 8-4 M12 12v9 M8 6l8 4',
  sellers:
    'M3 10l2-6h14l2 6a3 3 0 0 1-6 0 3 3 0 0 1-6 0 3 3 0 0 1-6 0ZM5 13v7h14v-7M9 20v-5h6v5',
  orders: 'M7 3h10l2 2v16l-3-2-4 2-4-2-3 2V5zM9 8h6M9 12h6M9 16h2',
  reports: 'M5 21V4c5-4 9 4 15 0v10c-6 4-10-4-15 0',
  check: 'M5 12l4.5 4.5L19 7',
  close: 'M6 6l12 12M18 6 6 18',
  refresh: 'M20 11a8 8 0 1 0-2 6M20 5v6h-6',
  search: 'M18 10.5A7.5 7.5 0 1 1 3 10.5a7.5 7.5 0 1 1 15 0ZM16 16l5 5',
  pin: 'M19 10c0 5-7 11-7 11s-7-6-7-11a7 7 0 1 1 14 0ZM14.5 10a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Z',
  verified:
    'M12 3c3 2 5 2 8 3 0 8-2 12-8 15-6-3-8-7-8-15 3-1 5-1 8-3ZM8.5 11.5l2.5 2.5 4.5-5',
  next: 'M9 5l7 7-7 7',
  prev: 'M15 5l-7 7 7 7',
  copy: 'M9 9h11v12H9zM15 6V3H4v12h2',
  exit: 'M11 4H4v16h7M10 12h11l-4-4M21 12l-4 4',
  expand: 'M9 4H4v5m11-5h5v5m0 6v5h-5M4 15v5h5',
  reset: 'M4 5v6h6M4 11a8 8 0 1 1 2 6',
  user: 'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0ZM5 20a7 6 0 1 1 14 0Z',
  info: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 11v5m0-9v.5',
}
export function Icon({
  name,
  size = 18,
}: {
  name: keyof typeof drawings
  size?: number
}) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={drawings[name]} />
    </svg>
  )
}
export function Brand() {
  return (
    <div className="brand">
      <svg viewBox="0 0 44 44" width="42" height="42" aria-hidden="true">
        <rect width="44" height="44" fill="#C65723" rx="13" />
        <path
          d="M8 20 21 9q1-1 2 0l13 11M12 19v14h20V19"
          fill="none"
          stroke="#fff8ea"
          strokeWidth="3.1"
          strokeLinejoin="round"
          strokeLinecap="round"
        />
        <path
          d="M22 32c0-7 2-10 7-11q0 7-7 8M22 32q-1-8-7-9 0 6 7 7"
          fill="#ffda91"
          stroke="#ffda91"
          strokeWidth="1.2"
        />
      </svg>
      <strong>
        乡邻集<small>运营工作台</small>
      </strong>
    </div>
  )
}
