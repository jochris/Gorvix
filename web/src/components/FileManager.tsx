import {
  Archive,
  ArrowLeft,
  ChevronRight,
  Download,
  File,
  FileArchive,
  FileCode,
  FileImage,
  FileJson,
  FileText,
  Folder,
  FolderPlus,
  Home,
  LoaderCircle,
  MoreVertical,
  Move,
  PackageOpen,
  Pencil,
  Plus,
  RefreshCw,
  Save,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import {
  ApiError,
  compressFileEntries,
  compressFileEntry,
  createFileEntry,
  deleteFileEntries,
  deleteFileEntry,
  extractFileEntry,
  fetchFileContent,
  fetchFiles,
  fileDownloadUrl,
  moveFileEntries,
  renameFileEntry,
  saveFileContent,
  uploadFiles,
  type FileEntry,
} from '../lib/api'
import { useI18n } from '../lib/i18n'
import { FloatingMenu } from './FloatingMenu'
import { INPUT_CLASS } from './ui'

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

function formatDate(iso: string, locale: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString(locale, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function EntryIcon({ entry }: { entry: FileEntry }) {
  const props = { size: 17, strokeWidth: 1.75, className: 'shrink-0 text-[#a1a1aa]' }
  if (entry.is_dir) return <Folder {...props} />
  const ext = entry.name.split('.').pop()?.toLowerCase() ?? ''
  if (['js', 'ts', 'tsx', 'jsx', 'go', 'py', 'java', 'sh', 'html', 'css', 'php', 'rb', 'rs'].includes(ext))
    return <FileCode {...props} />
  if (['json', 'yml', 'yaml', 'toml'].includes(ext)) return <FileJson {...props} />
  if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'ico'].includes(ext)) return <FileImage {...props} />
  if (['zip', 'tar', 'gz', 'rar', '7z'].includes(ext)) return <FileArchive {...props} />
  if (['txt', 'md', 'log', 'env', 'ini', 'cfg', 'conf'].includes(ext) || entry.name.startsWith('.'))
    return <FileText {...props} />
  return <File {...props} />
}

function resolveTypedPath(currentDir: string, input: string): string | null {
  const value = input.trim()
  if (!value || value.includes('\\') || value.includes('\0')) return null
  const stack = value.startsWith('/') || !currentDir ? [] : currentDir.split('/')
  for (const segment of value.split('/')) {
    if (!segment || segment === '.') continue
    if (segment === '..') {
      if (stack.length === 0) return null
      stack.pop()
    } else {
      stack.push(segment)
    }
  }
  return stack.join('/')
}

function displayPath(path: string): string {
  return path ? `/${path}` : '/'
}

function isArchive(name: string): boolean {
  const lower = name.toLowerCase()
  return lower.endsWith('.zip') || lower.endsWith('.tar.gz') || lower.endsWith('.tgz')
}

const TOOL_BUTTON =
  'flex h-9 min-w-9 shrink-0 items-center justify-center gap-1.5 rounded-full border border-white/20 px-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40 sm:px-3'
const BULK_BUTTON =
  'flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-white/20 text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'
const MENU_ITEM =
  'flex w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-[13px] text-[#ededed] transition-colors hover:bg-white/5 disabled:cursor-not-allowed disabled:opacity-40'
const CHECKBOX_CLASS =
  'h-4 w-4 shrink-0 cursor-pointer appearance-none rounded border border-white/25 bg-white/[0.03] transition-colors checked:border-white checked:bg-white checked:bg-[url("data:image/svg+xml;charset=utf-8,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27 viewBox=%270 0 16 16%27 fill=%27none%27 stroke=%27%23000%27 stroke-width=%272.5%27%3E%3Cpath d=%27M3 8.5l3.5 3.5L13 4.5%27/%3E%3C/svg%3E")] checked:bg-center checked:bg-no-repeat indeterminate:border-white indeterminate:bg-white/60'

interface EditorState {
  path: string
  content: string
  saved: string
}

export default function FileManager({
  serverId,
  canWrite = true,
}: {
  serverId: string
  canWrite?: boolean
}) {
  const { t, locale } = useI18n()
  const [dir, setDir] = useState('')
  const [entries, setEntries] = useState<FileEntry[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [archiving, setArchiving] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [editor, setEditor] = useState<EditorState | null>(null)
  const [saving, setSaving] = useState(false)
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [openMenu, setOpenMenu] = useState<string | null>(null)
  const [movePaths, setMovePaths] = useState<string[] | null>(null)
  const [moveDestination, setMoveDestination] = useState('../')
  const [moveError, setMoveError] = useState<string | null>(null)
  const [moving, setMoving] = useState(false)
  const [pathEditing, setPathEditing] = useState(false)
  const [pathInput, setPathInput] = useState('/')
  const [menuAnchor, setMenuAnchor] = useState<HTMLElement | null>(null)
  const uploadRef = useRef<HTMLInputElement>(null)
  const headerCheckRef = useRef<HTMLInputElement>(null)

  const load = useCallback(
    async (path: string) => {
      setLoading(true)
      setError(null)
      setSelected(new Set())
      setOpenMenu(null)
      try {
        const data = await fetchFiles(serverId, path)
        setDir(data.path)
        setEntries(data.entries)
      } catch (err) {
        setError(err instanceof ApiError ? err.message : t('Gagal memuat file.'))
      } finally {
        setLoading(false)
      }
    },
    [serverId, t],
  )

  useEffect(() => {
    void load('')
  }, [load])

  const allSelected = entries.length > 0 && selected.size === entries.length
  useEffect(() => {
    if (headerCheckRef.current) {
      headerCheckRef.current.indeterminate = selected.size > 0 && !allSelected
    }
  }, [selected, allSelected])

  const dirty = editor !== null && editor.content !== editor.saved

  function confirmDiscard(): boolean {
    return !dirty || window.confirm(t('Ada perubahan belum tersimpan. Buang perubahan itu?'))
  }

  function goTo(path: string) {
    if (!confirmDiscard()) return
    setEditor(null)
    void load(path)
  }

  async function openEntry(entry: FileEntry) {
    setOpenMenu(null)
    if (entry.is_dir) {
      goTo(entry.path)
      return
    }
    if (busy) return
    setBusy(true)
    setError(null)
    try {
      const data = await fetchFileContent(serverId, entry.path)
      setEditor({ path: data.path, content: data.content, saved: data.content })
    } catch (err) {
      setError(
        err instanceof ApiError
          ? t('{pesan} Pakai menu Download kalau tetap mau ambil filenya.', { pesan: err.message })
          : t('Gagal membuka file.'),
      )
    } finally {
      setBusy(false)
    }
  }

  async function save() {
    if (!editor || saving) return
    setSaving(true)
    setError(null)
    try {
      await saveFileContent(serverId, editor.path, editor.content)
      setEditor({ ...editor, saved: editor.content })
      void load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menyimpan file.'))
    } finally {
      setSaving(false)
    }
  }

  async function create(isDir: boolean) {
    const name = window.prompt(isDir ? t('Nama folder baru:') : t('Nama file baru:'))
    if (!name?.trim()) return
    const path = dir ? `${dir}/${name.trim()}` : name.trim()
    setError(null)
    try {
      await createFileEntry(serverId, path, isDir)
      await load(dir)
      if (!isDir) {
        setEditor({ path, content: '', saved: '' })
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal membuat file.'))
    }
  }

  async function rename(entry: FileEntry) {
    setOpenMenu(null)
    const name = window.prompt(t('Nama baru:'), entry.name)
    if (!name?.trim() || name.trim() === entry.name) return
    const parent = entry.path.includes('/')
      ? entry.path.slice(0, entry.path.lastIndexOf('/'))
      : ''
    const to = parent ? `${parent}/${name.trim()}` : name.trim()
    setError(null)
    try {
      await renameFileEntry(serverId, entry.path, to)
      if (editor?.path === entry.path) setEditor({ ...editor, path: to })
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal mengganti nama.'))
    }
  }

  async function remove(entry: FileEntry) {
    setOpenMenu(null)
    const label = entry.is_dir
      ? t('Hapus folder "{nama}" beserta semua isinya?', { nama: entry.name })
      : t('Hapus file "{nama}"?', { nama: entry.name })
    if (!window.confirm(label)) return
    setError(null)
    try {
      await deleteFileEntry(serverId, entry.path)
      if (editor?.path === entry.path) setEditor(null)
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menghapus.'))
    }
  }

  async function extract(entry: FileEntry) {
    setOpenMenu(null)
    const label = t('Extract "{nama}" di folder ini? File dengan nama yang sama akan ditimpa.', {
      nama: entry.name,
    })
    if (!window.confirm(label)) return
    setArchiving(entry.path)
    setError(null)
    setNotice(null)
    try {
      const result = await extractFileEntry(serverId, entry.path)
      setNotice(
        t('"{nama}" berhasil di-extract, {entri} entri ({ukuran}).', {
          nama: entry.name,
          entri: result.entries,
          ukuran: formatSize(result.bytes),
        }),
      )
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Extract gagal.'))
    } finally {
      setArchiving(null)
    }
  }

  async function compress(entry: FileEntry) {
    setOpenMenu(null)
    const label = entry.is_dir
      ? t('Compress folder "{nama}" jadi {nama}.zip?', { nama: entry.name })
      : t('Compress "{nama}" jadi {nama}.zip?', { nama: entry.name })
    if (!window.confirm(label)) return
    setArchiving(entry.path)
    setError(null)
    setNotice(null)
    try {
      const result = await compressFileEntry(serverId, entry.path)
      const skipped =
        result.skipped > 0
          ? t('{jumlah} symlink/file khusus dilewati.', { jumlah: result.skipped })
          : ''
      setNotice(
        t('Berhasil dibuat "{nama}" ({ukuran}). {dilewati}', {
          nama: result.path.split('/').pop() ?? '',
          ukuran: formatSize(result.size),
          dilewati: skipped,
        }).trimEnd(),
      )
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Compress gagal.'))
    } finally {
      setArchiving(null)
    }
  }

  function toggleSelected(path: string) {
    setSelected((prev) => {
      const next = new Set(prev)
      if (next.has(path)) next.delete(path)
      else next.add(path)
      return next
    })
  }

  async function compressSelected() {
    const paths = entries.filter((e) => selected.has(e.path)).map((e) => e.path)
    if (paths.length === 0) return
    if (!window.confirm(t('Compress {jumlah} item terpilih jadi satu archive.zip?', { jumlah: paths.length })))
      return
    setArchiving('__bulk__')
    setError(null)
    setNotice(null)
    try {
      const result = await compressFileEntries(serverId, paths)
      const skipped =
        result.skipped > 0
          ? t('{jumlah} symlink/file khusus dilewati.', { jumlah: result.skipped })
          : ''
      setNotice(
        t('Berhasil dibuat "{nama}" ({ukuran}) dari {jumlah} item. {dilewati}', {
          nama: result.path.split('/').pop() ?? '',
          ukuran: formatSize(result.size),
          jumlah: paths.length,
          dilewati: skipped,
        }).trimEnd(),
      )
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Compress gagal.'))
    } finally {
      setArchiving(null)
    }
  }

  async function removeSelected() {
    const paths = entries.filter((e) => selected.has(e.path)).map((e) => e.path)
    if (paths.length === 0) return
    if (!window.confirm(t('Hapus {jumlah} item terpilih beserta isinya?', { jumlah: paths.length })))
      return
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      const deleted = await deleteFileEntries(serverId, paths)
      if (editor && paths.includes(editor.path)) setEditor(null)
      setNotice(t('{jumlah} item berhasil dihapus.', { jumlah: deleted }))
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Gagal menghapus.'))
    } finally {
      setBusy(false)
    }
  }

  function openMove(paths: string[], destination?: string) {
    setOpenMenu(null)
    setMovePaths(paths)
    setMoveDestination(destination ?? (dir ? '../' : '/'))
    setMoveError(null)
  }

  async function submitMove() {
    if (!movePaths || movePaths.length === 0 || moving) return
    if (resolveTypedPath(dir, moveDestination) === null) {
      setMoveError(t('Path tujuan di luar root server.'))
      return
    }
    setMoving(true)
    setMoveError(null)
    setError(null)
    setNotice(null)
    try {
      const result = await moveFileEntries(serverId, movePaths, dir, moveDestination.trim())
      if (editor) {
        const index = movePaths.indexOf(editor.path)
        if (index >= 0 && result.paths[index]) setEditor({ ...editor, path: result.paths[index] })
      }
      setMovePaths(null)
      setNotice(
        t('{jumlah} item berhasil dipindah ke {tujuan}.', {
          jumlah: result.moved,
          tujuan: displayPath(result.destination),
        }),
      )
      await load(dir)
    } catch (err) {
      setMoveError(err instanceof ApiError ? err.message : t('Pindah gagal.'))
    } finally {
      setMoving(false)
    }
  }

  function submitPath() {
    const resolved = resolveTypedPath(dir, pathInput)
    if (resolved === null) {
      setError(t('Path tujuan di luar root server.'))
      return
    }
    if (!confirmDiscard()) return
    setPathEditing(false)
    setEditor(null)
    void load(resolved)
  }

  async function onUpload(files: FileList | null) {
    if (!files || files.length === 0) return
    setBusy(true)
    setError(null)
    try {
      await uploadFiles(serverId, dir, Array.from(files))
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t('Upload gagal.'))
    } finally {
      setBusy(false)
      if (uploadRef.current) uploadRef.current.value = ''
    }
  }

  const crumbs = dir ? dir.split('/') : []
  const moveResolved = movePaths ? resolveTypedPath(dir, moveDestination) : null
  const rowGrid = canWrite
    ? 'grid-cols-[auto_minmax(0,1fr)_auto] sm:grid-cols-[auto_minmax(0,1fr)_5.5rem_9.5rem_auto]'
    : 'grid-cols-[minmax(0,1fr)_auto] sm:grid-cols-[minmax(0,1fr)_5.5rem_9.5rem_auto]'

  return (
    <section className="mt-2 rounded-2xl border border-white/10 bg-white/[0.02] sm:mt-3">
      <div className="flex items-center gap-1 border-b border-white/[0.06] px-2.5 py-1.5 sm:gap-1.5 sm:px-4 sm:py-2">
        <nav
          className="flex min-w-0 flex-1 items-center gap-0.5 overflow-hidden text-[13px] sm:gap-1 sm:text-sm"
          aria-label={t('Breadcrumb')}
        >
          <button
            type="button"
            onClick={() => goTo('')}
            className="flex shrink-0 items-center gap-1 text-[#a1a1aa] transition-colors hover:text-[#ededed]"
          >
            <Home size={14} strokeWidth={1.75} />
            {t('root')}
          </button>
          {crumbs.map((crumb, i) => {
            const path = crumbs.slice(0, i + 1).join('/')
            return (
              <span key={path} className="flex min-w-0 items-center gap-1">
                <ChevronRight size={13} strokeWidth={1.75} className="shrink-0 text-[#52525b]" />
                <button
                  type="button"
                  onClick={() => goTo(path)}
                  className={`max-w-24 truncate sm:max-w-48 ${
                    i === crumbs.length - 1
                      ? 'font-medium text-[#ededed]'
                      : 'text-[#a1a1aa] transition-colors hover:text-[#ededed]'
                  }`}
                >
                  {crumb}
                </button>
              </span>
            )
          })}
        </nav>
        <button
          type="button"
          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
          onClick={() => {
            setPathInput(displayPath(dir))
            setPathEditing((open) => !open)
          }}
          aria-label={t('Ketik path')}
          title={t('Ketik path')}
          aria-expanded={pathEditing}
        >
          <Pencil size={14} strokeWidth={1.75} />
        </button>
        {canWrite && (
          <>
            <button
              type="button"
              className={`${TOOL_BUTTON} border-white bg-white text-black hover:border-white hover:bg-white/85`}
              disabled={busy}
              onClick={() => uploadRef.current?.click()}
              aria-label={t('Upload')}
              title={t('Upload')}
            >
              {busy ? (
                <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <Upload size={14} strokeWidth={1.75} />
              )}
              <span className="hidden sm:inline">{t('Upload')}</span>
            </button>
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => void create(false)}
              aria-label={t('File baru')}
              title={t('File baru')}
            >
              <Plus size={14} strokeWidth={1.75} />
              <span className="hidden sm:inline">{t('File baru')}</span>
            </button>
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => void create(true)}
              aria-label={t('Folder baru')}
              title={t('Folder baru')}
            >
              <FolderPlus size={14} strokeWidth={1.75} />
              <span className="hidden sm:inline">{t('Folder baru')}</span>
            </button>
          </>
        )}
        <button
          type="button"
          className={TOOL_BUTTON}
          onClick={() => void load(dir)}
          aria-label={t('Muat ulang')}
          title={t('Muat ulang')}
        >
          <RefreshCw size={14} strokeWidth={1.75} />
        </button>
        <input
          ref={uploadRef}
          type="file"
          multiple
          className="hidden"
          onChange={(e) => void onUpload(e.target.files)}
        />
      </div>

      {pathEditing && (
        <form
          className="flex items-center gap-1.5 border-b border-white/[0.06] bg-white/[0.02] px-2.5 py-1.5 sm:px-4 sm:py-2"
          onSubmit={(e) => {
            e.preventDefault()
            submitPath()
          }}
        >
          <input
            value={pathInput}
            onChange={(e) => setPathInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setPathEditing(false)
            }}
            autoFocus
            spellCheck={false}
            className={`${INPUT_CLASS} min-w-0 flex-1 font-mono text-[13px]`}
            aria-label={t('Path folder')}
            placeholder="../"
          />
          <button type="submit" className={TOOL_BUTTON}>
            {t('Buka path')}
          </button>
          {canWrite && selected.size > 0 && (
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => {
                setPathEditing(false)
                openMove(
                  entries.filter((e) => selected.has(e.path)).map((e) => e.path),
                  pathInput,
                )
              }}
              aria-label={t('Pindah item terpilih ke path ini')}
              title={t('Pindah item terpilih ke path ini')}
            >
              <Move size={14} strokeWidth={1.75} />
              <span className="hidden sm:inline">{t('Pindah')}</span>
            </button>
          )}
          <button
            type="button"
            className={TOOL_BUTTON}
            onClick={() => setPathEditing(false)}
            aria-label={t('Batal')}
            title={t('Batal')}
          >
            <X size={14} strokeWidth={1.75} />
          </button>
        </form>
      )}

      {!canWrite && (
        <p className="border-b border-white/[0.06] px-3 py-2 text-[13px] text-[#71717a] sm:px-4">
          {t('Kamu cuma bisa baca dan download file server ini, mengubah file tidak diizinkan.')}
        </p>
      )}

      {notice && (
        <p className="mx-2.5 mt-2 rounded-xl border border-emerald-400/40 bg-white/[0.02] px-3 py-2 text-[13px] text-[#ededed] sm:mx-4 sm:mt-3 sm:px-4 sm:py-2.5">
          {notice}
        </p>
      )}

      {error && (
        <p className="mx-2.5 mt-2 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-3 py-2 text-[13px] text-[#ededed] sm:mx-4 sm:mt-3 sm:px-4 sm:py-2.5">
          {error}
        </p>
      )}

      {editor ? (
        <div>
          <div className="flex items-center gap-1 border-b border-white/[0.06] px-2.5 py-1.5 sm:gap-1.5 sm:px-4 sm:py-2">
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => {
                if (!confirmDiscard()) return
                setEditor(null)
              }}
            >
              <ArrowLeft size={14} strokeWidth={1.75} />
              {t('Kembali')}
            </button>
            <p className="flex min-w-0 flex-1 items-center gap-2 font-mono text-[13px] text-[#ededed]">
              <span className="truncate">{editor.path}</span>
              {dirty && (
                <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 font-sans text-[11px] font-medium text-amber-400">
                  {t('belum tersimpan')}
                </span>
              )}
            </p>
            {canWrite && (
              <button
                type="button"
                disabled={!dirty || saving}
                onClick={() => void save()}
                className="flex h-9 shrink-0 items-center gap-1.5 rounded-full border border-white bg-white px-3 text-[13px] font-medium text-black transition-colors hover:bg-white/85 disabled:cursor-not-allowed disabled:opacity-40 sm:px-3.5"
              >
                {saving ? (
                  <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Save size={14} strokeWidth={1.75} />
                )}
                {t('Simpan')}
              </button>
            )}
          </div>
          <textarea
            value={editor.content}
            onChange={(e) => setEditor({ ...editor, content: e.target.value })}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key === 's') {
                e.preventDefault()
                void save()
              }
              if (e.key === 'Tab') {
                e.preventDefault()
                const el = e.currentTarget
                const { selectionStart, selectionEnd, value } = el
                const next = `${value.slice(0, selectionStart)}  ${value.slice(selectionEnd)}`
                setEditor({ ...editor, content: next })
                requestAnimationFrame(() => {
                  el.selectionStart = el.selectionEnd = selectionStart + 2
                })
              }
            }}
            spellCheck={false}
            readOnly={!canWrite}
            className={`${INPUT_CLASS} min-h-72 w-full max-w-full resize-y rounded-none rounded-b-2xl border-0 bg-transparent font-mono text-[13px] leading-relaxed focus:border-transparent sm:min-h-96`}
            aria-label={t('Editor {path}', { path: editor.path })}
          />
        </div>
      ) : (
        <>
          {canWrite && selected.size > 0 && (
            <div className="flex flex-nowrap items-center gap-1.5 border-b border-white/[0.06] bg-white/[0.04] px-2.5 py-1.5 sm:px-4">
              <span className="min-w-0 truncate text-xs font-medium text-[#ededed] sm:text-[13px]">
                {t('{jumlah} dipilih', { jumlah: selected.size })}
              </span>
              <span className="min-w-2 flex-1" />
              <div className="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  className={BULK_BUTTON}
                  disabled={moving}
                  onClick={() =>
                    openMove(entries.filter((e) => selected.has(e.path)).map((e) => e.path))
                  }
                  aria-label={t('Pindah')}
                  title={t('Pindah')}
                >
                  <Move size={15} strokeWidth={1.75} />
                </button>
                <button
                  type="button"
                  className={BULK_BUTTON}
                  disabled={archiving !== null}
                  onClick={() => void compressSelected()}
                  aria-label={t('Compress')}
                  title={t('Compress')}
                >
                  {archiving === '__bulk__' ? (
                    <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                  ) : (
                    <Archive size={15} strokeWidth={1.75} />
                  )}
                </button>
                <button
                  type="button"
                  className={`${BULK_BUTTON} hover:border-[#f51313]/60 hover:text-[#f51313]`}
                  disabled={busy}
                  onClick={() => void removeSelected()}
                  aria-label={t('Hapus')}
                  title={t('Hapus')}
                >
                  <Trash2 size={15} strokeWidth={1.75} />
                </button>
                <button
                  type="button"
                  className={BULK_BUTTON}
                  onClick={() => setSelected(new Set())}
                  aria-label={t('Batal pilih')}
                  title={t('Batal pilih')}
                >
                  <X size={15} strokeWidth={1.75} />
                </button>
              </div>
            </div>
          )}

          {loading ? (
            <div className="flex justify-center py-8 sm:py-10">
              <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
            </div>
          ) : entries.length === 0 ? (
            <p className="px-3 py-6 text-sm text-[#71717a] sm:px-4 sm:py-8">
              {t('Folder ini kosong. Upload file atau buat file baru buat mulai.')}
            </p>
          ) : (
            <div>
              <div
                className={`grid ${rowGrid} items-center gap-2 border-b border-white/[0.06] px-2.5 py-1.5 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a] sm:gap-3 sm:px-4 sm:py-2`}
              >
                {canWrite && (
                  <input
                    ref={headerCheckRef}
                    type="checkbox"
                    className={CHECKBOX_CLASS}
                    checked={allSelected}
                    onChange={(e) =>
                      setSelected(
                        e.target.checked ? new Set(entries.map((en) => en.path)) : new Set(),
                      )
                    }
                    aria-label={t('Pilih semua')}
                  />
                )}
                <span>{t('Nama')}</span>
                <span className="hidden text-right sm:block">{t('Ukuran')}</span>
                <span className="hidden text-right sm:block">{t('Diubah')}</span>
                <span className="w-9" aria-hidden="true" />
              </div>
              <ul className="divide-y divide-white/[0.06]">
                {entries.map((entry) => {
                  const isSelected = selected.has(entry.path)
                  return (
                    <li
                      key={entry.path}
                      className={`relative grid ${rowGrid} items-center gap-2 px-2.5 py-0.5 transition-colors sm:gap-3 sm:px-4 sm:py-1 ${
                        isSelected ? 'bg-white/[0.05]' : 'hover:bg-white/[0.02]'
                      }`}
                    >
                      {canWrite && (
                        <input
                          type="checkbox"
                          className={CHECKBOX_CLASS}
                          checked={isSelected}
                          onChange={() => toggleSelected(entry.path)}
                          aria-label={t('Pilih {nama}', { nama: entry.name })}
                        />
                      )}
                      <button
                        type="button"
                        onClick={() => void openEntry(entry)}
                        className="flex min-h-9 min-w-0 items-center gap-2 py-0.5 text-left sm:gap-2.5 sm:py-1"
                      >
                        <EntryIcon entry={entry} />
                        <span className="min-w-0">
                          <span className="block truncate text-[13px] leading-tight text-[#ededed] sm:text-sm">
                            {entry.name}
                            {entry.is_symlink && (
                              <span className="ml-2 text-[11px] uppercase tracking-[0.14em] text-[#52525b]">
                                {t('symlink')}
                              </span>
                            )}
                          </span>
                          <span className="block truncate text-[11px] leading-tight text-[#71717a] sm:hidden">
                            {entry.is_dir ? t('Folder') : formatSize(entry.size)}
                            {' · '}
                            {formatDate(entry.mod_time, locale)}
                          </span>
                        </span>
                      </button>
                      <span className="hidden text-right font-mono text-[12px] text-[#71717a] sm:block">
                        {entry.is_dir ? '-' : formatSize(entry.size)}
                      </span>
                      <span className="hidden text-right text-[12px] text-[#71717a] sm:block">
                        {formatDate(entry.mod_time, locale)}
                      </span>
                      <span className="relative justify-self-end">
                        <button
                          type="button"
                          className="flex h-9 w-9 items-center justify-center rounded-lg text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
                          onClick={(e) => {
                            setMenuAnchor(e.currentTarget)
                            setOpenMenu(openMenu === entry.path ? null : entry.path)
                          }}
                          aria-label={t('Menu {nama}', { nama: entry.name })}
                          aria-haspopup="menu"
                          aria-expanded={openMenu === entry.path}
                        >
                          {archiving === entry.path ? (
                            <LoaderCircle size={16} strokeWidth={1.75} className="animate-spin" />
                          ) : (
                            <MoreVertical size={16} strokeWidth={1.75} />
                          )}
                        </button>
                        <FloatingMenu
                          open={openMenu === entry.path}
                          anchor={menuAnchor}
                          onClose={() => setOpenMenu(null)}
                        >
                              <button
                                type="button"
                                role="menuitem"
                                className={MENU_ITEM}
                                onClick={() => void openEntry(entry)}
                              >
                                <Pencil size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                {entry.is_dir ? t('Buka') : canWrite ? t('Edit') : t('Buka')}
                              </button>
                              {!entry.is_dir && (
                                <a
                                  role="menuitem"
                                  href={fileDownloadUrl(serverId, entry.path)}
                                  className={MENU_ITEM}
                                  onClick={() => setOpenMenu(null)}
                                >
                                  <Download size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                  {t('Download')}
                                </a>
                              )}
                              {canWrite && (
                                <>
                                  <button
                                    type="button"
                                    role="menuitem"
                                    className={MENU_ITEM}
                                    onClick={() => void rename(entry)}
                                  >
                                    <Pencil size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                    {t('Rename')}
                                  </button>
                                  <button
                                    type="button"
                                    role="menuitem"
                                    className={MENU_ITEM}
                                    onClick={() => openMove([entry.path])}
                                  >
                                    <Move size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                    {t('Pindah')}
                                  </button>
                                  {!entry.is_dir && isArchive(entry.name) && (
                                    <button
                                      type="button"
                                      role="menuitem"
                                      className={MENU_ITEM}
                                      disabled={archiving !== null}
                                      onClick={() => void extract(entry)}
                                    >
                                      <PackageOpen size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                      {t('Extract')}
                                    </button>
                                  )}
                                  {!entry.is_symlink && (
                                    <button
                                      type="button"
                                      role="menuitem"
                                      className={MENU_ITEM}
                                      disabled={archiving !== null}
                                      onClick={() => void compress(entry)}
                                    >
                                      <Archive size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                      {t('Compress')}
                                    </button>
                                  )}
                                  <span className="my-1 block border-t border-white/[0.06]" />
                                  <button
                                    type="button"
                                    role="menuitem"
                                    className={`${MENU_ITEM} text-[#f51313] hover:bg-[#f51313]/10`}
                                    onClick={() => void remove(entry)}
                                  >
                                    <Trash2 size={14} strokeWidth={1.75} />
                                    {t('Hapus')}
                                  </button>
                                </>
                              )}
                        </FloatingMenu>
                      </span>
                    </li>
                  )
                })}
              </ul>
            </div>
          )}
        </>
      )}

      {movePaths && (
        <div
          className="fixed inset-0 z-[70] flex items-end justify-center bg-black/70 p-3 sm:items-center"
          role="dialog"
          aria-modal="true"
          aria-label={t('Pindah {jumlah} item', { jumlah: movePaths.length })}
          onClick={() => {
            if (!moving) setMovePaths(null)
          }}
        >
          <form
            className="w-full max-w-md rounded-2xl border border-white/10 bg-[#111111] p-4 shadow-2xl"
            onSubmit={(e) => {
              e.preventDefault()
              void submitMove()
            }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start gap-3">
              <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-white/10 bg-white/[0.03] text-[#ededed]">
                <Move size={16} strokeWidth={1.75} />
              </span>
              <div className="min-w-0 flex-1">
                <h3 className="text-[16px] font-semibold text-white">
                  {t('Pindah {jumlah} item', { jumlah: movePaths.length })}
                </h3>
                <p className="mt-1 truncate font-mono text-[12px] text-[#71717a]">
                  {movePaths.map((path) => path.split('/').pop()).join(', ')}
                </p>
              </div>
              <button
                type="button"
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
                onClick={() => setMovePaths(null)}
                disabled={moving}
                aria-label={t('Batal')}
              >
                <X size={16} strokeWidth={1.75} />
              </button>
            </div>

            <label className="mt-4 block text-[13px] font-medium text-[#ededed]">
              {t('Path tujuan')}
              <input
                value={moveDestination}
                onChange={(e) => {
                  setMoveDestination(e.target.value)
                  setMoveError(null)
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Escape' && !moving) setMovePaths(null)
                }}
                autoFocus
                spellCheck={false}
                className={`${INPUT_CLASS} mt-2 w-full font-mono text-[13px]`}
                placeholder="../"
              />
            </label>
            <p className="mt-2 text-[12px] leading-relaxed text-[#71717a]">
              {t('Contoh: ../ buat naik satu folder, / buat root, /folder buat folder dari root.')}
            </p>
            <p
              className={`mt-2 break-all font-mono text-[12px] ${
                moveResolved === null ? 'text-[#f51313]' : 'text-[#a1a1aa]'
              }`}
            >
              {moveResolved === null
                ? t('Path tujuan di luar root server.')
                : t('Tujuan akhir: {path}', { path: displayPath(moveResolved) })}
            </p>
            {moveError && (
              <p className="mt-3 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-3 py-2.5 text-[13px] text-[#ededed]">
                {moveError}
              </p>
            )}
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                className={TOOL_BUTTON}
                onClick={() => setMovePaths(null)}
                disabled={moving}
              >
                {t('Batal')}
              </button>
              <button
                type="submit"
                className="flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-white bg-white px-4 py-2 text-[13px] font-medium text-black transition-colors hover:bg-white/85 disabled:cursor-not-allowed disabled:opacity-40 sm:py-1.5"
                disabled={moving || moveResolved === null}
              >
                {moving ? (
                  <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Move size={14} strokeWidth={1.75} />
                )}
                {t('Pindah')}
              </button>
            </div>
          </form>
        </div>
      )}
    </section>
  )
}
