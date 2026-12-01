import { useMutation, useQueryClient } from '@tanstack/react-query'

import {
  createReadList,
  deleteReadList,
  deleteReadListThumbnail,
  matchReadListComicRack,
  selectReadListThumbnail,
  updateReadList,
  uploadReadListThumbnail,
} from './readlists'
import { queryKeys } from './queryKeys'
import type { ReadListCreationDto, ReadListUpdateDto } from './types'
import { updateReadList as patchReadList } from './readlists'

function useReadListInvalidation() {
  const queryClient = useQueryClient()
  return () => {
    void queryClient.invalidateQueries({ queryKey: ['readlists'] })
    void queryClient.invalidateQueries({ queryKey: ['books'] })
  }
}

export function useReadListMutations(readListId?: string) {
  const invalidate = useReadListInvalidation()
  const queryClient = useQueryClient()

  const create = useMutation({ mutationFn: (dto: ReadListCreationDto) => createReadList(dto), onSuccess: invalidate })
  const update = useMutation({
    mutationFn: (dto: ReadListUpdateDto) => updateReadList(readListId as string, dto),
    onSuccess: invalidate,
  })
  const remove = useMutation({
    mutationFn: (id?: string) => deleteReadList(id ?? (readListId as string)),
    onSuccess: invalidate,
  })
  const importComicRack = useMutation({ mutationFn: (file: File) => matchReadListComicRack(file) })
  const uploadThumbnail = useMutation({
    mutationFn: ({ file, selected }: { file: File; selected: boolean }) =>
      uploadReadListThumbnail(readListId as string, file, selected),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.readLists.thumbnails(readListId ?? '') }),
  })
  const deleteThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => deleteReadListThumbnail(readListId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.readLists.thumbnails(readListId ?? '') }),
  })
  const selectThumbnail = useMutation({
    mutationFn: (thumbnailId: string) => selectReadListThumbnail(readListId as string, thumbnailId),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: queryKeys.readLists.thumbnails(readListId ?? '') }),
  })

  return { create, update, remove, importComicRack, uploadThumbnail, deleteThumbnail, selectThumbnail }
}

export function useAddBooksToReadList() {
  const invalidate = useReadListInvalidation()
  return useMutation({
    mutationFn: ({ readListId, bookIds }: { readListId: string; bookIds: string[] }) =>
      patchReadList(readListId, { bookIds }),
    onSuccess: invalidate,
  })
}
