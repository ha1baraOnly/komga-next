import { useEffect, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { Controller, useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { useLibraryMutations } from '@/api/libraryHooks'
import type { LibraryDto, LibraryUpsertDto, ScanInterval, SeriesCover } from '@/api/types'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { errorMessage } from '@/lib/errors'

import { FileBrowserDialog } from '@/features/import/FileBrowserDialog'

const SCAN_INTERVALS: ScanInterval[] = ['DISABLED', 'HOURLY', 'EVERY_6H', 'EVERY_12H', 'DAILY', 'WEEKLY']
const SERIES_COVERS: SeriesCover[] = ['FIRST', 'FIRST_UNREAD_OR_FIRST', 'FIRST_UNREAD_OR_LAST', 'LAST']

const schema = z.object({
  name: z.string().min(1, 'validation.required'),
  root: z.string().min(1, 'validation.required'),
  oneshotsDirectory: z.string(),
  scanDirectoryExclusions: z.string(),
  scanInterval: z.enum(['DISABLED', 'HOURLY', 'EVERY_6H', 'EVERY_12H', 'DAILY', 'WEEKLY']),
  seriesCover: z.enum(['FIRST', 'FIRST_UNREAD_OR_FIRST', 'FIRST_UNREAD_OR_LAST', 'LAST']),
  importComicInfoBook: z.boolean(),
  importComicInfoSeries: z.boolean(),
  importComicInfoCollection: z.boolean(),
  importComicInfoReadList: z.boolean(),
  importComicInfoSeriesAppendVolume: z.boolean(),
  importEpubBook: z.boolean(),
  importEpubSeries: z.boolean(),
  importMylarSeries: z.boolean(),
  importLocalArtwork: z.boolean(),
  importBarcodeIsbn: z.boolean(),
  scanForceModifiedTime: z.boolean(),
  scanOnStartup: z.boolean(),
  scanCbx: z.boolean(),
  scanPdf: z.boolean(),
  scanEpub: z.boolean(),
  repairExtensions: z.boolean(),
  convertToCbz: z.boolean(),
  emptyTrashAfterScan: z.boolean(),
  hashFiles: z.boolean(),
  hashPages: z.boolean(),
  hashKoreader: z.boolean(),
  analyzeDimensions: z.boolean(),
})

type FormValues = z.infer<typeof schema>

type BooleanFieldName = {
  [K in keyof FormValues]: FormValues[K] extends boolean ? K : never
}[keyof FormValues]

function defaultValues(library?: LibraryDto): FormValues {
  return {
    name: library?.name ?? '',
    root: library?.root ?? '',
    oneshotsDirectory: library?.oneshotsDirectory ?? '',
    scanDirectoryExclusions: (library?.scanDirectoryExclusions ?? ['#recycle', '@eaDir', '@Recycle']).join(', '),
    scanInterval: library?.scanInterval ?? 'EVERY_6H',
    seriesCover: library?.seriesCover ?? 'FIRST',
    importComicInfoBook: library?.importComicInfoBook ?? true,
    importComicInfoSeries: library?.importComicInfoSeries ?? true,
    importComicInfoCollection: library?.importComicInfoCollection ?? true,
    importComicInfoReadList: library?.importComicInfoReadList ?? true,
    importComicInfoSeriesAppendVolume: library?.importComicInfoSeriesAppendVolume ?? true,
    importEpubBook: library?.importEpubBook ?? true,
    importEpubSeries: library?.importEpubSeries ?? true,
    importMylarSeries: library?.importMylarSeries ?? true,
    importLocalArtwork: library?.importLocalArtwork ?? true,
    importBarcodeIsbn: library?.importBarcodeIsbn ?? false,
    scanForceModifiedTime: library?.scanForceModifiedTime ?? false,
    scanOnStartup: library?.scanOnStartup ?? false,
    scanCbx: library?.scanCbx ?? true,
    scanPdf: library?.scanPdf ?? true,
    scanEpub: library?.scanEpub ?? true,
    repairExtensions: library?.repairExtensions ?? false,
    convertToCbz: library?.convertToCbz ?? false,
    emptyTrashAfterScan: library?.emptyTrashAfterScan ?? false,
    hashFiles: library?.hashFiles ?? true,
    hashPages: library?.hashPages ?? false,
    hashKoreader: library?.hashKoreader ?? false,
    analyzeDimensions: library?.analyzeDimensions ?? true,
  }
}

function toPayload(values: FormValues): LibraryUpsertDto {
  return {
    name: values.name.trim(),
    root: values.root.trim(),
    oneshotsDirectory: values.oneshotsDirectory.trim(),
    scanDirectoryExclusions: values.scanDirectoryExclusions
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean),
    scanInterval: values.scanInterval,
    seriesCover: values.seriesCover,
    importComicInfoBook: values.importComicInfoBook,
    importComicInfoSeries: values.importComicInfoSeries,
    importComicInfoCollection: values.importComicInfoCollection,
    importComicInfoReadList: values.importComicInfoReadList,
    importComicInfoSeriesAppendVolume: values.importComicInfoSeriesAppendVolume,
    importEpubBook: values.importEpubBook,
    importEpubSeries: values.importEpubSeries,
    importMylarSeries: values.importMylarSeries,
    importLocalArtwork: values.importLocalArtwork,
    importBarcodeIsbn: values.importBarcodeIsbn,
    scanForceModifiedTime: values.scanForceModifiedTime,
    scanOnStartup: values.scanOnStartup,
    scanCbx: values.scanCbx,
    scanPdf: values.scanPdf,
    scanEpub: values.scanEpub,
    repairExtensions: values.repairExtensions,
    convertToCbz: values.convertToCbz,
    emptyTrashAfterScan: values.emptyTrashAfterScan,
    hashFiles: values.hashFiles,
    hashPages: values.hashPages,
    hashKoreader: values.hashKoreader,
    analyzeDimensions: values.analyzeDimensions,
  }
}

interface LibraryEditDialogProps {
  open: boolean
  library?: LibraryDto
  onClose: () => void
}

export function LibraryEditDialog({ open, library, onClose }: LibraryEditDialogProps) {
  const { t } = useTranslation()
  const mutations = useLibraryMutations()
  const resetCreateMutation = mutations.create.reset
  const resetUpdateMutation = mutations.update.reset
  const [tab, setTab] = useState('general')
  const [browserOpen, setBrowserOpen] = useState(false)
  const {
    register,
    control,
    handleSubmit,
    reset,
    setValue,
    watch,
    formState: { errors },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: defaultValues(library) })

  useEffect(() => {
    if (open) {
      setTab('general')
      reset(defaultValues(library))
      resetCreateMutation()
      resetUpdateMutation()
    }
  }, [open, library, reset, resetCreateMutation, resetUpdateMutation])

  const mutation = library ? mutations.update : mutations.create

  const submit = handleSubmit((values) => {
    const payload = toPayload(values)
    if (library) {
      mutations.update.mutate({ libraryId: library.id, library: payload }, { onSuccess: onClose })
    } else {
      mutations.create.mutate(payload, { onSuccess: onClose })
    }
  })

  const checkbox = (name: BooleanFieldName, label: string, disabled = false) => (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <div className="flex items-center gap-2">
          <Checkbox
            id={`lib-${name}`}
            checked={field.value}
            disabled={disabled}
            onCheckedChange={(checked) => field.onChange(checked === true)}
          />
          <Label htmlFor={`lib-${name}`} className="font-normal">
            {label}
          </Label>
        </div>
      )}
    />
  )

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="flex max-h-[85vh] flex-col sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {library ? t('dialog.edit_library.dialot_title_edit') : t('dialog.edit_library.dialog_title_add')}
          </DialogTitle>
        </DialogHeader>
        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto border-y py-4">
          {mutation.isError && (
            <Alert variant="destructive">
              <AlertDescription>{errorMessage(mutation.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}
          <Tabs value={tab} onValueChange={setTab} className="flex flex-col gap-4">
            <TabsList className="w-full justify-start overflow-x-auto">
              <TabsTrigger value="general">{t('dialog.edit_library.tab_general')}</TabsTrigger>
              <TabsTrigger value="scanner">{t('dialog.edit_library.label_scanner')}</TabsTrigger>
              <TabsTrigger value="options">{t('dialog.edit_library.tab_options')}</TabsTrigger>
              <TabsTrigger value="metadata">{t('dialog.edit_library.tab_metadata')}</TabsTrigger>
            </TabsList>

            <TabsContent value="general" className="mt-0 flex flex-col gap-4">
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="lib-name">{t('dialog.edit_library.field_name')}</Label>
                <Input id="lib-name" {...register('name')} aria-invalid={Boolean(errors.name)} />
                {errors.name && <p className="text-xs text-destructive">{t('common.required')}</p>}
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="lib-root">{t('dialog.edit_library.field_root_folder')}</Label>
                <div className="flex gap-2">
                  <Input id="lib-root" {...register('root')} aria-invalid={Boolean(errors.root)} className="flex-1" />
                  <Button type="button" variant="outline" onClick={() => setBrowserOpen(true)}>
                    {t('dialog.edit_library.button_browse')}
                  </Button>
                </div>
                {errors.root && <p className="text-xs text-destructive">{t('common.required')}</p>}
              </div>
            </TabsContent>

            <TabsContent value="scanner" className="mt-0 flex flex-col gap-3">
              {checkbox('emptyTrashAfterScan', t('dialog.edit_library.field_scanner_empty_trash_after_scan'))}
              {checkbox('scanForceModifiedTime', t('dialog.edit_library.field_scanner_force_directory_modified_time'))}
              {checkbox('scanOnStartup', t('dialog.edit_library.field_scanner_scan_startup'))}
              <div className="flex max-w-[280px] flex-col gap-1.5 pt-1">
                <Label htmlFor="scan-interval">{t('dialog.edit_library.field_scan_interval')}</Label>
                <Controller
                  control={control}
                  name="scanInterval"
                  render={({ field }) => (
                    <Select value={field.value} onValueChange={field.onChange}>
                      <SelectTrigger id="scan-interval">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {SCAN_INTERVALS.map((interval) => (
                          <SelectItem key={interval} value={interval}>
                            {t(`enums.scan_interval.${interval}`)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="lib-oneshots-dir">{t('dialog.edit_library.field_oneshotsdirectory')}</Label>
                <Input id="lib-oneshots-dir" {...register('oneshotsDirectory')} />
                <p className="text-xs text-muted-foreground">{t('dialog.edit_library.tooltip_oneshotsdirectory')}</p>
              </div>
              <p className="text-sm font-medium">{t('dialog.edit_library.label_scan_types')}</p>
              <div className="flex flex-wrap gap-4">
                {checkbox('scanCbx', t('common.cbx'))}
                {checkbox('scanPdf', t('common.pdf'))}
                {checkbox('scanEpub', t('common.epub'))}
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="lib-exclusions">{t('dialog.edit_library.label_scan_directory_exclusions')}</Label>
                <Input id="lib-exclusions" {...register('scanDirectoryExclusions')} />
                <p className="text-xs text-muted-foreground">{t('hints.comma_separated')}</p>
              </div>
            </TabsContent>

            <TabsContent value="options" className="mt-0 flex flex-col gap-3">
              <p className="text-sm font-medium">{t('dialog.edit_library.label_analysis')}</p>
              {checkbox('hashFiles', t('dialog.edit_library.field_analysis_hash_files'))}
              {checkbox('hashPages', t('dialog.edit_library.field_analysis_hash_pages'))}
              {checkbox('hashKoreader', t('dialog.edit_library.field_analysis_hash_koreader'))}
              {checkbox('analyzeDimensions', t('dialog.edit_library.field_analysis_analyze_dimensions'))}
              <Separator />
              <p className="text-sm font-medium">{t('dialog.edit_library.label_file_management')}</p>
              {checkbox('repairExtensions', t('dialog.edit_library.field_repair_extensions'))}
              {checkbox('convertToCbz', t('dialog.edit_library.field_convert_to_cbz'))}
              <div className="flex max-w-[320px] flex-col gap-1.5 pt-1">
                <Label htmlFor="series-cover">{t('dialog.edit_library.field_series_cover')}</Label>
                <Controller
                  control={control}
                  name="seriesCover"
                  render={({ field }) => (
                    <Select value={field.value} onValueChange={field.onChange}>
                      <SelectTrigger id="series-cover">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {SERIES_COVERS.map((cover) => (
                          <SelectItem key={cover} value={cover}>
                            {t(`enums.series_cover.${cover}`)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                />
              </div>
            </TabsContent>

            <TabsContent value="metadata" className="mt-0 flex flex-col gap-3">
              <p className="text-sm font-medium">{t('dialog.edit_library.label_import_comicinfo')}</p>
              {checkbox('importComicInfoBook', t('dialog.edit_library.field_import_comicinfo_book'))}
              {checkbox('importComicInfoSeries', t('dialog.edit_library.field_import_comicinfo_series'))}
              {checkbox('importComicInfoSeriesAppendVolume', t('dialog.edit_library.field_import_comicinfo_series_append_volume'))}
              {checkbox('importComicInfoCollection', t('dialog.edit_library.field_import_comicinfo_collections'))}
              {checkbox('importComicInfoReadList', t('dialog.edit_library.field_import_comicinfo_readlists'))}
              <Separator />
              <p className="text-sm font-medium">{t('dialog.edit_library.label_import_epub')}</p>
              {checkbox('importEpubBook', t('dialog.edit_library.field_import_epub_book'))}
              {checkbox('importEpubSeries', t('dialog.edit_library.field_import_epub_series'))}
              <Separator />
              <p className="text-sm font-medium">{t('dialog.edit_library.label_import_mylar')}</p>
              {checkbox('importMylarSeries', t('dialog.edit_library.field_import_mylar_series'))}
              <p className="text-sm font-medium">{t('dialog.edit_library.label_import_local')}</p>
              {checkbox('importLocalArtwork', t('dialog.edit_library.field_import_local_artwork'))}
              <p className="text-sm font-medium">{t('dialog.edit_library.label_import_barcode_isbn')}</p>
              {checkbox('importBarcodeIsbn', t('dialog.edit_library.field_import_barcode_isbn'))}
            </TabsContent>
          </Tabs>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('dialog.edit_library.button_cancel')}
          </Button>
          <Button onClick={() => void submit()} disabled={mutation.isPending}>
            {library ? t('dialog.edit_library.button_confirm_edit') : t('dialog.edit_library.button_confirm_add')}
          </Button>
        </DialogFooter>

        <FileBrowserDialog
          open={browserOpen}
          path={watch('root')}
          dialogTitle={t('dialog.edit_library.file_browser_dialog_title')}
          confirmText={t('dialog.edit_library.file_browser_dialog_button_confirm')}
          onSelect={(path) => setValue('root', path, { shouldDirty: true, shouldValidate: true })}
          onClose={() => setBrowserOpen(false)}
        />
      </DialogContent>
    </Dialog>
  )
}
