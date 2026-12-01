import { useEffect, useMemo, useState } from 'react'
import { CheckSquare, MinusSquare, Search, Square } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { ReferentialScope } from '@/api/referential'
import { useAuthorNames } from '@/api/referentialHooks'
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from '@/components/ui/accordion'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import {
  type ActiveFilters,
  FILTER_ANY_VALUE,
  type FilterModes,
  type FilterValueState,
  cycleFilterValue,
} from '@/lib/browseFilters'

export interface FilterOption {
  value: string
  label: string
}

export interface FilterGroup {
  key: string
  label: string
  /** Static or referential-driven options. Author search groups omit them. */
  options?: FilterOption[]
  /** Show the any/all match-mode toggle (legacy anyAllSelector). */
  anyAll?: boolean
  /** Prepend the "Any" meta row mapping to isNotNull/isNull semantics. */
  metaAnyNone?: boolean
  /** Author role key: renders a search-input driven group instead of static options. */
  authorRole?: string
}

export interface SortOption {
  value: string
  label: string
}

interface FilterDrawerProps {
  open: boolean
  onClose: () => void
  groups: FilterGroup[]
  filters: ActiveFilters
  modes: FilterModes
  onChange: (filters: ActiveFilters, modes: FilterModes) => void
  sortOptions: SortOption[]
  sort: string
  onSortChange: (sort: string) => void
  onReset: () => void
  /** Scoping for author search queries (library/collection/series/readlist). */
  authorScope?: ReferentialScope
}

function stateOf(values: FilterValueState[] | undefined, value: string): FilterValueState | undefined {
  return values?.find((entry) => entry.value === value)
}

export function FilterDrawer({
  open,
  onClose,
  groups,
  filters,
  modes,
  onChange,
  sortOptions,
  sort,
  onSortChange,
  onReset,
  authorScope,
}: FilterDrawerProps) {
  const { t } = useTranslation()

  const cycle = (key: string, value: string) => {
    const current = filters[key] ?? []
    const { values, addedExclude } = cycleFilterValue(current, value)
    const nextModes = { ...modes }
    // Exclusions only make sense in allOf mode; force it like legacy does.
    if (addedExclude) nextModes[key] = true
    else if (values.length === 0) delete nextModes[key]
    onChange({ ...filters, [key]: values }, nextModes)
  }

  const setMode = (key: string, allOf: boolean) => {
    onChange(filters, { ...modes, [key]: allOf })
  }

  return (
    <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
      <SheetContent
        side="right"
        showCloseButton={false}
        className="w-[340px] max-w-[90vw] rounded-l-3xl bg-card p-5 pt-[max(1.25rem,env(safe-area-inset-top))] pr-[max(1.25rem,env(safe-area-inset-right))] pb-[max(1.25rem,env(safe-area-inset-bottom))] text-card-foreground"
      >
        <SheetHeader className="flex-row items-center justify-between space-y-0 p-0">
          <SheetTitle className="text-lg font-semibold">{t('filter_drawer.filter')}</SheetTitle>
          <Button variant="ghost" size="sm" onClick={onReset}>
            {t('common.reset_filters')}
          </Button>
        </SheetHeader>

        <Select value={sort} onValueChange={onSortChange}>
          <SelectTrigger className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {sortOptions.map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <div className="flex-1 overflow-y-auto pr-1">
          <Accordion type="multiple">
            {groups.map((group) => {
              const activeCount = (filters[group.key] ?? []).length
              const empty = !group.authorRole && !group.metaAnyNone && (group.options?.length ?? 0) === 0
              return (
                <AccordionItem key={group.key} value={group.key} disabled={empty}>
                  <AccordionTrigger className={empty ? 'pointer-events-none opacity-45' : undefined}>
                    <span className="flex items-center gap-1.5">
                      <span className="font-semibold">{group.label}</span>
                      {activeCount > 0 && <span className="text-xs font-semibold text-primary">({activeCount})</span>}
                    </span>
                  </AccordionTrigger>
                  <AccordionContent>
                    {group.anyAll && (
                      <div className="mb-2 flex justify-end">
                        <ToggleGroup
                          type="single"
                          value={modes[group.key] === true ? 'all' : 'any'}
                          onValueChange={(value) => {
                            if (value === 'all' || value === 'any') setMode(group.key, value === 'all')
                          }}
                          className="opacity-85 hover:opacity-100"
                        >
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <ToggleGroupItem value="any" className="h-7 px-2.5 text-xs">
                                {t('common.any_of')}
                              </ToggleGroupItem>
                            </TooltipTrigger>
                            <TooltipContent>{t('common.any_of')}</TooltipContent>
                          </Tooltip>
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <ToggleGroupItem value="all" className="h-7 px-2.5 text-xs">
                                {t('common.all_of')}
                              </ToggleGroupItem>
                            </TooltipTrigger>
                            <TooltipContent>{t('common.all_of')}</TooltipContent>
                          </Tooltip>
                        </ToggleGroup>
                      </div>
                    )}
                    {group.authorRole ? (
                      <AuthorGroupOptions
                        role={group.authorRole}
                        scope={authorScope}
                        values={filters[group.key] ?? []}
                        onCycle={(value) => cycle(group.key, value)}
                      />
                    ) : (
                      <div className="flex max-h-[260px] flex-col gap-0.5 overflow-y-auto">
                        {group.metaAnyNone && (
                          <FilterRow
                            label={t('filter.any')}
                            state={stateOf(filters[group.key], FILTER_ANY_VALUE)}
                            onClick={() => cycle(group.key, FILTER_ANY_VALUE)}
                          />
                        )}
                        {(group.options ?? []).map((option) => (
                          <FilterRow
                            key={option.value}
                            label={option.label}
                            state={stateOf(filters[group.key], option.value)}
                            onClick={() => cycle(group.key, option.value)}
                          />
                        ))}
                      </div>
                    )}
                  </AccordionContent>
                </AccordionItem>
              )
            })}
          </Accordion>
        </div>

        <Button onClick={onClose} className="w-full">
          {t('common.close')}
        </Button>
      </SheetContent>
    </Sheet>
  )
}

function FilterRow({ label, state, onClick }: { label: string; state?: FilterValueState; onClick: () => void }) {
  const { t } = useTranslation()
  const stateLabel =
    state === undefined
      ? undefined
      : state.exclude
        ? t('filter.excluded')
        : t('filter.included')
  return (
    <button
      type="button"
      aria-pressed={state === undefined ? false : state.exclude ? 'mixed' : true}
      onClick={onClick}
      className="flex w-full cursor-pointer items-center gap-2 rounded-xl px-2 py-1.5 text-left text-sm transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <span className="shrink-0" aria-hidden="true">
        {state === undefined ? (
          <Square className="size-4 text-muted-foreground" />
        ) : state.exclude ? (
          <MinusSquare className="size-4 text-destructive" />
        ) : (
          <CheckSquare className="size-4 text-primary" />
        )}
      </span>
      <span className="min-w-0 flex-1 truncate" title={label}>
        {label}
      </span>
      {stateLabel && <span className="sr-only"> ({stateLabel})</span>}
    </button>
  )
}

function AuthorGroupOptions({
  role,
  scope,
  values,
  onCycle,
}: {
  role: string
  scope?: ReferentialScope
  values: FilterValueState[]
  onCycle: (value: string) => void
}) {
  const { t } = useTranslation()
  const [input, setInput] = useState('')
  const [search, setSearch] = useState('')

  useEffect(() => {
    const handle = window.setTimeout(() => setSearch(input.trim()), 300)
    return () => window.clearTimeout(handle)
  }, [input])

  const results = useAuthorNames(role, search || undefined, scope)

  const rows = useMemo(() => {
    const names = (results.data?.content ?? []).map((author) => author.name)
    const seen = new Set(names)
    const pinned = values
      .filter((entry) => entry.value !== FILTER_ANY_VALUE && !seen.has(entry.value))
      .map((entry) => entry.value)
    return [...pinned, ...names]
  }, [results.data, values])

  return (
    <div className="flex flex-col gap-1">
      <div className="relative mb-1">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={input}
          onChange={(event) => setInput(event.target.value)}
          placeholder={t('search.search')}
          className="h-8 pl-8 text-xs"
        />
      </div>
      <FilterRow
        label={t('filter.any')}
        state={stateOf(values, FILTER_ANY_VALUE)}
        onClick={() => onCycle(FILTER_ANY_VALUE)}
      />
      <div className="flex max-h-[220px] flex-col gap-0.5 overflow-y-auto">
        {rows.map((name) => (
          <FilterRow key={name} label={name} state={stateOf(values, name)} onClick={() => onCycle(name)} />
        ))}
      </div>
    </div>
  )
}
