import { useEffect, useRef, useState } from 'react'
import { X } from 'lucide-react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { useLibraries } from '@/api/libraryHooks'
import { useSharingLabels } from '@/api/referentialHooks'
import type { UserDto } from '@/api/types'
import { useUserMutations } from '@/api/userHooks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Separator } from '@/components/ui/separator'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { errorMessage } from '@/lib/errors'

type FormValues = {
  sharedAllLibraries: boolean
  libraryIds: string[]
  labelsAllow: string[]
  labelsExclude: string[]
}

interface TagComboboxProps {
  id: string
  label: string
  options: string[]
  value: string[]
  onChange: (next: string[]) => void
  open: boolean
  onOpenChange: (open: boolean) => void
}

function TagCombobox({ id, label, options, value, onChange, open, onOpenChange }: TagComboboxProps) {
  const [input, setInput] = useState('')
  const [highlightedIndex, setHighlightedIndex] = useState(-1)
  const optionRefs = useRef<Array<HTMLButtonElement | null>>([])

  const addTag = (raw: string) => {
    const trimmed = raw.trim()
    if (!trimmed) return
    if (!value.includes(trimmed)) onChange([...value, trimmed])
    setInput('')
    setHighlightedIndex(-1)
  }

  const removeTag = (tag: string) => {
    onChange(value.filter((item) => item !== tag))
  }

  const suggestions = options.filter(
    (option) => !value.includes(option) && option.toLowerCase().includes(input.trim().toLowerCase()),
  )
  const showList = open && suggestions.length > 0
  const activeIndex = showList && highlightedIndex >= 0 && highlightedIndex < suggestions.length ? highlightedIndex : -1
  const listboxId = `${id}-listbox`
  const optionId = (index: number) => `${id}-option-${index}`

  useEffect(() => {
    if (activeIndex < 0) return
    optionRefs.current[activeIndex]?.scrollIntoView({ block: 'nearest' })
  }, [activeIndex])

  return (
    <div className="relative flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <div className="flex min-h-9 flex-wrap items-center gap-1.5 rounded-md border border-input bg-transparent px-2.5 py-1.5 text-sm shadow-xs focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50">
        {value.map((tag) => (
          <Badge key={tag} variant="secondary" className="gap-1 pr-1">
            <span>{tag}</span>
            <button
              type="button"
              aria-label={`Remove ${tag}`}
              className="rounded-xs hover:bg-muted"
              onClick={() => removeTag(tag)}
            >
              <X className="size-3" />
            </button>
          </Badge>
        ))}
        <input
          id={id}
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={showList}
          aria-controls={showList ? listboxId : undefined}
          aria-activedescendant={activeIndex >= 0 ? optionId(activeIndex) : undefined}
          value={input}
          onFocus={() => onOpenChange(true)}
          onBlur={() => {
            if (input.trim()) addTag(input)
            onOpenChange(false)
            setHighlightedIndex(-1)
          }}
          onChange={(event) => {
            setInput(event.target.value)
            onOpenChange(true)
            setHighlightedIndex(-1)
          }}
          onKeyDown={(event) => {
            if (event.key === 'ArrowDown' && suggestions.length > 0) {
              event.preventDefault()
              onOpenChange(true)
              setHighlightedIndex(activeIndex < 0 ? 0 : (activeIndex + 1) % suggestions.length)
            } else if (event.key === 'ArrowUp' && suggestions.length > 0) {
              event.preventDefault()
              onOpenChange(true)
              setHighlightedIndex(activeIndex <= 0 ? suggestions.length - 1 : activeIndex - 1)
            } else if (event.key === 'Escape' && showList) {
              event.preventDefault()
              event.stopPropagation()
              onOpenChange(false)
              setHighlightedIndex(-1)
            } else if (event.key === 'Enter') {
              event.preventDefault()
              if (activeIndex >= 0) {
                addTag(suggestions[activeIndex])
              } else {
                addTag(input)
              }
            } else if (event.key === 'Backspace' && !input && value.length > 0) {
              onChange(value.slice(0, -1))
            }
          }}
          className="min-w-[100px] flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
        />
      </div>
      {showList && (
        <div
          id={listboxId}
          role="listbox"
          aria-label={label}
          className="absolute top-full left-0 z-20 mt-1 max-h-44 w-full overflow-y-auto rounded-md border bg-popover p-1 text-popover-foreground shadow-md"
        >
          {suggestions.map((option, index) => (
            <button
              key={option}
              ref={(node) => {
                optionRefs.current[index] = node
              }}
              id={optionId(index)}
              type="button"
              role="option"
              aria-selected={index === activeIndex}
              tabIndex={-1}
              className={`flex w-full items-center rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent hover:text-accent-foreground ${
                index === activeIndex ? 'bg-accent text-accent-foreground' : ''
              }`}
              onMouseEnter={() => setHighlightedIndex(index)}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => addTag(option)}
            >
              {option}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

interface UserRestrictionsEditDialogProps {
  open: boolean
  user: UserDto | undefined
  onClose: () => void
}

export function UserRestrictionsEditDialog({ open, user, onClose }: UserRestrictionsEditDialogProps) {
  const { t } = useTranslation()
  const [tab, setTab] = useState('libraries')
  const [openCombobox, setOpenCombobox] = useState<'allow' | 'exclude' | null>(null)
  const libraries = useLibraries()
  const sharingLabels = useSharingLabels()
  const mutations = useUserMutations()
  const resetUpdateMutation = mutations.update.reset
  const { control, handleSubmit, reset } = useForm<FormValues>({
    defaultValues: { sharedAllLibraries: true, libraryIds: [], labelsAllow: [], labelsExclude: [] },
  })
  const allLibraries = useWatch({ control, name: 'sharedAllLibraries' })

  useEffect(() => {
    if (!open || !user) return
    setTab('libraries')
    setOpenCombobox(null)
    reset({
      sharedAllLibraries: user.sharedAllLibraries,
      libraryIds: user.sharedLibrariesIds ?? [],
      labelsAllow: user.labelsAllow ?? [],
      labelsExclude: user.labelsExclude ?? [],
    })
    resetUpdateMutation()
  }, [open, user, reset, resetUpdateMutation])

  const submit = handleSubmit((values) => {
    if (!user) return
    const libraryIds = values.sharedAllLibraries
      ? (libraries.data?.map((library) => library.id) ?? [])
      : values.libraryIds
    mutations.update.mutate(
      {
        userId: user.id,
        request: {
          sharedAllLibraries: values.sharedAllLibraries,
          sharedLibrariesIds: libraryIds,
          labelsAllow: values.labelsAllow,
          labelsExclude: values.labelsExclude,
        },
      },
      { onSuccess: onClose },
    )
  })

  const ageRestriction = user?.ageRestriction
  const ageLabel = ageRestriction
    ? `${ageRestriction.age} · ${t(`dialog.edit_user_restrictions.age_restriction.${ageRestriction.restriction === 'EXCLUDE' ? 'exclude_over' : 'allow_under'}`)}`
    : t('dialog.edit_user_restrictions.age_restriction.none')

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent
        className="sm:max-w-lg"
        onEscapeKeyDown={(event) => {
          const target = event.target
          if (
            target instanceof HTMLInputElement &&
            (target.id === 'restrictions-labels-allow' || target.id === 'restrictions-labels-exclude') &&
            target.getAttribute('aria-expanded') === 'true'
          ) {
            event.preventDefault()
            setOpenCombobox(null)
          }
        }}
      >
        <DialogHeader>
          <DialogTitle>
            {t('dialog.edit_user_restrictions.edit_restrictions_for', { name: user?.email ?? '' })}
          </DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-4 border-y py-4">
          {mutations.update.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(mutations.update.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          <Tabs value={tab} onValueChange={setTab} className="flex flex-col gap-4">
            <TabsList className="grid w-full grid-cols-2">
              <TabsTrigger value="libraries">{t('dialog.edit_user_restrictions.tab_shared_libraries')}</TabsTrigger>
              <TabsTrigger value="content">{t('dialog.edit_user_restrictions.tab_content_restrictions')}</TabsTrigger>
            </TabsList>

            <TabsContent value="libraries" className="mt-0 flex flex-col gap-2">
              <Controller
                control={control}
                name="sharedAllLibraries"
                render={({ field }) => (
                  <div className="flex items-center gap-2">
                    <Checkbox
                      id="restrictions-all-libraries"
                      checked={field.value}
                      onCheckedChange={(checked) => field.onChange(checked === true)}
                    />
                    <Label htmlFor="restrictions-all-libraries" className="font-normal">
                      {t('common.all_libraries')}
                    </Label>
                  </div>
                )}
              />
              <Separator />
              <Controller
                control={control}
                name="libraryIds"
                render={({ field }) => (
                  <div className="flex flex-col gap-2">
                    {(libraries.data ?? []).map((library) => (
                      <div key={library.id} className="flex items-center gap-2">
                        <Checkbox
                          id={`restrictions-lib-${library.id}`}
                          checked={field.value.includes(library.id)}
                          disabled={allLibraries}
                          onCheckedChange={(checked) =>
                            field.onChange(
                              checked === true
                                ? [...field.value, library.id]
                                : field.value.filter((value) => value !== library.id),
                            )
                          }
                        />
                        <Label htmlFor={`restrictions-lib-${library.id}`} className="font-normal">
                          {library.name}
                        </Label>
                      </div>
                    ))}
                  </div>
                )}
              />
            </TabsContent>

            <TabsContent value="content" className="mt-0 flex flex-col gap-4">
              <Alert variant="info">
                <AlertDescription>{t('admin.age_restriction_readonly')}</AlertDescription>
              </Alert>
              <div className="flex gap-4 text-sm">
                <span className="text-muted-foreground">
                  {t('dialog.edit_user_restrictions.label_age_restriction')}
                </span>
                <span>{ageLabel}</span>
              </div>
              <Controller
                control={control}
                name="labelsAllow"
                render={({ field }) => (
                  <TagCombobox
                    id="restrictions-labels-allow"
                    label={t('dialog.edit_user_restrictions.label_allow_only_labels')}
                    options={sharingLabels.data ?? []}
                    value={field.value}
                    onChange={field.onChange}
                    open={openCombobox === 'allow'}
                    onOpenChange={(next) => setOpenCombobox(next ? 'allow' : null)}
                  />
                )}
              />
              <Controller
                control={control}
                name="labelsExclude"
                render={({ field }) => (
                  <TagCombobox
                    id="restrictions-labels-exclude"
                    label={t('dialog.edit_user_restrictions.label_exclude_labels')}
                    options={sharingLabels.data ?? []}
                    value={field.value}
                    onChange={field.onChange}
                    open={openCombobox === 'exclude'}
                    onOpenChange={(next) => setOpenCombobox(next ? 'exclude' : null)}
                  />
                )}
              />
            </TabsContent>
          </Tabs>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button onClick={() => void submit()} disabled={mutations.update.isPending}>
            {t('common.save_changes')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
