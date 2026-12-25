import type { LucideIcon } from 'lucide-react'

interface StatCardProps {
  label: string
  value: string
  hint: string
  icon: LucideIcon
}

export default function StatCard({ label, value, hint, icon: Icon }: StatCardProps) {
  return (
    <div className="min-w-0 rounded-2xl border border-white/10 bg-white/[0.02] p-4 sm:p-5 transition-colors hover:bg-white/5">
      <div className="flex items-center justify-between">
        <p className="text-[11px] font-medium uppercase tracking-[0.14em] text-[#71717a]">
          {label}
        </p>
        <Icon size={16} strokeWidth={1.75} className="text-[#71717a]" />
      </div>
      <p className="mt-3 font-mono text-2xl sm:text-3xl font-medium tracking-tight text-[#ededed]">{value}</p>
      <p className="mt-1.5 text-[13px] text-[#a1a1aa]">{hint}</p>
    </div>
  )
}
