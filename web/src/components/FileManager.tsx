import {
  Archive,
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
  compressFileEntry,
  createFileEntry,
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
import { INPUT_CLASS, LABEL_CLASS } from './ui'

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
  const props = { size: 16, strokeWidth: 1.75, className: 'shrink-0 text-[#a1a1aa]' }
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
  'flex flex-1 items-center justify-center gap-1.5 rounded-full border border-white/20 px-3 py-2 sm:flex-none sm:px-3.5 sm:py-1.5 text-[13px] font-medium text-[#ededed] transition-colors hover:border-white/40 disabled:cursor-not-allowed disabled:opacity-40'
const ICON_BUTTON =
  'rounded-lg p-1.5 text-[#71717a] transition-colors hover:bg-white/5 hover:text-[#ededed] disabled:cursor-not-allowed disabled:opacity-40'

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
  const uploadRef = useRef<HTMLInputElement>(null)

  const load = useCallback(
    async (path: string) => {
      setLoading(true)
      setError(null)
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

  const dirty = editor !== null && editor.content !== editor.saved

  function confirmDiscard(): boolean {
    return !dirty || window.confirm('Ada perubahan belum tersimpan. Buang perubahan itu?')
  }

  async function openEntry(entry: FileEntry) {
    if (entry.is_dir) {
      if (!confirmDiscard()) return
      setEditor(null)
      void load(entry.path)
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
          ? `${err.message} Pakai tombol download kalau tetap mau ambil filenya.`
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

  return (
    <section className="mt-3 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 max-w-full">
          <p className={LABEL_CLASS}>Files</p>
          <nav className="mt-2 flex flex-wrap items-center gap-1 text-sm" aria-label="Breadcrumb">
            <button
              type="button"
              onClick={() => {
                if (!confirmDiscard()) return
                setEditor(null)
                void load('')
              }}
              className="flex items-center gap-1 text-[#a1a1aa] transition-colors hover:text-[#ededed]"
            >
              <Home size={14} strokeWidth={1.75} />
              root
            </button>
            {crumbs.map((crumb, i) => {
              const path = crumbs.slice(0, i + 1).join('/')
              return (
                <span key={path} className="flex min-w-0 items-center gap-1">
                  <ChevronRight size={13} strokeWidth={1.75} className="text-[#52525b]" />
                  <button
                    type="button"
                    onClick={() => {
                      if (!confirmDiscard()) return
                      setEditor(null)
                      void load(path)
                    }}
                    className={`max-w-28 truncate sm:max-w-48 ${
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
        </div>
        <div className="grid w-full grid-cols-[1fr_1fr_1fr_auto] gap-2 sm:flex sm:w-auto sm:flex-wrap">
          {canWrite && (
          <>
          <button type="button" className={TOOL_BUTTON} onClick={() => void create(false)}>
            <Plus size={14} strokeWidth={1.75} />
            File baru
          </button>
          <button type="button" className={TOOL_BUTTON} onClick={() => void create(true)}>
            <FolderPlus size={14} strokeWidth={1.75} />
            Folder baru
          </button>
          <button
            type="button"
            className={TOOL_BUTTON}
            disabled={busy}
            onClick={() => uploadRef.current?.click()}
          >
            {busy ? (
              <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
            ) : (
              <Upload size={14} strokeWidth={1.75} />
            )}
            Upload
          </button>
          </>
          )}
          <button
            type="button"
            className={`${TOOL_BUTTON} w-10 flex-none px-0 sm:w-auto sm:px-3.5`}
            onClick={() => void load(dir)}
            aria-label="Muat ulang"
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
      </div>

      {!canWrite && (
        <p className="mt-3 text-[13px] text-[#71717a]">
          Kamu cuma bisa baca dan download file server ini, mengubah file tidak diizinkan.
        </p>
      )}

      {notice && (
        <p className="mt-4 rounded-xl border border-emerald-400/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {notice}
        </p>
      )}

      {error && (
        <p className="mt-4 rounded-xl border border-[#f51313]/40 bg-white/[0.02] px-4 py-3 text-[13px] text-[#ededed]">
          {error}
        </p>
      )}

      {loading ? (
        <div className="mt-8 flex justify-center pb-4">
          <LoaderCircle size={20} strokeWidth={1.75} className="animate-spin text-[#71717a]" />
        </div>
      ) : entries.length === 0 ? (
        <p className="mt-6 pb-2 text-sm text-[#71717a]">
          Folder ini kosong. Upload file atau buat file baru buat mulai.
        </p>
      ) : (
        <ul className="mt-4 divide-y divide-white/[0.06]">
          {entries.map((entry) => (
            <li key={entry.path} className="flex min-w-0 items-center gap-2 py-2.5 sm:gap-3">
              <button
                type="button"
                onClick={() => void openEntry(entry)}
                className="flex min-w-0 flex-1 items-center gap-2.5 text-left"
              >
                <EntryIcon entry={entry} />
                <span
                  className={`truncate text-sm ${
                    editor?.path === entry.path ? 'font-medium text-white' : 'text-[#ededed]'
                  }`}
                >
                  {entry.name}
                  {entry.is_symlink && (
                    <span className="ml-2 text-[11px] uppercase tracking-[0.14em] text-[#52525b]">
                      symlink
                    </span>
                  )}
                </span>
              </button>
              <span className="hidden w-20 shrink-0 text-right font-mono text-[12px] text-[#71717a] sm:block">
                {entry.is_dir ? '—' : formatSize(entry.size)}
              </span>
              <span className="hidden w-36 shrink-0 text-right text-[12px] text-[#71717a] md:block">
                {formatDate(entry.mod_time)}
              </span>
              <span className="flex shrink-0 items-center gap-0.5">
                {!entry.is_dir && (
                  <a
                    href={fileDownloadUrl(serverId, entry.path)}
                    className={ICON_BUTTON}
                    aria-label={`Download ${entry.name}`}
                    title="Download"
                  >
                    <Download size={15} strokeWidth={1.75} />
                  </a>
                )}
                {canWrite && (
                <>
                {!entry.is_dir && isArchive(entry.name) && (
                  <button
                    type="button"
                    className={ICON_BUTTON}
                    disabled={archiving !== null}
                    onClick={() => void extract(entry)}
                    aria-label={`Extract ${entry.name}`}
                    title="Extract"
                  >
                    {archiving === entry.path ? (
                      <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                    ) : (
                      <PackageOpen size={15} strokeWidth={1.75} />
                    )}
                  </button>
                )}
                {!entry.is_symlink && (
                  <button
                    type="button"
                    className={ICON_BUTTON}
                    disabled={archiving !== null}
                    onClick={() => void compress(entry)}
                    aria-label={`Compress ${entry.name}`}
                    title="Compress jadi zip"
                  >
                    {archiving === entry.path && !isArchive(entry.name) ? (
                      <LoaderCircle size={15} strokeWidth={1.75} className="animate-spin" />
                    ) : (
                      <Archive size={15} strokeWidth={1.75} />
                    )}
                  </button>
                )}
                <button
                  type="button"
                  className={ICON_BUTTON}
                  onClick={() => void rename(entry)}
                  aria-label={`Ganti nama ${entry.name}`}
                  title="Ganti nama"
                >
                  <Pencil size={15} strokeWidth={1.75} />
                </button>
                <button
                  type="button"
                  className={ICON_BUTTON}
                  onClick={() => void remove(entry)}
                  aria-label={`Hapus ${entry.name}`}
                  title="Hapus"
                >
                  <Trash2 size={15} strokeWidth={1.75} />
                </button>
                </>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}

      {editor && (
        <div className="mt-5 rounded-2xl border border-white/10 bg-white/[0.02]">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.06] px-4 py-3">
            <p className="flex min-w-0 flex-wrap items-center gap-2 break-all font-mono text-[13px] text-[#ededed]">
              {editor.path}
              {dirty && (
                <span className="rounded-full border border-amber-400/40 px-2 py-0.5 text-[11px] font-medium text-amber-400">
                  belum tersimpan
                </span>
              )}
            </p>
            <div className="flex shrink-0 gap-2">
              {canWrite && (
              <button
                type="button"
                disabled={!dirty || saving}
                onClick={() => void save()}
                className="flex items-center gap-1.5 rounded-full border border-white px-3.5 py-1.5 text-[13px] font-medium text-white transition-colors hover:bg-white hover:text-black disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent disabled:hover:text-white"
              >
                {saving ? (
                  <LoaderCircle size={14} strokeWidth={1.75} className="animate-spin" />
                ) : (
                  <Save size={14} strokeWidth={1.75} />
                )}
                Simpan
              </button>
              )}
              <button
                type="button"
                className={TOOL_BUTTON}
                onClick={() => {
                  if (!confirmDiscard()) return
                  setEditor(null)
                }}
              >
                <X size={14} strokeWidth={1.75} />
                Tutup
              </button>
            </div>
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
            className={`${INPUT_CLASS} min-h-56 w-full max-w-full sm:min-h-72 resize-y rounded-none border-0 bg-transparent font-mono text-[13px] leading-relaxed focus:border-transparent`}
            aria-label={`Editor ${editor.path}`}
          />
        </div>
      )}
    </section>
  )
}
