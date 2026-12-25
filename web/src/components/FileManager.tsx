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
  renameFileEntry,
  saveFileContent,
  uploadFiles,
  type FileEntry,
} from '../lib/api'
import { INPUT_CLASS } from './ui'

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

function formatDate(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString('id-ID', {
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

function isArchive(name: string): boolean {
  const lower = name.toLowerCase()
  return lower.endsWith('.zip') || lower.endsWith('.tar.gz') || lower.endsWith('.tgz')
}

const TOOL_BUTTON =
  'flex shrink-0 items-center justify-center gap-1.5 rounded-full border border-white/20 px-2.5 py-2 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40 sm:px-3.5 sm:py-1.5'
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
  /** false buat subuser yang cuma boleh baca file. */
  canWrite?: boolean
}) {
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
        setError(err instanceof ApiError ? err.message : 'Gagal memuat file.')
      } finally {
        setLoading(false)
      }
    },
    [serverId],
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

  useEffect(() => {
    if (!openMenu) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpenMenu(null)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [openMenu])

  const dirty = editor !== null && editor.content !== editor.saved

  function confirmDiscard(): boolean {
    return !dirty || window.confirm('Ada perubahan belum tersimpan. Buang perubahan itu?')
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
          ? `${err.message} Pakai menu Download kalau tetap mau ambil filenya.`
          : 'Gagal membuka file.',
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
      setError(err instanceof ApiError ? err.message : 'Gagal menyimpan file.')
    } finally {
      setSaving(false)
    }
  }

  async function create(isDir: boolean) {
    const name = window.prompt(isDir ? 'Nama folder baru:' : 'Nama file baru:')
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
      setError(err instanceof ApiError ? err.message : 'Gagal membuat file.')
    }
  }

  async function rename(entry: FileEntry) {
    setOpenMenu(null)
    const name = window.prompt('Nama baru:', entry.name)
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
      setError(err instanceof ApiError ? err.message : 'Gagal mengganti nama.')
    }
  }

  async function remove(entry: FileEntry) {
    setOpenMenu(null)
    const label = entry.is_dir
      ? `Hapus folder "${entry.name}" beserta semua isinya?`
      : `Hapus file "${entry.name}"?`
    if (!window.confirm(label)) return
    setError(null)
    try {
      await deleteFileEntry(serverId, entry.path)
      if (editor?.path === entry.path) setEditor(null)
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menghapus.')
    }
  }

  async function extract(entry: FileEntry) {
    setOpenMenu(null)
    const label = `Extract "${entry.name}" di folder ini? File dengan nama yang sama akan ditimpa.`
    if (!window.confirm(label)) return
    setArchiving(entry.path)
    setError(null)
    setNotice(null)
    try {
      const result = await extractFileEntry(serverId, entry.path)
      setNotice(
        `"${entry.name}" berhasil di-extract, ${result.entries} entri (${formatSize(result.bytes)}).`,
      )
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Extract gagal.')
    } finally {
      setArchiving(null)
    }
  }

  async function compress(entry: FileEntry) {
    setOpenMenu(null)
    const label = entry.is_dir
      ? `Compress folder "${entry.name}" jadi ${entry.name}.zip?`
      : `Compress "${entry.name}" jadi ${entry.name}.zip?`
    if (!window.confirm(label)) return
    setArchiving(entry.path)
    setError(null)
    setNotice(null)
    try {
      const result = await compressFileEntry(serverId, entry.path)
      const skipped =
        result.skipped > 0 ? ` ${result.skipped} symlink/file khusus dilewati.` : ''
      setNotice(
        `Berhasil dibuat "${result.path.split('/').pop()}" (${formatSize(result.size)}).${skipped}`,
      )
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Compress gagal.')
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
    if (!window.confirm(`Compress ${paths.length} item terpilih jadi satu archive.zip?`)) return
    setArchiving('__bulk__')
    setError(null)
    setNotice(null)
    try {
      const result = await compressFileEntries(serverId, paths)
      const skipped =
        result.skipped > 0 ? ` ${result.skipped} symlink/file khusus dilewati.` : ''
      setNotice(
        `Berhasil dibuat "${result.path.split('/').pop()}" (${formatSize(result.size)}) dari ${paths.length} item.${skipped}`,
      )
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Compress gagal.')
    } finally {
      setArchiving(null)
    }
  }

  async function removeSelected() {
    const paths = entries.filter((e) => selected.has(e.path)).map((e) => e.path)
    if (paths.length === 0) return
    if (!window.confirm(`Hapus ${paths.length} item terpilih beserta isinya?`)) return
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      const deleted = await deleteFileEntries(serverId, paths)
      if (editor && paths.includes(editor.path)) setEditor(null)
      setNotice(`${deleted} item berhasil dihapus.`)
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Gagal menghapus.')
    } finally {
      setBusy(false)
    }
  }

  async function onUpload(files: FileList | null) {
    if (!files || files.length === 0) return
    setBusy(true)
    setError(null)
    try {
      await uploadFiles(serverId, dir, Array.from(files))
      await load(dir)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Upload gagal.')
    } finally {
      setBusy(false)
      if (uploadRef.current) uploadRef.current.value = ''
    }
  }

  const crumbs = dir ? dir.split('/') : []
  const rowGrid = canWrite
    ? 'grid-cols-[auto_minmax(0,1fr)_auto] sm:grid-cols-[auto_minmax(0,1fr)_5.5rem_9.5rem_auto]'
    : 'grid-cols-[minmax(0,1fr)_auto] sm:grid-cols-[minmax(0,1fr)_5.5rem_9.5rem_auto]'

  return (
    <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02]">
      {/* Toolbar: breadcrumb kiri, aksi ngumpul kanan, satu baris. */}
      <div className="flex items-center gap-2 border-b border-white/[0.06] px-3 py-2.5 sm:px-4">
        <nav
          className="flex min-w-0 flex-1 items-center gap-1 overflow-hidden text-sm"
          aria-label="Breadcrumb"
        >
          <button
            type="button"
            onClick={() => goTo('')}
            className="flex shrink-0 items-center gap-1 text-[#a1a1aa] transition-colors hover:text-[#ededed]"
          >
            <Home size={14} strokeWidth={1.75} />
            root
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
        {canWrite && (
          <>
            <button
              type="button"
              className={`${TOOL_BUTTON} border-white bg-white text-black hover:border-white hover:bg-white/85`}
              disabled={busy}
              onClick={() => uploadRef.current?.click()}
              aria-label="Upload"
              title="Upload"
            >
              {busy ? (
                <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
              ) : (
                <Upload size={14} strokeWidth={1.75} />
              )}
              <span className="hidden sm:inline">Upload</span>
            </button>
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => void create(false)}
              aria-label="File baru"
              title="File baru"
            >
              <Plus size={14} strokeWidth={1.75} />
              <span className="hidden sm:inline">File baru</span>
            </button>
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => void create(true)}
              aria-label="Folder baru"
              title="Folder baru"
            >
              <FolderPlus size={14} strokeWidth={1.75} />
              <span className="hidden sm:inline">Folder baru</span>
            </button>
          </>
        )}
        <button
          type="button"
          className={TOOL_BUTTON}
          onClick={() => void load(dir)}
          aria-label="Muat ulang"
          title="Muat ulang"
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

      {!canWrite && (
        <p className="border-b border-white/[0.06] px-4 py-2.5 text-[13px] text-[#71717a]">
          Kamu cuma bisa baca dan download file server ini, mengubah file tidak diizinkan.
        </p>
      )}

      {notice && (
        <p className="mx-3 mt-3 rounded-xl border border-emerald-400/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed] sm:mx-4">
          {notice}
        </p>
      )}

      {error && (
        <p className="mx-3 mt-3 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed] sm:mx-4">
          {error}
        </p>
      )}

      {editor ? (
        <div>
          <div className="flex items-center gap-2 border-b border-white/[0.06] px-3 py-2.5 sm:px-4">
            <button
              type="button"
              className={TOOL_BUTTON}
              onClick={() => {
                if (!confirmDiscard()) return
                setEditor(null)
              }}
            >
              <ArrowLeft size={14} strokeWidth={1.75} />
              Kembali
            </button>
            <p className="flex min-w-0 flex-1 items-center gap-2 font-mono text-[13px] text-[#ededed]">
              <span className="truncate">{editor.path}</span>
              {dirty && (
                <span className="shrink-0 rounded-full border border-amber-400/40 px-2 py-0.5 font-sans text-[11px] font-medium text-amber-400">
                  belum tersimpan
                </span>
              )}
            </p>
            {canWrite && (
              <button
                type="button"
                disabled={!dirty || saving}
                onClick={() => void save()}
                className="flex shrink-0 items-center gap-1.5 rounded-full border border-white bg-white px-3.5 py-1.5 text-[13px] font-medium text-black transition-colors hover:bg-white/85 disabled:cursor-not-allowed disabled:opacity-40"
              >
                {saving ? (
                  <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Save size={14} strokeWidth={1.75} />
                )}
                Simpan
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
            aria-label={`Editor ${editor.path}`}
          />
        </div>
      ) : (
        <>
          {canWrite && selected.size > 0 && (
            <div className="flex flex-wrap items-center gap-2 border-b border-white/[0.06] bg-white/[0.04] px-3 py-2 sm:px-4">
              <span className="text-[13px] font-medium text-[#ededed]">
                {selected.size} dipilih
              </span>
              <span className="flex-1" />
              <button
                type="button"
                className={TOOL_BUTTON}
                disabled={archiving !== null}
                onClick={() => void compressSelected()}
              >
                {archiving === '__bulk__' ? (
                  <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Archive size={14} strokeWidth={1.75} />
                )}
                Compress
              </button>
              <button
                type="button"
                className={`${TOOL_BUTTON} hover:border-[#f51313]/60 hover:text-[#f51313]`}
                disabled={busy}
                onClick={() => void removeSelected()}
              >
                <Trash2 size={14} strokeWidth={1.75} />
                Hapus
              </button>
              <button
                type="button"
                className={TOOL_BUTTON}
                onClick={() => setSelected(new Set())}
                aria-label="Batal pilih"
                title="Batal pilih"
              >
                <X size={14} strokeWidth={1.75} />
                <span className="hidden sm:inline">Batal</span>
              </button>
            </div>
          )}

          {loading ? (
            <div className="flex justify-center py-10">
              <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
            </div>
          ) : entries.length === 0 ? (
            <p className="px-4 py-8 text-sm text-[#71717a]">
              Folder ini kosong. Upload file atau buat file baru buat mulai.
            </p>
          ) : (
            <div>
              <div
                className={`grid ${rowGrid} items-center gap-2 border-b border-white/[0.06] px-3 py-2 text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a] sm:gap-3 sm:px-4`}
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
                    aria-label="Pilih semua"
                  />
                )}
                <span>Nama</span>
                <span className="hidden text-right sm:block">Ukuran</span>
                <span className="hidden text-right sm:block">Diubah</span>
                <span className="w-9" aria-hidden="true" />
              </div>
              <ul className="divide-y divide-white/[0.06]">
                {entries.map((entry, index) => {
                  const isSelected = selected.has(entry.path)
                  const menuUp = entries.length > 3 && index >= entries.length - 2
                  return (
                    <li
                      key={entry.path}
                      className={`relative grid ${rowGrid} items-center gap-2 px-3 py-1.5 transition-colors sm:gap-3 sm:px-4 ${
                        isSelected ? 'bg-white/[0.05]' : 'hover:bg-white/[0.02]'
                      }`}
                    >
                      {canWrite && (
                        <input
                          type="checkbox"
                          className={CHECKBOX_CLASS}
                          checked={isSelected}
                          onChange={() => toggleSelected(entry.path)}
                          aria-label={`Pilih ${entry.name}`}
                        />
                      )}
                      <button
                        type="button"
                        onClick={() => void openEntry(entry)}
                        className="flex min-w-0 items-center gap-2.5 py-1 text-left"
                      >
                        <EntryIcon entry={entry} />
                        <span className="min-w-0">
                          <span className="block truncate text-sm text-[#ededed]">
                            {entry.name}
                            {entry.is_symlink && (
                              <span className="ml-2 text-[11px] uppercase tracking-[0.14em] text-[#52525b]">
                                symlink
                              </span>
                            )}
                          </span>
                          <span className="block text-[11px] text-[#71717a] sm:hidden">
                            {entry.is_dir ? 'Folder' : formatSize(entry.size)}
                            {' · '}
                            {formatDate(entry.mod_time)}
                          </span>
                        </span>
                      </button>
                      <span className="hidden text-right font-mono text-[12px] text-[#71717a] sm:block">
                        {entry.is_dir ? '—' : formatSize(entry.size)}
                      </span>
                      <span className="hidden text-right text-[12px] text-[#71717a] sm:block">
                        {formatDate(entry.mod_time)}
                      </span>
                      <span className="relative justify-self-end">
                        <button
                          type="button"
                          className="flex h-9 w-9 items-center justify-center rounded-lg text-[#a1a1aa] transition-colors hover:bg-white/5 hover:text-[#ededed]"
                          onClick={() =>
                            setOpenMenu(openMenu === entry.path ? null : entry.path)
                          }
                          aria-label={`Menu ${entry.name}`}
                          aria-haspopup="menu"
                          aria-expanded={openMenu === entry.path}
                        >
                          {archiving === entry.path ? (
                            <LoaderCircle size={16} strokeWidth={1.75} className="animate-spin" />
                          ) : (
                            <MoreVertical size={16} strokeWidth={1.75} />
                          )}
                        </button>
                        {openMenu === entry.path && (
                          <>
                            <button
                              type="button"
                              className="fixed inset-0 z-20 cursor-default"
                              aria-label="Tutup menu"
                              onClick={() => setOpenMenu(null)}
                            />
                            <span
                              role="menu"
                              className={`absolute right-0 z-30 block w-48 overflow-hidden rounded-xl border border-white/10 bg-[#111111] py-1 shadow-2xl shadow-black/60 ${
                                menuUp ? 'bottom-full mb-1' : 'top-full mt-1'
                              }`}
                            >
                              <button
                                type="button"
                                role="menuitem"
                                className={MENU_ITEM}
                                onClick={() => void openEntry(entry)}
                              >
                                <Pencil size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                {entry.is_dir ? 'Buka' : canWrite ? 'Edit' : 'Buka'}
                              </button>
                              {!entry.is_dir && (
                                <a
                                  role="menuitem"
                                  href={fileDownloadUrl(serverId, entry.path)}
                                  className={MENU_ITEM}
                                  onClick={() => setOpenMenu(null)}
                                >
                                  <Download size={14} strokeWidth={1.75} className="text-[#a1a1aa]" />
                                  Download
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
                                    Rename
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
                                      Extract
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
                                      Compress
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
                                    Hapus
                                  </button>
                                </>
                              )}
                            </span>
                          </>
                        )}
                      </span>
                    </li>
                  )
                })}
              </ul>
            </div>
          )}
        </>
      )}
    </section>
  )
}
