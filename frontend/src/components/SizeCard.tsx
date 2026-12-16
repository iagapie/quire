import { forwardRef, useEffect, useState, type ReactElement, type ReactNode } from 'react'
import * as Tooltip from '@radix-ui/react-tooltip'
import { Database, KeyRound, Server } from 'lucide-react'
import { errorMessage, type SessionInfo, type TableSize } from '../lib/api'
import { formatBytes, formatNumber } from '../lib/utils'
import { Spinner } from './ui'

// The popups of the sidebar rows. A table or collection shows its size: total, data,
// indexes, and each index, read when the pointer rests on the row. A connection shows
// its server version and build.

const TTL_MS = 60_000
const MAX_INDEXES = 10
const cache = new Map<string, { at: number; size: Promise<TableSize> }>()

/** Reads a size at most once a minute per key, so moving over rows stays cheap. */
function cachedSize(key: string, load: () => Promise<TableSize>): Promise<TableSize> {
  const hit = cache.get(key)
  if (hit && Date.now() - hit.at < TTL_MS) return hit.size
  const size = load()
  cache.set(key, { at: Date.now(), size })
  size.catch(() => cache.delete(key)) // a failed read is tried again next time
  return size
}

const bytes = (n: number) => (n >= 0 ? formatBytes(n) : '—')

/** Wraps a tree row: resting the pointer on it opens the card beside it. */
export function SizeHover({ children, card }: { children: ReactElement; card: ReactNode }) {
  return (
    <Tooltip.Root delayDuration={450}>
      {children}
      <Tooltip.Portal>
        <Tooltip.Content
          side="right"
          align="start"
          sideOffset={12}
          collisionPadding={10}
          className="glass-float liquid-pop z-50 w-76 rounded-2xl p-3.5 text-xs text-fg"
        >
          {card}
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  )
}

/** The row the card opens from; keyboard focus alone does not open it. Passes on the
 *  props and ref of an outer trigger (the context menu's). */
export const SizeTrigger = forwardRef<HTMLButtonElement, Tooltip.TooltipTriggerProps>(({ onFocus, ...props }, ref) => (
  <Tooltip.Trigger
    ref={ref}
    asChild
    {...props}
    onFocus={(e) => {
      onFocus?.(e)
      e.preventDefault()
    }}
  />
))
SizeTrigger.displayName = 'SizeTrigger'

function CardHeader({ icon, name, subtitle }: { icon: ReactNode; name: string; subtitle?: ReactNode }) {
  return (
    <div className="flex items-start gap-2">
      <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent">{icon}</span>
      <div className="min-w-0 flex-1">
        <div className="truncate text-[13px] font-semibold">{name}</div>
        {subtitle && <div className="truncate text-[11px] text-faint">{subtitle}</div>}
      </div>
    </div>
  )
}

/** The server version and build, read when the connection opened. */
export function ServerCard({ session, subtitle }: { session: SessionInfo; subtitle: string }) {
  return (
    <div className="flex flex-col gap-3">
      <CardHeader icon={<Server size={13} />} name={session.name} subtitle={subtitle} />
      {session.serverVersion && (
        <div>
          <div className="text-[11px] tracking-wide text-faint uppercase">Version</div>
          <div className="text-[15px] leading-tight font-semibold break-words">{session.serverVersion}</div>
        </div>
      )}
      {session.serverBuild && (
        <div className="border-t border-line pt-2.5">
          <div className="text-[11px] tracking-wide text-faint uppercase">Build</div>
          <div className="mt-0.5 font-mono text-[11px] break-words whitespace-pre-line text-muted">{session.serverBuild}</div>
        </div>
      )}
    </div>
  )
}

export function SizeCard({
  cacheKey,
  load,
  name,
  subtitle,
  hint,
}: {
  cacheKey: string
  load: () => Promise<TableSize>
  name: string
  subtitle?: ReactNode
  hint?: string
}) {
  const [size, setSize] = useState<TableSize | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let live = true
    cachedSize(cacheKey, load).then(
      (s) => live && setSize(s),
      (e) => live && setError(errorMessage(e)),
    )
    return () => {
      live = false
    }
    // load is a fresh closure on every render; the key says what it reads.
  }, [cacheKey])

  const indexes = [...(size?.indexes ?? [])].sort((a, b) => b.bytes - a.bytes)
  const largest = Math.max(1, ...indexes.map((i) => i.bytes))
  const known = size && size.dataBytes >= 0 && size.indexBytes >= 0 && size.dataBytes + size.indexBytes > 0
  const dataShare = known ? (size.dataBytes / (size.dataBytes + size.indexBytes)) * 100 : 0

  return (
    <div className="flex flex-col gap-3">
      <CardHeader icon={<Database size={13} />} name={name} subtitle={subtitle} />

      {error ? (
        <p className="text-muted">{/not supported/i.test(error) ? 'This database does not report table sizes.' : error}</p>
      ) : !size ? (
        <div className="flex items-center gap-2 py-3 text-muted">
          <Spinner size={13} /> Reading sizes…
        </div>
      ) : (
        <>
          <div className="flex items-end justify-between gap-3">
            <div>
              <div className="text-[11px] tracking-wide text-faint uppercase">Total</div>
              <div className="text-[22px] leading-tight font-semibold tabular-nums">{bytes(size.totalBytes)}</div>
            </div>
            {size.rows >= 0 && (
              <div className="text-right">
                <div className="text-[11px] tracking-wide text-faint uppercase">Rows</div>
                <div className="text-[13px] font-medium tabular-nums">≈ {formatNumber(size.rows)}</div>
              </div>
            )}
          </div>

          {known && (
            <div className="flex h-2 overflow-hidden rounded-full bg-sunken shadow-[inset_0_1px_2px_rgb(0_0_0/0.12)]" aria-hidden>
              <span className="liquid-bar h-full bg-accent" style={{ width: `${dataShare}%` }} />
              <span className="liquid-bar h-full bg-syn-type" style={{ width: `${100 - dataShare}%` }} />
            </div>
          )}

          <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
            <dt className="flex items-center gap-1.5 text-muted">
              <span className="size-2 rounded-full bg-accent" /> Data
            </dt>
            <dd className="text-right font-medium tabular-nums">{bytes(size.dataBytes)}</dd>
            <dt className="flex items-center gap-1.5 text-muted">
              <span className="size-2 rounded-full bg-syn-type" /> Indexes
            </dt>
            <dd className="text-right font-medium tabular-nums">{bytes(size.indexBytes)}</dd>
          </dl>

          {indexes.length > 0 && (
            <div className="flex flex-col gap-1.5 border-t border-line pt-2.5">
              <div className="text-[11px] tracking-wide text-faint uppercase">Each index</div>
              {indexes.slice(0, MAX_INDEXES).map((ix) => (
                <div key={ix.name} className="flex flex-col gap-0.5">
                  <div className="flex items-center gap-1.5">
                    <KeyRound size={11} className="shrink-0 text-faint" />
                    <span className="min-w-0 flex-1 truncate font-mono text-[11px]">{ix.name}</span>
                    <span className="shrink-0 font-medium tabular-nums">{bytes(ix.bytes)}</span>
                  </div>
                  {ix.bytes >= 0 && (
                    <div className="ml-4 h-1 overflow-hidden rounded-full bg-sunken">
                      <span className="liquid-bar block h-full rounded-full bg-syn-type/70" style={{ width: `${Math.max(2, (ix.bytes / largest) * 100)}%` }} />
                    </div>
                  )}
                </div>
              ))}
              {indexes.length > MAX_INDEXES && <div className="text-faint">+{indexes.length - MAX_INDEXES} more</div>}
            </div>
          )}
        </>
      )}

      {hint && <div className="border-t border-line pt-2 text-[11px] text-faint">{hint}</div>}
    </div>
  )
}
