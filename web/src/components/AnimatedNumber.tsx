const DIGITS = '0123456789'.split('')

/**
 * AnimatedNumber zeigt eine Zahl als Tacho-Ziffernwalze: jede Stelle ist ein
 * senkrechter Streifen 0–9, der beim Wertwechsel an die neue Ziffer rollt.
 * Die Stellen werden von rechts nummeriert, damit bestehende Ziffern ihre
 * Animation behalten, wenn eine Stelle dazukommt (99 → 100).
 */
export function AnimatedNumber({ value }: { value: number }) {
  const n = Math.trunc(value)
  const digits = String(Math.abs(n)).split('')
  return (
    <span className="odo" role="img" aria-label={String(n)}>
      {n < 0 && (
        <span className="odo__sign" aria-hidden>
          −
        </span>
      )}
      {digits.map((d, i) => (
        <span key={digits.length - i} className="odo__col" aria-hidden>
          <span className="odo__strip" style={{ transform: `translateY(${-Number(d)}em)` }}>
            {DIGITS.map((x) => (
              <span key={x}>{x}</span>
            ))}
          </span>
        </span>
      ))}
    </span>
  )
}
